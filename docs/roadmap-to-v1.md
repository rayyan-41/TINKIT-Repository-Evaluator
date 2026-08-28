# Tinkit — What's Left for a Working v1

**Status as of 2026-08-21**, after the sixteen-commit pass that followed the
original survey. Everything below was verified by running the binary against
real repositories and real tool output, not by reading code.

---

## Where it stands

All eight categories produce trustworthy output, and every one of them accounts
for itself in the manifest: `succeeded`, `succeeded_empty`, `not_applicable`
with a reason, or `failed` with a reason. None of them can silently report
nothing any more.

Verified end to end on `fixtures/fixture-python-fastapi`: 5 endpoints, table
`users` with a unique `String(50)` column, 43 CVEs across 6 packages, 2 IaC
findings, 1 AWS-shaped secret at `auth/routes.py:30`, and 4 high-severity SAST
findings including the planted `sqlalchemy.text` injection.

Verified end to end on a real 331 MB Python repository (13k files, 101 source
files after exclusions, 10,239 LOC): `check` in 4.5s, `scan` in 23s, all eight
categories accounted for, 34 KB of total output against 449 KB of source — a
13x reduction, which is the proposition the tool exists to make.

### Category status

| Category | Tool | State |
|---|---|---|
| `dependencies` | OSV-Scanner | **Working** — 43 CVEs with correct CVSS bands and fixed versions on the fixture; correctly reports "manifests scanned, nothing known" apart from "no manifests found" |
| `api` | regex extraction | **Working** — FastAPI, Flask, Django, Express, Rails and Spring, with class-level base paths and handler names; route/directory/stem grouping with fallback chain |
| `git_history` | `git` | **Working** — and a tree that is not a git working copy is `not_applicable`, not a stage failure that takes the run down |
| `secrets` | TruffleHog | **Working** — detects the planted fixture credential at the right line with the readable detector name, never carries a raw value, never verifies against a third party |
| `database` | ORM regex + JPA + raw SQL DDL | **Working** — SQLAlchemy (1.x and 2.0), Django and JPA/Hibernate, with column types, constraints, defaults and relationships; raw SQL DDL for repos without an ORM |
| `platforms` | Checkov | **Working** — reads the real `results.failed_checks` shape, handles the multi-framework array, survives being pointed at another drive |
| `security` | Opengrep | **Working** — opengrep replaced Semgrep, which publishes no release binaries and has no Windows build |
| `call_graph` | Opengrep | **Honest** — `not_applicable` with a reason unless `call_graph.rules` is set; see C1 |

---

## A. Blockers — all cleared

### B1. Semgrep cannot be installed ✅
Resolved by adopting **opengrep**, the maintained open-source fork of Semgrep's
OSS engine. Same command line, same JSON, standalone executables for every
platform Tinkit targets. Semgrep remains in the catalog as an alternate, used
only if the user has installed it and opengrep is absent.

### B2. The Checkov adapter never sees any findings ✅
The adapter now decodes `results.failed_checks`, handles the JSON array Checkov
emits when several frameworks match, and treats exit 1 as "misconfigurations
found" rather than as a generic error. Two further crashes were found and fixed
along the way: Checkov walked its own 50 MB PyInstaller executable inside
`.tinkit`, and its `--skip-path` handling joins a list into one regex
character-by-character, so any metacharacter in an exclusion is fatal.

### B3. The ORM introspection adapter reports wrong data ✅
`__tablename__` and `db_table` now win over the class name, `String(50)` keeps
its closing paren, paths are forward-slashed, and `unique`, `nullable`,
`default` and foreign keys are captured. SQLAlchemy 2.0's `mapped_column` with
a `Mapped[T]` annotation is understood, and a declarative base with no columns
is no longer emitted as an empty table.

### B4. No fixture can exercise secret detection ✅
`fixture-python-fastapi` carries a randomly generated AWS-format key pair that
belongs to no account. AWS's own documented example key does not work for this:
TruffleHog carries it on a known-example allowlist and skips it, which was
established empirically rather than assumed. Tinkit runs TruffleHog with
`--no-verification`, so findings are reported and recorded as unverified rather
than transmitted to the issuing provider.

### B5. Adapter parsers are validated against invented fixtures ✅
Every adapter now has a captured-output fixture in
`internal/adapters/testdata/`, taken from a real run of the real tool. Checkov,
TruffleHog and opengrep all had parsers written against shapes no tool has ever
emitted; all three are now asserted against output the tool actually produced.

---

## B. Spec compliance

