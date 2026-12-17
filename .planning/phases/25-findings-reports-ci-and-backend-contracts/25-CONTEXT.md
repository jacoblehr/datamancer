# Phase 25: Findings, Reports, CI, and Backend Contracts - Context

**Gathered:** 2026-12-17
**Status:** Ready for planning

<domain>
## Phase Boundary

Persist, query, export, and gate authoritative compare findings and summaries (FND-01 through FND-06). Findings remain addressable through run history, replay, and run comparison, including after a configured CI failure. This phase provides backend contracts for the Phase 26 desktop investigation UI; it does not implement that UI or Phase 27 value tracing and benchmarking.

</domain>

<decisions>
## Implementation Decisions

### Authoritative findings
- **D-01:** Persist the findings and complete summary produced by each compare step before any downstream transform. Exports, CI, and history use this saved result, not the final pipeline dataset. Later filters, sorts, and projections can change pipeline output without changing the saved evidence or CI outcome.
- **D-02:** Keep each compare step's findings and summary separately addressable within a run. Replays and subsequent runs must not overwrite earlier findings. Carry forward Phase 24's categories, finding granularity, deterministic order, and source row IDs; add expected and actual raw keys for FND-01. Summary counts do not depend on whether match rows are emitted.

### Reports
- **D-03:** HTML is self-contained and bounded. Show full summary counts, comparison policy, and input and recipe fingerprints. Allocate sample space to each nonempty discrepancy category, use deterministic ordering, and label the shown and omitted counts per category.
- **D-04:** Stream the entire saved findings artifact as CSV or JSON without applying the HTML sample cap. Identical inputs and recipe yield byte-identical exports; volatile run metadata must not affect export bytes.

### CI gate
- **D-05:** Evaluate `fail_on` against the authoritative per-step comparison results. Keep the requirements' default (all except `match` and `tolerated`). Persist the findings and summary before returning exit code `3` for a configured failure.
- **D-06:** On exit `3`, print a concise summary with the run ID and which compare steps and categories triggered the gate. Generate a report only on explicit request.

### Backend filters and pagination
- **D-07:** Support category, field, and exact normalized key filters, including the full composite key. Scope queries to a run and compare step and paginate the saved result in canonical order with a bounded page size.

### Planner's discretion
- Choose persistence and retention wiring, endpoint and pagination mechanics, CLI message formatting, and the HTML row limit and allocation algorithm. Preserve the observable behaviors above and reuse established conventions where practical.

</decisions>

<canonical_refs>
## Canonical References

**Downstream agents MUST read these before planning or implementing.**

- `.planning/ROADMAP.md` §Phase 25 — scope, dependency, and success criteria.
- `.planning/REQUIREMENTS.md` §Findings and reporting — FND-01 through FND-06 and the default CI gate.
- `.planning/PROJECT.md` — milestone context and the raw-key work deferred from Phase 24.
- `.planning/phases/24-compare-contract-and-core-engine/24-CONTEXT.md` — compare direction, classifications, output granularity, summary, ordering, and source evidence.
- `.planning/phases/24-compare-contract-and-core-engine/24-VERIFICATION.md` — shipped compare behavior and verification evidence.
- `.planning/research/ARCHITECTURE.md` — milestone architecture proposal for snapshots, run metadata, retention, backend queries, and reports. Follow the Phase 25 decisions where they supersede the proposal.

</canonical_refs>

<code_context>
## Existing Code Insights

### Reusable assets
- `src/backend/duckdb/compare.go` produces findings and summary data. `src/backend/server/compare_parity_test.go` provides a starting point for shared desktop/CLI verification.
- `src/backend/server/handlers_datasets.go` has bounded dataset query patterns; `src/backend/server/handlers_report.go` and `src/backend/report/report.go` provide existing report surfaces.

### Established patterns and integration points
- SQLite stores run metadata; immutable tabular snapshots are queried through DuckDB. `src/backend/domain/run.go`, `src/backend/store/store.go`, and `src/backend/server/handlers_runs.go` are starting points for retaining and exposing authoritative findings alongside run history.

</code_context>

<specifics>
## Specific Ideas

A recipe that filters out a discrepancy after the compare step can have an empty final output and still exit `3`; the discrepancy remains available in the saved comparison identified by the CLI summary.

</specifics>

<deferred>
## Deferred Ideas

- Partial-key search: revisit only if the desktop investigation workflow demonstrates a need. Exact normalized composite-key filtering is in scope.

</deferred>
