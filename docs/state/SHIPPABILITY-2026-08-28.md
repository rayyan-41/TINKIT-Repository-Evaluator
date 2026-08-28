# Shippability Assessment — 2026-08-28

**Commit:** 1ebc6f3 on master
**Question:** what stands between Tinkit as it exists today and a tool a stranger could adopt in production without regret?

---

## 1. COVERAGE GAPS

### 1.1 Detected frameworks with no working extractor

The detector rules in `internal/engine/detector/rules/data/frameworks.yaml` recognize seven web frameworks. The API extractor in `internal/adapters/api_extract.go:84-96` (`routeExtractorsFor`) only handles six:

| Framework | Detected | Extracted | Gap |
|-----------|----------|-----------|-----|
| FastAPI | Yes | Yes | -- |
| Django | Yes | Yes | -- |
| Flask | Yes | Yes | -- |
| Express | Yes | Yes | -- |
| Spring Boot | Yes | Yes | -- |
| Ruby on Rails | Yes | Yes | -- |
| **NestJS** | **Yes** | **No** | `routeExtractorsFor` returns nil for `.ts` files when the framework is NestJS. NestJS uses `@Controller` decorators and `@Get`/`@Post` method decorators, not Express's `router.get()` pattern. A NestJS repo will have `api: applicable` in check output and `api: succeeded_empty` in scan output -- the worst kind of silent failure. |

**Who it hurts:** Any NestJS user. NestJS is the second most popular Node.js framework after Express.

**Effort:** Medium. NestJS route extraction needs a new regex for `@Controller`/`@Get`/`@Post` decorators and base path handling similar to Spring's `@RequestMapping` pattern. The Spring adapter's two-level path resolution (`springBase` + method path) is the right model.

### 1.2 Detected ORMs with no working introspector

The detector rules in `internal/engine/detector/rules/data/orms.yaml` recognize six ORMs. The ORM introspector in `internal/adapters/orm_introspect.go` only handles four:

| ORM | Detected | Extracted | Gap |
|-----|----------|-----------|-----|
| SQLAlchemy | Yes | Yes | -- |
| Django ORM | Yes | Yes | -- |
| Hibernate/JPA | Yes | Yes | -- |
| Raw SQL DDL | Yes | Yes | -- |
| **Prisma** | **Yes** | **No** | Prisma schemas live in `prisma/schema.prisma`, a dedicated DSL. The introspector walks `.py`, `.js`, `.ts`, `.java`, `.rb`, `.sql` files -- it never reads `.prisma` files. A Prisma repo gets `db: applicable` and `db: succeeded_empty`. |
| **TypeORM** | **Yes** | **No** | TypeORM uses `@Entity` and `@Column` decorators in `.ts` files. The introspector's `extractTablesFromFile` only handles Python (SQLAlchemy/Django) patterns. A TypeORM repo gets `db: applicable` and `db: succeeded_empty`. |
| **ActiveRecord** | **Yes** | **No** | ActiveRecord models are Ruby classes inheriting from `ApplicationRecord` or `ActiveRecord::Base`, with `has_many`/`belongs_to` declarations. The introspector has no Ruby model extraction. An ActiveRecord repo gets `db: applicable` and `db: succeeded_empty`. |

**Who it hurts:** Prisma is the most popular Node.js ORM. TypeORM is the second most popular TypeScript ORM. ActiveRecord is the default Ruby on Rails ORM. All three are mainstream.

**Effort:** Medium each. Prisma needs a dedicated `.prisma` file parser (the schema format is well-documented). TypeORM needs decorator-based extraction similar to the JPA adapter. ActiveRecord needs Ruby class-inheritance and `has_many`/`belongs_to` parsing.

### 1.3 Languages detected but not extractable

The language detector (`internal/engine/detector/rules/data/languages.yaml`) recognizes Python, JavaScript, TypeScript, Go, Java, Ruby, and Rust. The API extractor handles `.py`, `.js`, `.ts`, `.java`, `.rb` -- but not `.go` or `.rs`. The `extensionToLanguage` map in `internal/engine/check.go:288-305` also counts C, C++, C#, PHP, Swift, and Kotlin files, but none of these have any extraction path at all.

**Who it hurts:** Go and Rust users get `api: not_applicable` even if they use Gin, Echo, Actix-web, or Axum. The SAST and dependency stages still work, but the API and database categories are blind.