### C1. `call_graph` is not sharded — **deferred, deliberately**
§6.4 requires it reuse the API sharding machinery. It is not implemented, and
the reason has changed: call-graph extraction reads `from_function` /
`to_function` metadata that only purpose-written rules carry, and no such
ruleset ships. The stage therefore reports `not_applicable` with that reason
rather than running the SAST engine over the whole repository to find nothing —
which is what it used to do, and which was the single most expensive thing in a
scan. Sharding an output that cannot currently be produced would be building the
second half of a feature before the first. It follows a ruleset, not the other
way round.

### C2. Applicability uses the wrong enum ✅
`schema.Applicability` is now its own type with `applicable`, `not_applicable`
and `uncertain`, separate from the run-status enum.

### C3. `mode: fast | complete` changes nothing ✅
`fast` now skips `security` and `call_graph` — the two stages whose cost scales
with codebase size rather than with the number of manifests, models or routes.
They are reported `not_applicable` with a reason naming the mode, so nobody
reads a fast run's empty security section as "this repo is clean".

### C4. Timeouts are global, not per-stage ✅
Each stage gets its own context, created after semaphore acquire so queueing
time is not charged against the budget. A stage that exceeds it is `failed` with
a reason naming `timeouts.per_stage_seconds`.

### C5. `exclude` reaches only two adapters ✅
And then some. There is now one exclusion list in `internal/pathfilter`, used by
every in-process walker *and* handed to TruffleHog, Checkov and the SAST engine.
Before this, three copies had drifted apart and none reached the external tools:
on a real repository TruffleHog reported 38 secrets and every one came out of
`.venv`, `.mypy_cache` or `__pycache__`.

### C6. No tree-sitter — **still open**
§5e/§5f specify AST-based extraction for the ORM and API adapters. Both remain
regex-based. This is the largest piece of real work left, and it is now a
quality ceiling rather than a correctness problem: the regex extractors handle
the mainstream shapes of six frameworks and three ORMs correctly, and each
defect found in them has been fixable. What they cannot do is handle code they
have no pattern for, and they will keep needing patterns.

### C7. `estimate` is not computed — **was wrong in the original survey**
`estimated_duration_seconds` is computed, from total LOC: `LOC/300` under 100k,
`LOC/200` under 500k, `LOC/500` above. It reads as 0 on the fixtures only
because they are tens of lines. The earlier claim that it is "always 0" was an
error.

---

## C. Distribution and release

### D1. The Docker image ships no tools ✅
`TINKIT_HOME` names a prepared directory holding `bin/` and the `tinkit.lock`
that describes it. The image builds that directory by running `tinkit init`,
which exits non-zero if any download fails, so the build verifies itself. A
mounted repository with no lockfile of its own falls back to the image's, which
keeps §9's version check alive instead of silently skipping it. The runtime base
is Debian rather than Alpine: Checkov is a PyInstaller bundle and the rest of the
toolkit is glibc-linked, and on musl they fail at load time or mid-scan.

**Verified** on 2026-08-21: `docker run -v <repo>:/repo tinkit scan` on
fixture-python-fastapi reproduces the native result exactly -- 4 SAST findings,
1 secret, 43 vulnerabilities across 6 packages, 2 IaC findings, 1 table, 5
endpoints -- with `git_history` correctly `not_applicable`, since a bind mount
carries no history.

Building it found the defect the design note had backwards. Alpine was ruled out
because checkov needs glibc; bookworm turned out to be too *old* a glibc, and
checkov's bundle died in the loader on every scan. The base is trixie, and the
tools stage now runs each downloaded binary once: `tinkit init` only downloads,
so without that the build could report "6 of 6 installed" and publish an image
that could not execute one of them.

### D2. No SBOM, no signing ✅
syft produces an SPDX SBOM from the source tree, its hash goes into
`checksums.txt`, and cosign signs that file — one signature covering every asset
through its hash. The image is signed by digest rather than by tag, with an
SPDX attestation. Both keyless, so there is no private key to store or rotate.

**Partly verified**: the v0.9 tag ran the pipeline. Six binaries, checksums, the
SPDX SBOM, a cosign signature and its certificate are attached to the release,
and the published `tinkit-linux-amd64` downloads from the URL the README gives,
reports `v0.9 (b2e5d44)` and matches its published checksum. Image signing and
the SPDX attestation are still unproven, because the Docker job failed before
reaching them: ghcr.io rejects an uppercase repository name and
`github.repository` is "rayyan-41/Tinkit". Fixed, along with the missing QEMU
setup that would have failed the linux/arm64 leg immediately afterwards.

### D3. README install commands 404 ✅
Release assets no longer carry the version in the filename, so
`releases/latest/download/tinkit-linux-amd64` — the URL the README hands people
— resolves. The version travels in the tag and in the binary. Relatedly, both
the Makefile and the release workflow were passing `-X main.version` into a
`main` package that declared no such variable, so the linker discarded it and no
build could report which release it was; `tinkit --version` now works.

