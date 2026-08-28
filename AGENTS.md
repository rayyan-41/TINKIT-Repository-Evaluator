# Tinkit — Agent Guide

This file is the orientation for anyone editing this repository. Read it before
touching code. It is deliberately deep, not just a directory map: the project's
correctness rests on invariants that are invisible from the code alone and that
have been broken repeatedly.

## 1. What Tinkit is

Tinkit is a deterministic repository-analysis CLI. It wraps open-source
static-analysis tools — Opengrep, TruffleHog, OSV-Scanner, Checkov, ripgrep,
tree-sitter, universal-ctags — and emits `tinkit.check.json`, `tinkit.json`
(a manifest of counts and pointers only), `tinkit.md`, and per-category shards
under `.tinkit/latest/`.

Non-goals, stated plainly: no LLM calls, no API keys, no telemetry, no
narrative synthesis. The output is structured JSON and a Markdown projection of
it, nothing more.

Module `github.com/rayyan-41/Tinkit`, Go 1.26.6, MIT.

## 2. Commands to run

These are exactly what the Makefile and `.github/workflows/ci.yml` define:

```
make build            # -> dist/tinkit
make test             # go test ./...
make lint             # go vet ./...
gofmt -l .            # must print nothing; CI job `lint` fails otherwise
go test ./internal/engine -run TestGoldenCheck/fixture-python-fastapi
go test ./internal/engine -run TestGolden -update-golden   # read the diff first
TINKIT_LIVE_TOOLS=1 go test ./internal/tools -run TestLive # network, opt-in
```

CI runs the suite twice: `go test ./... -race` on Linux and `go test ./...
-short` on Windows. `-short` skips the 100k-LOC timing budget, which measures
the runner rather than the code, and the test that builds the binary to read
its exit codes — both already covered on Linux.

Platform caveat, from the Makefile itself: `release`, `checksums` and `clean`
use POSIX shell constructs and are meant to run under `sh` (CI, macOS, Linux,
or Git Bash / WSL on Windows). `build`, `test` and `lint` are single commands
and run anywhere.

Do not reintroduce a `mkdir -p` into the `release` recipe. `go build` creates
its own output directory, and the `mkdir -p` this recipe used to start with
created a literal `-p` directory whenever make fell through to `cmd.exe` on
Windows.

## 3. Architecture and layout

Two-phase pipeline. `check` is a fast probe: it detects languages, frameworks,
ORMs, IaC usage, and produces an applicability table plus a size/cost estimate.
`scan` then runs the orchestrator, which fans out to one adapter per external
tool, groups the API results, and hands everything to the output writer.

| Package | Why an agent cares |
|---|---|
| `internal/cli` | cobra commands; exit-code contract via `ExitCodeFor` |
| `internal/config` | strict validation — unknown key = exit 2 |
| `internal/engine` | check probe, scan orchestrator, grouping, diff |
| `internal/engine/detector` | rule-driven detection; rules embedded via `go:embed` |
| `internal/adapters` | one per external tool + registry fan-out |
| `internal/output` | JSON writers, Markdown projection, run archive |
| `internal/pathfilter` | the **only** place a path is normalized |
| `internal/schema` | output types; `Status` and `Applicability` enums |
| `internal/tools` | catalog, download/verify/extract, bin cache |

On disk, a scan produces `.tinkit/latest/` (the shards the manifest points at),
`.tinkit/runs/{ts}_T{n}_{sha}/` (an archived copy of each completed run), and
`.tinkit/state.json` (the run-number counter).

## 4. Invariants

Each of these is a rule with a consequence. Break one and you have reintroduced
a bug the project has already paid for.