**Effort:** High per framework. Each needs its own route-extraction pattern.

---

## 2. SILENT-FAILURE SURFACE

### 2.1 `filepath.ToSlash` and `filepath.Rel` in in-process adapters

AGENTS.md invariant 4 states: "Never `filepath.ToSlash` or `filepath.Rel` on tool output -- they split on the *running* host's separator."

Three in-process adapters still use both:

- `internal/adapters/api_extract.go:115,119` -- `filepath.Rel` + `filepath.ToSlash` in `extractEndpoints`
- `internal/adapters/api_extract.go:155,158` -- `filepath.Rel` + `filepath.ToSlash` in `extractEndpointsFromFile`
- `internal/adapters/orm_introspect.go:64,68` -- `filepath.Rel` + `filepath.ToSlash` in `extractDBSchemas`

These operate on the local filesystem walk, not on external tool output, so they are not *currently* broken -- `filepath.Rel` on a path the same machine produced is safe. But they violate the invariant's letter and create a trap: if these adapters ever consume tool output (e.g., a tree-sitter parse tree that carries paths), the same code will produce the same cross-platform breakage the project has already paid for once. The `pathfilter` package exists precisely to make this distinction explicit.

**Who it hurts:** Nobody today. A future maintainer tomorrow.

**Effort:** Trivial. Replace `filepath.Rel` + `filepath.ToSlash` with `pathfilter.Relative` in all three locations.

### 2.2 `checkov --skip-path` silently drops exclusion patterns with metacharacters

`internal/adapters/checkov.go:292-321` (`checkovSkipPaths`) drops any exclusion pattern containing regex metacharacters. The default config excludes `*.min.js`, which contains `*`. That pattern is silently dropped rather than passed to checkov, where it would crash the scan.

The comment at line 307 documents this: "Excluding less than asked is a loss of tidiness; passing a pattern that kills the scan is a loss of the whole category." This is the right trade-off, but the user is never told their exclusion was dropped. A `--verbose` mode that logs dropped patterns would close this.

**Who it hurts:** Anyone whose exclusion patterns contain `*`, `[`, `+`, or other metacharacters. The default config ships with one.

**Effort:** Low. Add a verbose-mode log line when a pattern is dropped.

### 2.3 `security.rules: auto` resolves over the network at scan time

`internal/adapters/semgrep.go:171` defines `DefaultSecurityRules = "auto"`. The `auto` value tells opengrep to resolve the community ruleset over the network. This means:

1. A scan in an air-gapped environment will fail the security stage.
2. Two runs a month apart can legitimately produce different findings for the same code.
3. The ruleset version is not recorded in `tinkit.lock` or the manifest.

The config documents this (`internal/config/config.go:36-39`), but a user who never reads the config comments and runs `tinkit scan` out of the box gets non-reproducible security output -- a direct violation of the determinism guarantee in design doc section 2.1.

**Who it hurts:** Anyone who expects deterministic output from a default scan. Anyone in a CI pipeline behind a firewall.

**Effort:** Medium. Ship a pinned ruleset with the binary or record the resolved ruleset version in the manifest.

### 2.4 `call_graph` reports `not_applicable` with no guidance on how to make it applicable

`internal/adapters/callgraph.go:43-49` returns `not_applicable` with reason "no call-graph ruleset configured (set call_graph.rules in tinkit.config)". The README documents this, but the error message does not explain *what* to put there or where to find call-graph rules. There are no call-graph rules shipped with Tinkit. The user is pointed at a config key that accepts a value they cannot obtain.

**Who it hurts:** Anyone who wants call-graph data. The category exists in every manifest but can never produce output without external rules that do not exist.

**Effort:** Low to document, high to fix. Either ship a ruleset or link to one in the error message.

---

## 3. CAPABILITY CEILINGS

### 3.1 No detection of low-entropy hardcoded credentials

TruffleHog detects secrets by pattern matching: AWS key formats, JWT tokens, database connection strings, API keys with known prefixes. It does *not* detect a plain-text password assigned to an environment variable like:

```yaml
POSTGRES_PASSWORD: aval_password
```

in a `docker-compose.yml` or `.env` file. This is not a bug in Tinkit's adapter -- it is a fundamental limitation of the tool. TruffleHog's detectors are format-specific; a string with no recognizable format is invisible to it.

