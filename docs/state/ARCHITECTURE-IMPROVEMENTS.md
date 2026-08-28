# Architecture and execution improvements

Written 2026-08-28, after the benchmark fix series (commits `fb51074..eee95f6`).

## The thesis this document optimises for

Tinkit exists so that an agent analysing a large repository does not have to run
a dozen tools and a hundred greps itself. The agent reads a prepared JSON; the
extraction was paid once, deterministically, with no LLM tokens.

The A/B benchmark that produced the recent fixes did **not** test that thesis
fairly. Its target was 13,757 LOC — small enough that the baseline agent could
nearly hold the tree in context, which is the condition under which targeted
grep is cheapest and Tinkit's amortisation is worth least. The one signal that
did point at the thesis was the single-session run: 8 turns and 544k tokens with
Tinkit against 27 turns and 3.48M without. Turn count is what compounds with
repository size, and it is the quantity Tinkit actually suppresses.

Everything below is aimed at making the prepared JSON answer more questions
without the agent falling back to the shell.

---

## A. The output is category-oriented; agents' questions are entity-oriented

**Where:** `internal/output/writer.go`, `internal/engine/scan.go` (shard writing),
the `.tinkit/latest/` layout in design doc §3.

Shards are `security.json`, `database.json`, `api/`. But an agent rarely asks
"list all SAST findings". It asks *"what touches authentication?"* or *"what is
risky in the payments module?"* — and to answer either, it must read every shard
and join them itself. That join is the work we are supposed to have removed.

Design doc §1 forbids **narrative synthesis**, and it should. An index is not
synthesis. Emitting "these three records share a file" states a fact; it does
not interpret it.

**Add** `.tinkit/latest/index/`:
- `by_file.json` — path → every finding, endpoint, table, and commit touching it
- `by_module.json` — directory rollup, using the structural classification
  `check` already computes (`internal/engine/classifier.go`)
- `by_symbol.json` — symbol → file:line (see item E; `universal-ctags` is already
  pinned and currently produces nothing)

**Why it moves accuracy:** the most common agent failure in the benchmark was
answering from a partial read. An inverted index makes "did I see everything
about X" a lookup instead of a judgement.

---

## B. Nothing links findings across categories

A secret at `auth/routes.py:30`, a SAST finding at `auth/routes.py:30`, and an
endpoint declared in `auth/routes.py` are three unrelated records today. The
agent reconstructs the relationship.

`schema.ComputeFindingID` (`internal/schema/finding_id.go`) already produces a
stable identity per finding. Emit co-location edges from it: same file, same
symbol, same endpoint. Cheap to compute at grouping time, and it converts a
multi-shard read into one hop.

---

## C. The four statuses cannot express partial coverage

This is the sharpest correctness gap, and the recent compose fix exposed it
rather than closing it.

`platforms` on a compose-only repo now reports `succeeded_empty`: checkov ran and
returned nothing. True — and misleading, because checkov 3.3.9 has no
docker-compose framework at all. The user reads "scanned, clean." The honest
statement is "scanned with a tool that cannot read this input."

`not_applicable` / `succeeded_empty` / `succeeded` / `failed` (§2.2) describe
whether the *stage* ran. They say nothing about whether the stage's tool
*covered the inputs present*.

**Add per-category coverage metadata**, not a fifth status:

```
"coverage": {
  "inputs_present":  ["compose.yml"],
  "inputs_analyzed": [],
  "inputs_skipped":  [{"path": "compose.yml",
                       "reason": "checkov 3.3.9 has no docker_compose framework"}]
}
```

An agent can then distinguish clean from unexamined without reading source. This
generalises: it also covers the `.sql`-only, NestJS, and Prisma cases below.

---

## D. Detector and extractor sets drift with nothing guarding them

Verified today: **6 ORMs detected, 3 extractors exist** (Prisma, TypeORM,
ActiveRecord missing). **7 frameworks detected, 6 extractors exist** (NestJS
missing). Each of those four tells a user "applicable", then returns empty.

That is the same silent-failure shape the benchmark caught twice in other
categories. Nothing prevents a fifth.

