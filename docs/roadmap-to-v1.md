# Tinkit — What's Left for a Working v1

**Status as of 2026-08-19**, after the nine-commit remediation pass merged into `master`.
Everything below was verified by running the binary against real repositories and
real tool output, not by reading code.

---

## Where it stands

The pipeline is real end to end. `tinkit init` installs six tool binaries that
execute at their pinned versions; `tinkit check` classifies structure and
applicability deterministically; `tinkit scan` produces a manifest, category
shards and Markdown projections and archives the run; `tinkit diff` resolves all
four ref forms and reports genuine deltas. A real scan of
`fixture-python-fastapi` reports 43 vulnerabilities across 6 packages with
correct severities and fixed versions.

What is *not* yet true is that all eight categories produce trustworthy output.
Three of eight are working, two are partial, three are blocked.

### Category status

| Category | Tool | State | Detail |
|---|---|---|---|
| `dependencies` | OSV-Scanner | **Working** | Verified against real output: 43 CVEs, correct CVSS bands, usable fixed versions |
| `api` | regex extraction | **Working** | Route/directory/stem grouping with fallback chain; verified on three fixtures |
| `git_history` | `git` | **Working** | Commits captured; diffs correctly |
| `secrets` | TruffleHog | **Partial** | Tool installs and runs; output is correct and never carries raw values. But no fixture can exercise it (see B4), so detection quality is unverified |
| `database` | ORM regex | **Partial** | Runs without external tools, extracts columns — but with real defects (see B3) |
| `security` | Semgrep | **Blocked** | Tinkit cannot install Semgrep (see B1); adapter parser never validated against real output |
| `call_graph` | Semgrep | **Blocked** | Same tool problem, plus never sharded (see C1) |
| `platforms` | Checkov | **Blocked** | Tool installs and runs, but the adapter reads the wrong JSON shape and always reports empty (see B2) |

---

## A. Blockers — required for "ready and working"

### B1. Semgrep cannot be installed, and two categories depend on it

Semgrep publishes **zero** GitHub release assets (verified against the releases
API). It ships via pip, Homebrew and Docker only. `security` and `call_graph`
both depend on it, so a quarter of the toolkit is unreachable unless the user
installs Semgrep themselves and it happens to be on `PATH`.

Options, in rough order of preference:

1. **Adopt an installable SAST default.** The design doc already names Joern as
   the native alternate (§4). Joern ships a JVM application directory rather than
   a single binary, so this needs a directory-extraction path plus a launcher
   shim — real work, but it makes the default path self-contained.
2. **Bootstrap Semgrep through a Python virtualenv** during `init`. Self-contained
   but drags a Python toolchain requirement into a "single static binary" project,
   which cuts against §1.
3. **Accept it as an external dependency** and make `init` verify its presence,
   its version against the lockfile, and fail loudly if absent. Cheapest and
   honest, but weakens §9's determinism guarantee, since an externally installed
   tool cannot be pinned.

This is the single largest decision left and it is a design call, not a coding one.

### B2. The Checkov adapter never sees any findings

Confirmed defect. Checkov emits:

```json
{"check_type": "terraform", "results": {"failed_checks": [...], "passed_checks": [...]}, "summary": {...}}
```

The adapter decodes `pass_checks` / `fail_checks` / `skip_checks` **at the top
level**, so it misses the `results` wrapper *and* uses the wrong field names.
Every scan decodes an empty struct and reports `succeeded_empty`. Verified on
`fixture-terraform-only`: Checkov itself finds 12 failed checks; Tinkit reports
zero.

Two further details: Checkov exits 1 when checks fail (currently swallowed along
with every genuine error), and it returns a JSON **array** rather than an object
when more than one framework is present in the scanned tree — both shapes need
handling. Same class of bug as the OSV-Scanner parser fixed in this pass: a
struct written against an imagined shape and unit-tested against a fabricated
fixture.

### B3. The ORM introspection adapter reports wrong data

Runs, but is not trustworthy. On `fixture-python-fastapi/auth/models.py`:

- **Wrong table name.** Reports `user`, derived from the class name, ignoring the
  explicit `__tablename__ = 'users'`.
- **Truncated column types.** `String(50)` is captured as `String(50` — the
  closing paren is lost by the regex.
- **Host path separators.** `source: "auth\\models.py"` — not normalized to
  forward slashes, so it breaks cross-platform determinism (§2.1) the same way
  the API adapter did before it was fixed.
- **No relationships or constraints.** `unique=True` and `default=True` are
  dropped, and the `Relationship` type in §6.3 is never populated.

### B4. No fixture can exercise secret detection

