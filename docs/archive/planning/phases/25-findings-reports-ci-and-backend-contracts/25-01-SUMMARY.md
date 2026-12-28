---
phase: 25-findings-reports-ci-and-backend-contracts
plan: 01
subsystem: api
tags: [go, duckdb, findings, pagination, parquet]
requires:
  - phase: 24-compare-contract-and-core-engine
    provides: deterministic compare relation, typed summary counts, and source-row identity
provides:
  - raw-key-enriched immutable compare findings snapshots
  - run/compare-step scoped bounded findings query endpoint
  - focused edge-contract coverage for filtering, pagination, ownership, and exact evidence
affects: [phase-25-reporting, phase-26-desktop-investigation]
actuals:
  tokens: 5796
  tasks: 2
  commits: 3
commits: 3
plan_head_before: fe66111baeecb59418aa1d442515c18c27a32d51
plan_head_after: b1044dfd7c44c244412814763b53b1f40447c1be
tech-stack:
  added: []
  patterns: [immutable Parquet findings snapshots, parameterized bounded findings queries, deterministic JSON-array raw keys]
key-files:
  created:
    - src/backend/duckdb/findings_query.go
    - src/backend/duckdb/findings_query_test.go
    - src/backend/duckdb/findings_query_edge_test.go
    - src/backend/server/handlers_findings.go
    - src/backend/server/findings_test.go
  modified:
    - src/backend/duckdb/compare.go
    - src/backend/duckdb/compare_test.go
    - src/backend/server/handlers.go
key-decisions:
  - "Expose findings only through run ID plus compare step ID; clients cannot select arbitrary dataset IDs."
  - "Represent raw composite keys as deterministic JSON-array display text with explicit null components."
  - "Reject partial composite-key filters and cap findings pages at 1000 rows plus the existing value-byte budget."
patterns-established:
  - "Compare snapshots carry expected_raw_key and actual_raw_key beside normalized key columns."
  - "Findings query validation derives key columns from the persisted schema, binds values, and orders by the canonical compare tuple."
requirements-completed: []
coverage:
  - id: D1
    description: "Persisted compare findings include normalized keys, side-specific raw keys, typed values, decimal evidence, and source row IDs."
    requirement: FND-01
    verification:
      - kind: integration
        ref: "src/backend/duckdb/findings_query_test.go#TestCompareRawKeyAndFindingsQueryPersisted"
        status: pass
    human_judgment: false
  - id: D2
    description: "Run/compare-step scoped findings pages are bounded, deterministic, filterable, and reject partial composite keys."
    requirement: FND-02
    verification:
      - kind: integration
        ref: "src/backend/server/findings_test.go#TestFindingsQueryOwnershipScopesRunAndStepAndReturnsSummary"
        status: pass
      - kind: unit
        ref: "src/backend/duckdb/findings_query_edge_test.go#TestFindingsQueryFilterDeterministicPage"
        status: pass
    human_judgment: false

# Phase 25 Plan 01: Durable raw-key findings and scoped backend queries

**Immutable compare snapshots now retain raw composite-key evidence and are retrievable through bounded run/step-scoped findings pages.**

## Performance

- **Duration:** approximately 20 min
- **Started:** 2026-12-17T20:45:00Z
- **Completed:** 2026-12-17T21:06:00Z
- **Tasks:** 2
- **Files modified:** 8 (including 5 created)

## Accomplishments

- Extended the authoritative DuckDB compare relation with deterministic JSON-array raw keys for both sides, including null-safe components, while preserving canonical ordering, typed decimal delta/tolerance, and source-row arrays.
- Added `GET /runs/{id}/compare/{stepId}/findings`, resolving the immutable artifact only through persisted run metadata and returning its complete summary plus bounded page.
- Added parameterized category, field, and complete normalized composite-key filtering with deterministic pagination, page-size enforcement, and response byte budgeting.
- Added non-vacuous persisted Parquet and HTTP fixtures covering raw-key retrieval, summary linkage, ownership scoping, empty pages, complete-key filtering, and page boundaries.

## Task Commits

1. **Task 1: Persist and query one authoritative compare finding end to end** - `ad6e62e` (feat)
2. **Task 2: Harden authoritative findings and query edge contracts** - `a331407` and `b1044df` (test)

## Verification Evidence

- `go test ./src/backend/duckdb ./src/backend/server -run 'Test(Compare|Findings)(RawKey|Persist|Query|Tracer|Summary)' -count=1` — PASS.
- `go test ./src/backend/duckdb ./src/backend/server -run 'Test(FindingsQuery|FindingsSummary|CompareSummary|Compare)(Empty|Duplicate|Null|Decimal|Deterministic|Page|Filter|Ownership|IncludeMatches)' -count=1` — PASS with matching tests in both packages.
- `go test ./src/backend/duckdb ./src/backend/server -run 'Test(Findings|Compare)' -count=1` — PASS.
- `go test ./src/backend/duckdb ./src/backend/server -count=1` — PASS.
- `gofmt` applied to all changed Go files; `git diff --check` passed.

## Deviations from Plan

### Auto-fixed Issues

**1. [Rule 1 - Bug] Updated the existing compare schema expectation for raw-key columns**
- **Found during:** Task 2 verification
- **Issue:** The existing composite-key test expected the pre-Phase-25 column order and failed after the required raw-key contract was added.
- **Fix:** Updated the expected schema fixture to include `expected_raw_key` and `actual_raw_key` in canonical order.
- **Files modified:** `src/backend/duckdb/compare_test.go`
- **Verification:** Full focused compare/findings suite passed.
- **Committed in:** `a331407`

**Total deviations:** 1 auto-fixed (Rule 1: 1)
**Impact on plan:** Required test maintenance only; no architectural scope change.

## Issues Encountered

- DuckDB `DESCRIBE` output includes nullable metadata fields; the query planner now scans those fields through `sql.NullString` for compatibility.
- Existing unrelated worktree changes were preserved and not staged: `src/backend/duckdb/sqlstep.go`, `.planning/STATE.md`, and untracked `.planning` artifacts.

## User Setup Required

None - no external service configuration required.

## Next Phase Readiness

The backend now provides the durable findings and summary contract needed by subsequent Phase 25 reporting/export and CI-gate plans, and by Phase 26's paged investigation UI. FND requirements remain pending until the full phase verifier confirms all reporting, gating, replay, and retention behavior.

---
*Phase: 25-findings-reports-ci-and-backend-contracts*
*Plan: 01*
*Completed: 2026-12-17*

## Self-Check: PASSED

- All created key files exist.
- Task commits `ad6e62e`, `a331407`, and `b1044df` are ancestors of HEAD.
- Unrelated unstaged and untracked files remain untouched.