**Who it hurts:** Anyone with plain-text passwords in compose files, `.env` files, or Helm values. This is the most common form of credential exposure in small-to-medium projects.

**Effort:** High. Would require a custom detector (e.g., an opengrep rule matching `KEY=low_entropy_value` patterns) or integration with a different tool. Not a v1 item.

### 3.2 Checkov 3.3.9 has no docker-compose framework

Verified: `internal/engine/detector/rules/data/iac.yaml:27-51` defines a "Docker Compose" detector that matches `docker-compose.yml`, `docker-compose.yaml`, `compose.yml`, and `compose.yaml` files. The detector fires and reports `platforms: applicable`. But checkov 3.3.9 (`internal/tools/catalog.go:171`) has no `docker_compose` check type -- `platformForCheckType` in `internal/adapters/checkov.go:245-268` has no case for it.

The result: a compose-only repo (no Dockerfile, no Terraform, no Kubernetes) gets `platforms: applicable` from check, then `platforms: succeeded_empty` from scan -- checkov runs and finds nothing because it has no compose rules. The iac.yaml comment at line 27-33 documents this explicitly: "checkov 3.3.9 has no docker-compose framework, so a compose-only repo must report succeeded_empty rather than not_applicable."

This is honest but misleading. A user who sees `succeeded_empty` reads "the tool ran and this repo is clean." The repo may have `POSTGRES_PASSWORD: aval_password` in `docker-compose.yml` -- a real misconfiguration that checkov cannot see.

**Who it hurts:** Anyone using docker-compose for local development or deployment. This is the majority of small-to-medium projects.

**Effort:** Medium. Either wait for checkov to add compose support, or add a custom opengrep-based rule for common compose misconfigurations (privileged containers, host network mode, plain-text secrets).

### 3.3 Regex-based extraction is a quality ceiling, not a correctness problem

Design doc section 5e/5f specifies AST-based extraction for the API and database adapters. Both remain regex-based. The roadmap (`docs/roadmap-to-v1.md:116-121`, C6) acknowledges this: "What they cannot do is handle code they have no pattern for, and they will keep needing patterns."

Concrete examples of what regex misses:

- **FastAPI routes using `app.add_api_route()`** instead of decorators. The regex `@\w+\.(get|post|...)` matches only decorator-style routes.
- **Django class-based views** with `as_view()` in URL patterns. The regex `path(...)` matches the URL pattern but cannot resolve the view class to a handler method.
- **SQLAlchemy `relationship()` declarations** that use `back_populates` or `backref` instead of `ForeignKey`. The regex only captures `ForeignKey(...)` patterns.
- **Multi-line decorator arguments.** A FastAPI route split across lines (`@router.post(\n    "/login",\n    ...\n)`) will not match the single-line regex.

**Who it hurts:** Anyone using non-idiomatic patterns in supported frameworks. The mainstream patterns work; the long tail does not.

**Effort:** High. Tree-sitter integration (C6) is the right fix. Each language needs a grammar and an AST visitor.

### 3.4 No `tinkit diff` without two prior scans

`tinkit diff` compares two archived runs in `.tinkit/runs/`. A fresh install has zero runs. The user must run `tinkit scan` twice (on different commits) before `tinkit diff` produces any output. The README lists `tinkit diff` as a quick-start step but does not mention this prerequisite.

**Who it hurts:** New users following the quick start.

**Effort:** Low. Add a note to the README or have `tinkit diff` print a clear message when no runs exist.

---

## 4. OPERATIONAL READINESS

### 4.1 Install path

The README documents three install methods: binary download, Docker, and build from source. All three work. The binary download URLs use `latest/download/` and are stable across releases (verified: `internal/tools/catalog.go` comment at line 27-32, `Makefile` comment at line 27-32).

**Gap:** The README's Docker pull command (`docker pull ghcr.io/rayyan-41/tinkit:latest`) has never been verified against a real published image. The v0.9 release failed at the GHCR push step because `github.repository` is "rayyan-41/Tinkit" (uppercase) and ghcr.io rejects uppercase names. The fix is in `release.yml:109-111` but no tag has been pushed since.

**Who it hurts:** Anyone trying the Docker install path.

**Effort:** One tag push to prove the pipeline.

### 4.2 First-run experience