`fixture-python-fastapi` plants `SECRET_KEY = "super-secret-key-12345"` and
`API_KEY = "sk-proj-abc123def456"`. Neither matches any TruffleHog detector's
credential format, so a real scan honestly reports `succeeded_empty`. §14 expects
this fixture to carry a detectable hardcoded secret. It needs a
realistically-shaped test credential, and a decision on whether Tinkit should
surface unverified findings (TruffleHog's `--results` flag) or only verified ones.

### B5. Adapter parsers are validated against invented fixtures

The OSV-Scanner parser was written against a JSON shape that tool has never
emitted, and its unit test asserted the same invention, so it passed while the
adapter could not decode a single real scan. Checkov (B2) has the identical
problem and is still broken. Semgrep and TruffleHog parsers have **never been
run against real tool output** and carry the same risk.

Every adapter needs a captured-output fixture taken from the real tool, plus an
opt-in live test in the shape of `internal/tools/live_test.go`.

---

## B. Spec compliance — the design doc says X, the code does Y

### C1. `call_graph` is not sharded
§6.4 requires it reuse the API sharding machinery with the same domain labels.
`SelectCallGraphGrouping` exists and is tested; the call graph is still written
as one flat file. Needs a `CallGraphIndex` schema, a writer and Markdown
renderers, mirroring the API path.

### C2. Applicability uses the wrong enum
§7.7 requires `applicable | not_applicable | uncertain`. The output emits
`succeeded`, reusing the run-status enum, and `uncertain` does not exist in
`internal/schema/status.go`. This conflates "we will run this" with "this ran
successfully" and undermines §2.2's rule about never collapsing states.

Related: a stage disabled via `stages:` is now correctly omitted from the
applicability table, but "disabled by config" and "not applicable to this repo"
should be distinguishable, with a reason.

### C3. `mode: fast | complete` changes nothing
Validated and recorded in the manifest; no stage consults it. §5 and §12 define
it as controlling analysis depth, and §12 states `--mode complete` must always
run at full depth regardless of the estimate.

### C4. Timeouts are global, not per-stage
§8 specifies `timeouts.per_stage_seconds`. `RunScan` wraps the whole run in one
context, so the value means "total scan budget". A single slow adapter consumes
the allowance for all of them.

### C5. `exclude` reaches only two adapters
Passed to the Semgrep and call-graph adapters. The check engine's file walk,
`api_extract`, `orm_introspect`, Checkov, OSV-Scanner and TruffleHog all ignore
it, so `vendor/` and `node_modules/` are still scanned.

### C6. No tree-sitter
§5e/§5f specify AST-based extraction for the ORM and API adapters, and §4 lists
tree-sitter in the toolkit. `init` now installs the tree-sitter binary, but no
adapter uses it and there is no Go binding in `go.mod`. Both adapters remain
regex-based, which is the root cause of B3.

### C7. `estimate` is not computed
`estimated_duration_seconds` is always 0, so §12's `auto` mode threshold
behaviour — proactively suggesting `--incremental` or `fast` on large repos —
has nothing to act on.

---

## C. Distribution and release

### D1. The Docker image ships no tools
§3 and §10 state the image *is* the initialized state, with binaries baked in at
the versions pinned in a checked-in default `tinkit.lock`. The runtime stage
installs `ca-certificates git` and nothing else, and **no default `tinkit.lock`
is checked into the repo**. `docker run … scan` fails at the first tool-backed
adapter.

### D2. No SBOM, no signing
§10 and §15 require an SBOM (syft) and cosign/sigstore image signing on every
release. `release.yml` generates checksums only.

### D3. README install commands 404
Documented as `tinkit-linux-amd64`; `make release` produces
`tinkit-$(VERSION)-linux-amd64`. Every copy-paste install in the README fails.
The README also still describes `tinkit init` as fetching all tools, without
mentioning the externally installed ones.

### D4. Repo housekeeping
An untracked stale `tinkit.exe` and a `dist/` directory sit in the repo root, and
a stray `-p` directory was created by `make release` on Windows (`mkdir -p` is
not a Windows flag — the Makefile's release target is POSIX-only).

---

## D. Test and fixture debt

### E1. No golden files
§14 and Phase 8 call for checked-in expected manifest and shard output compared
field-for-field. The new integration tests assert structural invariants — that
pointers resolve, archives are self-contained, output is byte-identical across
runs — which is stronger than nothing but is not golden-file testing.

### E2. Two fixtures missing
`fixture-java-spring` (JVM ecosystem detection) and `fixture-polyglot-monorepo`
(applicability under ambiguity) are specified in §14 and do not exist.

### E3. No speed benchmark
§14 requires `check` to stay in single-digit seconds on ~100k LOC, and that
structural classification not meaningfully change that budget. No benchmark
exists. Current observed timings are sub-second on small fixtures, so there is
headroom, but nothing guards it.

### E4. `cli` coverage is ~6%
Thin glue, and the behaviour behind it is now covered by engine and tools
integration tests — but the exit-code contract (§5: 0/1/2/3/4) has no test at the
CLI boundary, and exit codes are what CI gates on.

---

## E. Explicitly deferred (not blockers)

Per design doc §16 and §17, out of scope for v1 by decision rather than oversight:
MCP server, community detector plugins, incremental scanning mechanics, full
CodeQL integration, manual `code_organization` override, monorepo sub-scanning,
run-history pruning, branch-aware diffing, arbitrary tree scanning, graceful
partial-result output, call-graph route-visibility metadata, and an upstream tool
compatibility policy.

Two of these are worth promoting early: **graceful partial results** (§17.6)
matters more now that one broken adapter aborts an otherwise good scan, and an
**upstream compatibility policy** (§17.8) is no longer theoretical — the
osv-scanner v1→v2 CLI break and the Checkov shape mismatch are both instances of it.

---

## Suggested order

1. **B2 Checkov parser** — one adapter, well diagnosed, unblocks a whole category.
2. **B5 real fixtures for every adapter** — do this *with* B2 so the fix stays fixed, and it will likely surface the Semgrep and TruffleHog equivalents.
3. **B3 ORM adapter** — path normalization and `__tablename__` are quick; types and relationships want C6.
4. **B4 secret fixture** + the verified/unverified decision.
5. **B1 Semgrep** — the design decision. Everything above is independent of it; nothing below is.
6. **C2, C4, C5** — small spec-compliance corrections, roughly a day together.
7. **D1 Docker + default lockfile** — needs B1 resolved first, since the image must bake in whatever the SAST answer turns out to be.
8. **C1 call_graph sharding**, then **D2/D3**, then the remaining test debt.

Items 1–4 are the difference between "the pipeline runs" and "the output is
trustworthy". Item 5 is the one real architectural decision left.