### D4. Repo housekeeping — **mostly done**
The `mkdir -p` in the release target — the line that created a literal `-p`
directory whenever make fell through to `cmd.exe` on Windows — is gone; `go
build` creates its own output directory. `checksums` falls back to `shasum`
where coreutils is absent. A stale `tinkit.exe` and a `dist/` directory may
still sit in a working copy; both are gitignored build output and neither is
tracked.

---

## D. Test and fixture debt

### E1. No golden files ✅
One checked-in expected `check` result per fixture, in
`internal/engine/testdata/golden/`. `check` only, deliberately: it depends on no
external tool, so the golden files stay meaningful in CI and on a machine that
has never run `tinkit init`. Regenerate with `-update-golden`.

### E2. Two fixtures missing ✅
`fixture-java-spring` and `fixture-polyglot-monorepo` both exist. Building them
was not a formality — it surfaced four real defects, because nothing in the
repository had ever pointed Tinkit at Java: `security` and `call_graph` asked
whether the repo was Python or JavaScript, the database category could not read
JPA at all, Spring routes were published without their controller's base path,
and TypeORM matched on `@Entity` alone.

### E3. No speed benchmark ✅
`TestCheckSpeed_100kLOC` generates a ~100k LOC tree and holds `check` to §14's
single-digit-second budget. Its first run said fifteen seconds. The profile put
nearly two thirds of that inside `countLines` — one file open per source file,
strictly serially, essentially all of it waiting on the filesystem. Counting now
runs across a bounded worker pool, writing into a slice indexed by walk position
so aggregation order does not depend on which goroutine finished first. 15.3s to
1.5s.

### E4. `cli` coverage is ~6% ✅
The exit-code contract is now tested at two levels: a table over `ExitCodeFor`
including an error wrapped twice through `fmt.Errorf`, and a process-level test
that builds the binary and reads the code the shell actually sees. Codes 0, 1, 2
and 4 are covered. Code 3 — stage failure — is exercised by the engine tests but
not at the process boundary, because forcing a genuine tool failure
deterministically needs a tool that is not guaranteed to be installed.

---

## E. What is actually left

In rough order of value:

1. **C6, tree-sitter.** The regex extractors are correct on what they recognize
   and blind to everything else. This is the ceiling on the API and database
   categories.
2. **C1, a call-graph ruleset**, and then its sharding. Nothing downstream can
   be built until edges exist.
3. **Publish the image.** Everything else in D1 and D2 is now verified against
   a real release; what remains is one tag to prove the GHCR push, the image
   signature and the SPDX attestation, none of which have run.
4. **Graceful partial results (§17.6).** Still deferred, and still the right
   call now that no single adapter can take a scan down — but a manifest that
   can mix trustworthy and untrustworthy categories needs the vocabulary to say
   which is which before it is worth having.
5. **An upstream compatibility policy (§17.8).** No longer theoretical: the
   osv-scanner v1→v2 CLI break, the Checkov output shape, Semgrep's
   disappearance from GitHub releases, and TruffleHog's self-updating binary are
   four instances in one codebase.

Everything else on the original list — MCP server, community detector plugins,
incremental scanning mechanics, full CodeQL, manual `code_organization`
override, monorepo sub-scanning, run-history pruning, branch-aware diffing — is
out of scope for v1 by decision, per §16 and §17.

---

## Appendix: the recurring cause

Two failure modes account for most of what was fixed here, and both are worth
naming because they will recur.

**Parsers written against imagined output, unit-tested against the same
invention.** OSV-Scanner, Checkov and TruffleHog all shipped structs no real
tool has ever emitted, each with a passing test asserting the fiction. The fix
is not "write better parsers"; it is that a parser's fixture must be captured
from the tool, and a tool-backed adapter must be run against a real tool before
it is believed.

**Host-dependent normalization of data that is not host paths.** Every
adapter turned a tool's reported path into a repo-relative one with
`filepath.ToSlash` and `filepath.Rel`, which split on the *running* machine's
separator. The fixtures in `internal/adapters/testdata` were captured on
Windows, so on Linux CI the parsers returned `\main.tf` and full `D:\...`
paths while the same tests passed on the machine they were written on. Section
2.1's determinism has to hold across platforms, not merely across runs on one,
and the suite now runs on both. `pathfilter.Slash` and `pathfilter.Relative`
are the only place a path is normalized.

**Multiplicative cost that nobody measured.** The detector engine walked the
tree once per rule — about ninety times, three minutes and seventeen seconds on
a 13k-file repository. The SAST engine ran twice over the whole repository with
identical arguments. Every scan paid half a minute probing tool versions. Line
counting opened one file at a time, serially. None of these were subtle, and
none were noticed until something measured them, which is what the speed test
now does.