1. **Determinism across platforms, not just across runs.** Same repo + same
   `tinkit.lock` must produce byte-identical output, excluding the fields that
   describe the run rather than the repository: `generated_at`, `timestamp`,
   `duration_ms`, `duration_seconds`, `run_number`, `index`, and — in
   `tinkit.check.json` — `check_id` and `repo`. `normalizeCheck` in
   `internal/engine/golden_test.go` is the authoritative list for `check`.
   Diff two archived runs without excluding all of these and the run counter
   alone reads as a determinism break when nothing is wrong. The suite runs on
   Linux and Windows precisely because this guarantee is cross-platform.

2. **Four statuses never collapse.** `not_applicable` / `succeeded_empty` /
   `succeeded` / `failed` are distinct. `Applicability` is a *separate* enum
   from `Status` (`internal/schema/status.go`) — do not merge them. The
   applicability table used to reuse `Status` and reported "succeeded" for a
   stage that had not been attempted yet.

3. **JSON is truth; Markdown is a pure projection.** Nothing may appear in a
   `.md` that is not derivable from its `.json`. There is no independent
   generation path — the grouping strategy is selected once per run and the
   same result feeds the manifest, the shards, and the Markdown.

4. **`pathfilter.Slash` / `pathfilter.Relative` only.** Never
   `filepath.ToSlash` or `filepath.Rel` on tool output — they split on the
   *running* host's separator. That is why Windows-captured fixtures passed
   locally and failed on Linux CI: `filepath.ToSlash` is a no-op where the host
   separator is already `/`, so Linux parsed `\main.tf` and full `D:\...`
   paths as-is. A tool's output is data, not a host path.

5. **A missing tool is `not_applicable`, never `failed`.** Scan is
   all-or-nothing (§8): one `failed` stage aborts the run, writes no manifest,
   and exits 3. Use `adapters.ToolNotInstalled(...)` /
   `adapters.SkippedForMode(...)` for a stage whose precondition was unmet.
   A tool the user could never install must not take down the seven categories
   that worked.

6. **Every category appears in every manifest**, back-filled from
   `schema.AllCategories`, which must stay sorted (a test asserts it). A
   category that never ran still belongs in the manifest, so a reader can tell
   an inapplicable category from an unsupported one.

7. **`.tinkit/bin` resolves before `PATH`** (`RunOptions.Tool` / `.Lookup`).
   Otherwise the lockfile describes one version while the scan silently runs
   another — the §9 determinism guarantee read at the wrong scale.

8. **Watch for multiplicative cost.** Detectors declare `Signals()` so the
   registry answers all patterns in one pass; tool-version probing is cached in
   `versioncache.go` (checkov takes ~21 seconds just to print its version). The
   9-second `checkBudget` in `speed_test.go` guards this: the detector engine
   once walked the tree once per rule — about ninety times — and nobody
   noticed until something measured it.

## 5. Testing conventions

Stdlib `testing` only — no testify, no mocks. Table-driven `t.Run` subtests.
Three things that are not obvious:

- **Adapter fixtures must be captured from the real tool** into
  `internal/adapters/testdata/`. Three adapters once shipped structs no tool
  has ever emitted, each with a passing test asserting the fiction. A parser's
  fixture must come from the tool, and a tool-backed adapter must run against a
  real tool before it is believed.
- **Golden files cover `check` only**, deliberately — it needs no external
  tool, so goldens stay meaningful in CI and on a machine that never ran
  `tinkit init`. Regenerate with `-update-golden` and read the diff before
  committing: a golden file updated without being read is worse than no golden
  file.
- **Gates, not tags:** `testing.Short()` skips the 100k-LOC speed test and the
  binary-building exit-code test; `//go:build race` / `!race` define
  `raceEnabled` (a timing budget measured under `-race` is measuring the
  detector); `TINKIT_LIVE_TOOLS=1` gates real downloads. `requireFixture`
  fails rather than skips — a renamed fixture must break the suite.

## 6. Exit codes

| Code | Meaning |
|---|---|
| 0 | success |
| 1 | general failure |
| 2 | invalid `tinkit.config` — unknown key or illegal value |
| 3 | a scan stage failed |
| 4 | lockfile/binary version mismatch |