**Add a contract test** (`internal/engine/detector` or `internal/adapters`)
asserting that every rule with category `api` or `db` has a registered
extractor, and fail the build otherwise. Then either build the four extractors or
delete the four rules. Advertising coverage that does not exist is worse than
advertising less.

---

## E. The toolkit's own tools are under-used

`universal-ctags` is pinned in `tinkit.lock` and contributes **nothing** to the
output. It is a symbol indexer — precisely the "stop the agent grepping"
primitive. Same for `ripgrep`, used internally but never surfaced as an index.

**Precompute what agents actually ask for**, beyond the churn ranking just added:
- entry points (`CategoryResult.EntryPoints` exists and is barely populated)
- an import/dependency graph between modules
- a symbol index from ctags
- hotspots: churn × finding-density, which is a join of data already present
- test-to-source mapping

Each of these is a question that currently costs an agent several tool calls.

---

## F. Scale mechanics are declared but not built

The thesis is about large repositories; the execution is not yet sized for them.

- `incremental.enabled` is a **config key that does nothing**. Either implement
  partial rescan keyed on git diff, or delete the key. A setting that silently
  no-ops is the same class of lie as a category that silently returns empty.
- `concurrency.max_parallel_stages: auto` literally means **4**
  (`internal/engine/scan.go:42`). On a many-core CI runner that is arbitrary.
- Only `api` shards by size. A 500k-LOC repo's `security.json` is one file.
- A scan does **5 full tree walks plus 2 opengrep passes**. Walk once, feed many.
  The detector engine was already fixed this way once (`perf: index the repo once
  instead of walking it ninety times`); the adapters never were.

---

## G. Determinism has a live hole

`DefaultSecurityRules = "auto"` (`internal/adapters/semgrep.go:171`) resolves the
community ruleset **over the network at scan time**. So the default scan is not
reproducible, the ruleset version is recorded nowhere, and an air-gapped run
fails the security stage. §2.1 calls determinism a hard constraint; this
contradicts it by default.

Pin a ruleset and record its version in `tinkit.lock` and the manifest.

---

## H. Findings carry no provenance or confidence

Each finding names its `source_tool`, but not the tool *version* or *ruleset*
that produced it, and carries no confidence. An agent cannot weigh a
high-confidence CVE against a low-confidence regex match, so it treats them
alike — or re-derives both. `schema.Confidence` exists and is largely unused.

---

## I. No repository-level summary

An agent asking "how large and how risky is this?" must compute it from shards.
The manifest should carry LOC, file count, language mix, finding counts by
severity, and the structural classification — the ten numbers that frame every
follow-up question.

---

## Ranked

**Accuracy first — these change what the output *says*:**
1. **D**, detector/extractor contract test — closes four live silent failures and prevents the next
2. **C**, coverage metadata — the difference between "clean" and "unexamined"
3. **G**, pin the security ruleset — determinism is a stated guarantee, currently untrue by default

**Then token-efficiency — these change how much the agent must do itself:**
4. **A**, the inverted index (`by_file`, `by_module`)
5. **E**, precomputed symbol index and hotspots; use ctags, which is already paid for
6. **B**, cross-category co-location edges
7. **I**, repo-level summary block

**Then scale — these decide whether the thesis holds on a large repo at all:**
8. **F**, one tree walk; real parallelism; sharding beyond `api`; incremental or delete the key

**Deliberately not now:** tree-sitter (multi-month per language, regex is correct
on what it recognises), a call-graph ruleset, monorepo sub-scanning, graceful
partial results.

---

## How to re-test, so the next benchmark actually tests the thesis

The previous design chose a target that could not show the effect. Fix three
things:

1. **Target a genuinely large repository** — 200k+ LOC, thousands of files,
   several languages. Somewhere an agent provably cannot hold the tree.
2. **Measure turns, not just tokens.** Turn count is what compounds with repo
   size, and it was the clearest signal in the last run (8 vs 27).
3. **Ask broad questions, and ask many.** The thesis is amortisation across
   queries. One-shot questions test the condition Tinkit is worst at, and the
   last benchmark spent 42 of its 48 runs there.

Keep from last time: the frozen mechanically-derived answer key, blind scoring,
and control questions where the tool is known to be blind. Those worked.
