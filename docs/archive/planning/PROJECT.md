# Datamancer

Datamancer is a local-first workbench to transform, compare and verify data. It is a desktop app and a headless runner
that share one execution path. Transformation is the foundation, reconciliation is the main use case, verification sets
it apart, and the CLI is how it reaches users. The existing Go/DuckDB backend, Tauri shell and React UI are the
implementation baseline; this is not a greenfield rewrite.

**Primary users:** engineers running data migrations, implementation consultants and data engineers. These people
otherwise use a mix of SQL, Python, spreadsheets and throwaway scripts.

**Core Value:** A user can take two differently structured datasets, establish how they relate, find and explain every
discrepancy, and repeat the whole verification on new data, without uploading data or writing a bespoke application.

## Current Milestone: v0.3 Compare

**Goal:** A user can load two differently structured CSV files, transform them into comparable representations, identify
every declared discrepancy, export a report and save the whole process to run again.

**Target features:**

- Compare step: a recipe step with two inputs. It takes key mappings (including composite keys), field mappings with
  transforms, and numeric tolerances. It sorts records into matches, value discrepancies, missing, unexpected and
  duplicate keys.
- Findings and report: each discrepancy is a row, with summary counts, CSV/JSON/HTML export and CI exit codes.
- Desktop compare view: cell-level difference highlighting, with each finding linked to its source rows and an
  edit-and-rerun loop.
- Trace a value: the original value, each step applied, intermediate values, expected and actual values, and the rule
  that failed.
- Benchmark: a synthetic 100k-record migration with deliberate defects, measuring time, memory and detection accuracy,
  plus a matching example project.

`v0.3` is a GSD milestone identifier, not a release/version bump.

## Requirements

### Validated

- Shared desktop/CLI `workflow.v1` runner, named inputs, column contracts, snapshot-backed steps, data checks with exit
  code 3, and exports (CSV, XLSX, Parquet, SQLite).
- Import from CSV, TSV, XLSX, JSON, Parquet and SQLite, with a full-scan type inference (exact decimals, IDs kept as
  text).
- Run provenance, replay, run comparison, HTML run report, OpenLineage events and inbox automation.
- v0.2: a reconciliation walkthrough using existing operations (Phase 17), and repeatable keyed corrections (Phase 18).
- Typed SQL expressions and a sandboxed SQL step (Phase 23). Machine-readable CLI commands: `steps`, `test`, `inspect`,
  `run --dry-run` and `--json` (Phase 22 step 1).
- ✓ `compare` step: named reference input with inline `reference_steps`, positional composite keys with declared
  normalisation, field mappings with transforms, per-field tolerances, typed comparison, duplicate-safe
  classification and stable source row IDs, identical from desktop and CLI (CMP-01 to CMP-09) — Phase 24.

### Active

- See [REQUIREMENTS.md](REQUIREMENTS.md) and [ROADMAP.md](ROADMAP.md) for the remaining v0.3 phases (25–27).
- Phase 25 must add `expected_raw_key` / `actual_raw_key` finding columns (FND-01); they were deferred from Phase 24.

### Out of Scope

- No internal DAG or graph editor. Reconciliation is a step with a named second input in the existing ordered-step
  model.
- No general orchestration, cloud ETL, connector catalogue, BI dashboards, custom language, plugins or WASM, chatbot
  interface, enterprise governance or streaming.
- Database connectors, exception management and historical trends wait for later milestones.
- Phase 22's assistant (BYOK) is deferred. The product roadmap lists the built-in AI assistant under "Not doing".
- Installable builds (Phase 10 release checks) remain a parallel gate before public release, not a dependency of v0.3.

## Key Decisions

| Decision | Rationale |
|----------|-----------|
| Renamed Refinery to Datamancer, clean break (2026-12-16) | The name is broad enough for transform, compare and verify. There were no signed releases, so no compatibility shims were needed. |
| Reconciliation is the flagship, transformation the foundation | Clear commercial use case (migrations) without abandoning general capabilities. |
| Continue product phase numbering (v0.3 starts at 24) | Align GSD tracking with the existing product roadmap rather than renumbering. |
| `docs/ROADMAP.md` is product intent | `.planning/` tracks the active slice, acceptance evidence and execution state without drafting a second backlog. |
| One shared execution path and immutable source snapshots | Protect desktop/CLI parity and reproducible runs. |
| Recipes stay YAML (`workflow.v1`) | Already versioned in git by users; JSON would be churn without benefit. |
| Compare categories locked: `match`, `value_discrepancy`, `missing`, `unexpected`, `duplicate_key`; field results `equal`, `tolerated`, `different` (Phase 24) | One-way CI and export contract, approved at checkpoint. |
| One finding row per differing field, plus one row per missing/unexpected/duplicate record; columns locked at the 24-02 checkpoint (Phase 24) | Filterable by field; maps onto the Phase 26 diff view. Raw-key columns deferred to Phase 25. |
| Source row identity is a hidden import ordinal carried only by engine-controlled steps; SQL, join, union and aggregate steps break lineage and compare then fails explicitly (Phase 24) | Never renumber rows silently; keeps finding IDs stable for tracing in Phase 27. |

## Evolution

This document evolves at phase transitions and milestone boundaries.

**After each phase transition** (via `/gsd-transition`):

1. Requirements invalidated? → Move to Out of Scope with reason
2. Requirements validated? → Move to Validated with phase reference
3. New requirements emerged? → Add to Active
4. Decisions to log? → Add to Key Decisions
5. "What This Is" still accurate? → Update if drifted

**After each milestone** (via `/gsd:complete-milestone`):

1. Full review of all sections
2. Core Value check — still the right priority?
3. Audit Out of Scope — reasons still valid?
4. Update Context with current state

---
*Last updated: 2026-12-16 after Phase 24*