Codes survive `fmt.Errorf("%w")` wrapping: the `exitCoder` interface plus
`errors.As` in `ExitCodeFor` resolve the code through any depth of wrappers.

Two subtleties that bit the project before:

- Code 2 is raised only by `config.ConfigError`. An unparseable `tinkit.lock`
  does not exit 2: `scan` discards the `LoadLock` error, and only
  `VerifyCache` mismatches (exit 4) are enforced.
- Code 3 is exercised by the engine tests but not at the process boundary,
  because forcing a genuine tool failure deterministically needs a tool that is
  not guaranteed to be installed.

## 7. Configuration

Top-level `tinkit.config` keys: `mode`, `exclude`, `stages`, `security`,
`call_graph`, `codeql`, `concurrency`, `timeouts`, `incremental`,
`custom_detectors`.

Unknown keys are a hard failure, validated against the raw YAML *before*
decoding, because `yaml.Unmarshal` silently drops them — a config typo would
otherwise produce a scan that quietly ignored half its settings. The error
names the valid keys at that level.

Adding a key is a four-place edit in three files: the `Valid*Keys` lists in
`internal/config/defaults.go`, the struct in `internal/config/config.go`, the
`configKeySpec` in `internal/config/schema_keys.go`, and `DefaultConfig()` in
`defaults.go`. The `configKeySpec` exists because the level structure must be
data the validator can walk, not something implied by Go struct tags.

Environment: only `TINKIT_HOME` (prepared tool directory; what makes the Docker
image the initialized state) and `TINKIT_LIVE_TOOLS` (opt-in live tests) exist.
No `.env`.

## 8. Three version numbers that must not be conflated

- `tinkit_cli_version` — from the git tag, compiled in via `-X main.version`,
  and recorded in the lockfile as a provenance record.
- `lock_schema_version` — `"1.0"`.
- `tinkit_schema_version` — `"1.0.0"`.

The latter two live in `internal/schema/version.go`. Bumping the schema
version is a breaking change: consumers parse the output against it.

## 9. Conventions

- **Commits:** conventional prefix, lowercase, no scope parens, subject states
  the resulting *behaviour*. Real examples from the log: `fix: stop reporting
  a virtualenv's contents as the repository's`, `perf: index the repo once
  instead of walking it ninety times`.
- **Comments:** the repo's most distinctive convention. Long, explain *why*,
  cite the design-doc section, and name the specific bug the code prevents, in
  past tense. `// normalize the path` would be out of place here. Read
  `internal/pathfilter/normalize.go` and the `Dockerfile` for the register to
  match.
- **Dependencies:** three direct deps — `google/uuid`, `spf13/cobra`,
  `gopkg.in/yaml.v3`. Keep the surface small.
- Branch is `master`; there is no CHANGELOG or VERSION file — release notes are
  generated and the version comes from the tag.

## 10. Docker

The base image is load-bearing. Not Alpine: checkov ships as a PyInstaller
bundle and the rest of the toolkit is glibc-linked, so on musl they fail to
load or fail mid-scan. Not bookworm: it ships glibc 2.36 and checkov's bundle
needs 2.38, so it died in the loader — ``version `GLIBC_2.38' not found`` — and
took the platforms stage down on every scan. The base is trixie.

The `tools` stage smoke-runs `--version` on every binary because `init`
downloads but never executes: without that, a build could report "6 of 6
installed" and publish an image that dies on the user's first scan.

## 11. Where to read more

`docs/tinkit-design-doc.md` is normative and cited throughout the source as
"§N" — resolve any `§` reference in a comment there, not by guessing.
`docs/roadmap-to-v1.md` has current status and the "recurring cause" appendix,
which names the three defect classes that account for most of this project's
rework. Known-open: C1 (call-graph ruleset + sharding) and C6 (tree-sitter).