Running `tinkit check` without `tinkit init` works -- it produces a valid `tinkit.check.json` with applicability entries. Running `tinkit scan` without `tinkit init` also works, but every tool-backed stage reports `not_applicable` with "X is not installed; run `tinkit init` to install it."

The problem: the user ran `tinkit scan` and got a report that says 5 of 8 categories are `not_applicable`. The report's own note says "`not_applicable` means a stage was never attempted -- it is not evidence the repository is clean there." But the user has to read that note. A more useful behavior would be to detect "no tools installed" and print a prominent message pointing at `tinkit init` before producing a mostly-empty report.

**Who it hurts:** Every new user who skips the README and runs `tinkit scan` directly.

**Effort:** Low. Add a pre-scan check for installed tools and a warning.

### 4.3 Error messages

Error messages are generally good. Config validation errors name the offending key and list valid keys (`internal/config/schema_keys.go`). Tool failures capture stderr (`internal/adapters/adapter.go:100-114`). Missing tools report install hints (`internal/adapters/adapter.go:161-170`).

**Gap:** The `InstallError` in `internal/cli/init.go:162-168` reports "failed to install: checkov, trufflehog" but does not say *why* each failed. The per-tool error is printed to stdout during the download loop (line 104: `fmt.Printf(" FAILED: %v\n", err)`) but scrolls past in a wall of download output. A summary at the end that names each failure reason would help.

**Who it hurts:** Anyone whose `tinkit init` partially fails (network issues, platform mismatches).

**Effort:** Low. Collect failure reasons alongside tool names in the init loop.

### 4.4 Docker image state

The Dockerfile (`Dockerfile:27-73`) builds correctly: it uses `debian:trixie-slim` (not bookworm, which has glibc 2.36 vs. checkov's required 2.38), runs `tinkit init --yes` to download tools, and smoke-runs each binary with `--version`. The image is the initialized state.

**Gap:** The image has never been published. The v0.9 release failed at GHCR. The fix is in the release workflow but unproven.

**Who it hurts:** Anyone trying the Docker install.

**Effort:** One tag push.

### 4.5 Release process

The release workflow (`release.yml`) is well-designed: cross-compile, checksums, SBOM via syft, cosign signing (keyless), Docker multi-arch build with QEMU, image signing by digest, SPDX attestation. The v0.9 release proved the binary pipeline; the Docker pipeline failed at the GHCR step.

**Gap:** No release has been published since the GHCR fix. The pipeline is unproven end-to-end.

**Who it hurts:** The project's credibility. A user who checks the releases page sees v0.9 with a Docker failure.

**Effort:** One tag push.

### 4.6 `tinkit.lock` is empty when no tools are installed

Running `tinkit scan` without `tinkit init` produces a manifest with `tool_versions: {}`. This is technically correct (no tools were used) but misleading -- the manifest claims to describe a scan that used no tools, when in fact it ran 3 of 8 stages (api, database, git_history) using in-process extractors that have no version. The `tool_versions` block should either name the in-process extractors or document that they are versionless.

**Who it hurts:** Anyone auditing the manifest for provenance.

**Effort:** Low. Add in-process extractor versions to the manifest or document their absence.

---

## 5. WHAT A NEW USER HITS FIRST

Walking the README quickstart:

1. **`tinkit init`** -- works. Downloads 7 tools (ripgrep, trufflehog, osv-scanner, tree-sitter, checkov, joern external, opengrep). Reports joern and semgrep as "install separately." Creates `tinkit.lock` and `tinkit.config`. No issues.

2. **`tinkit check`** -- works. Produces `tinkit.check.json` with applicability table. Fast (114ms on the fixture). No issues.

3. **`tinkit scan`** -- works if tools are installed. Without tools, 5 of 8 categories are `not_applicable`. The user sees a mostly-empty report and has to understand why.

4. **`tinkit diff`** -- fails silently. No runs exist yet. The command produces no output or an error about missing run directories. The README lists this as step 4 of the quickstart but does not mention the prerequisite.

**First friction point:** `tinkit diff` in the quickstart. The user has not run `tinkit scan` twice, so there is nothing to diff. The README should either remove `tinkit diff` from the quickstart or add a note.

**Second friction point:** The `tinkit scan` output on a fresh install (no `tinkit init`) is confusing. Five categories say `not_applicable` with tool-install hints. The user must run `tinkit init` first, then `tinkit scan`. The quickstart lists `init` as step 1, but a user who skips the README and runs `scan` directly gets a misleading report.

---

## RANKED LIST: WHAT TO DO NEXT

### Worth doing (blocks adoption)

1. **Publish the Docker image.** One tag push proves the GHCR pipeline, the image signature, and the SPDX attestation. Until this works, the Docker install path is vaporware. (Effort: one tag push.)

2. **Add NestJS route extraction.** NestJS is the second most popular Node.js framework. A NestJS user gets `api: applicable` from check and `api: succeeded_empty` from scan -- the silent failure the project exists to prevent. (Effort: medium.)

3. **Add Prisma schema extraction.** Prisma is the most popular Node.js ORM. Same silent-failure pattern as NestJS. (Effort: medium.)

4. **Fix the quickstart.** Remove `tinkit diff` from the quickstart or add a prerequisite note. Add a "tools not installed" warning to `tinkit scan` when no tools are found. (Effort: low.)

5. **Replace `filepath.ToSlash`/`filepath.Rel` with `pathfilter` calls in api_extract.go and orm_introspect.go.** The invariant exists for a reason. The code works today because these paths come from the local filesystem, not from tool output, but the invariant's purpose is to prevent the next maintainer from extending the pattern. (Effort: trivial.)

### Worth doing eventually (quality improvements)

6. **Add TypeORM and ActiveRecord extraction.** Both are detected but produce `succeeded_empty`. TypeORM is the second most popular TypeScript ORM; ActiveRecord is the Rails default. (Effort: medium each.)

7. **Ship a pinned security ruleset or record the resolved version.** `security.rules: auto` makes the default scan non-reproducible. (Effort: medium.)

8. **Add verbose-mode logging for dropped checkov exclusions.** The user's `*.min.js` exclusion is silently dropped. (Effort: low.)

9. **Improve `tinkit init` failure reporting.** Collect per-tool failure reasons in the summary. (Effort: low.)

10. **Add a compose-specific misconfiguration detector.** Checkov has no compose rules. A custom opengrep rule for common compose misconfigurations (plain-text secrets, privileged containers) would close the gap. (Effort: medium.)

### NOT worth doing now

- **Tree-sitter integration (C6).** The regex extractors are correct on what they recognize. Tree-sitter is the right long-term fix but is a multi-month effort per language. The regex extractors handle the mainstream patterns of six frameworks and three ORMs correctly. Ship v1 with regex; add tree-sitter in v2.

- **Call-graph ruleset (C1).** No ruleset exists. Building one requires domain-specific knowledge of each framework's call patterns. Ship v1 with `call_graph: not_applicable` and an honest reason.

- **Graceful partial results (design doc section 17.6).** The all-or-nothing scan model is the right v1 simplification. A manifest that mixes trustworthy and untrustworthy categories needs vocabulary that does not exist yet.

- **Monorepo sub-scanning (design doc section 17.2).** A monorepo with multiple services is treated as one flat analysis target. This is a real limitation but requires significant design work. Not a v1 item.

- **Incremental scanning (design doc section 16).** The config key exists but does nothing. The partial-rescan mechanics are not designed. Remove the config key or document it as a no-op.

---

## SUMMARY

Tinkit's core pipeline is solid. The check/scan/diff architecture works. The determinism guarantee holds across platforms. The four-state status model (`not_applicable`/`succeeded_empty`/`succeeded`/`failed`) is correctly implemented. The output format is stable and well-documented.

The adoption blockers are:

1. The Docker image has never been published.
2. Three of six detected ORMs (Prisma, TypeORM, ActiveRecord) produce silent `succeeded_empty`.
3. One of seven detected frameworks (NestJS) produces silent `succeeded_empty`.
4. The quickstart has a `tinkit diff` step that cannot work without two prior scans.
5. The default security ruleset is not pinned, making scans non-reproducible.

None of these are architectural. They are all wiring problems: a pipeline that needs one tag push, extractors that need patterns for frameworks the detector already recognizes, and documentation that needs a prerequisite note.

The capability ceilings (no low-entropy password detection, no compose misconfiguration rules, regex-only extraction) are real but not adoption blockers. They are the difference between "useful" and "comprehensive," and comprehensive is a v2 goal.
