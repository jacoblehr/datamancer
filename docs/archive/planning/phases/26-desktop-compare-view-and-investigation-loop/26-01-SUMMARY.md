---
phase: 26-desktop-compare-view-and-investigation-loop
plan: 01
subsystem: backend-and-ui-contracts
tags: [go, duckdb, parquet, react, typescript, compare, source-rows]
requires:
  - phase: 25-findings-reports-ci-and-backend-contracts
    provides: persisted run compare summaries, findings snapshots, and side-qualified source ordinals
provides:
  - run-scoped bounded source-row endpoint backed by immutable provenance snapshots
  - DuckDB ordinal lookup that filters the reserved source ordinal from public rows
  - typed findings and source-row workflow API contracts with fixed page size 100
affects: [phase-26-02, desktop-compare-view, investigation-loop]
actuals:
  tokens: 12517
  tasks: 3
  commits: 5
tech-stack:
  added: []
  patterns:
    - run and compare-step scoped evidence resolution
    - bounded ordinal lookup with duplicate-group totals and omission metadata
    - thin typed workflow API wrappers using encoded query parameters
key-files:
  created:
    - src/backend/server/handlers_source_rows_test.go
    - src/backend/duckdb/snapshot_test.go
    - src/backend/duckdb/snapshot_bounds_test.go
    - src/ui/src/api/__tests__/compareFindings.test.ts
  modified:
    - src/backend/server/handlers_findings.go
    - src/backend/server/handlers.go
    - src/backend/duckdb/snapshot.go
    - src/ui/src/types/index.ts
    - src/ui/src/api/workflow.ts
key-decisions:
  - "Source rows resolve expected and actual snapshots only through persisted run provenance; browser requests contain side-qualified ordinals, never dataset IDs."
  - "Duplicate groups accept a larger bounded request but return at most 50 rows per side and report total matches plus omitted IDs."
requirements-completed: [VIEW-02, VIEW-03, VIEW-04]
coverage:
  - id: D1
    description: "Run-scoped source-row retrieval returns immutable expected and actual raw rows while hiding the reserved ordinal."
    requirement: VIEW-04
    verification:
      - kind: integration
        ref: "go test ./src/backend/server ./src/backend/duckdb -run 'Test.*SourceRows|Test.*Snapshot' -count=1"
        status: pass
    human_judgment: false
  - id: D2
    description: "Bounded duplicate-group source evidence reports total matches and omits rows beyond the per-side cap."
    requirement: VIEW-04
    verification:
      - kind: unit
        ref: "src/backend/duckdb/snapshot_bounds_test.go#TestQuerySnapshotOrdinalsCapsReturnedDuplicateGroupAndReportsTotal"
        status: pass
    human_judgment: false
  - id: D3
    description: "Typed findings and source-row API callers encode filters, complete keys, side-qualified IDs, and fixed page size 100."
    requirement: VIEW-02
    verification:
      - kind: unit
        ref: "src/ui/src/api/__tests__/compareFindings.test.ts"
        status: pass
    human_judgment: false

# Phase 26 Plan 01: Immutable bounded compare evidence contracts

**Run-scoped source-row retrieval and typed findings APIs now expose bounded immutable compare evidence without leaking internal dataset IDs or lineage columns.**

## Performance

- **Duration:** 8 min
- **Started:** 2026-12-18T07:33:00Z
- **Completed:** 2026-12-18T07:42:00Z
- **Tasks:** 3
- **Files modified:** 9

## Accomplishments

- Added `GET /runs/{id}/compare/{stepId}/source-rows`, resolving raw expected/reference snapshots from run provenance and returning side-qualified row mappings, absent IDs, totals, and omitted duplicate-group rows.
- Added parameterized DuckDB snapshot ordinal lookup with public-column projection, reserved ordinal filtering, value-byte bounds, and deterministic 50-row-per-side duplicate caps.
- Published `CompareSummary`, findings page/row, source-row, and response TypeScript contracts plus thin `workflowApi.findings` and `workflowApi.sourceRows` wrappers.

## Task Commits

Each task was committed atomically:

1. **Task 1: Trace one finding from a run to both raw source rows** - `e741ffb` (feat)
2. **Task 2 RED: Add duplicate source-row bound test** - `46dc13d` (test)
3. **Task 2 GREEN: Harden source-row duplicate evidence bounds** - `3386f4b` (feat)
4. **Task 3 RED: Add findings and source rows API contract tests** - `2b9da21` (test)
5. **Task 3 GREEN: Publish typed compare evidence APIs** - `0528f19` (feat)

## Verification

- `go test ./src/backend/server ./src/backend/duckdb -count=1` — passed.
- `npm run test --workspace=src/ui` — 42 files, 190 tests passed.
- `npm run build --workspace=src/ui` — passed.

## TDD Gate Compliance

- Task 2: RED test `46dc13d` failed on the intended duplicate-group bound assertion; GREEN implementation `3386f4b` passed the focused source-row and snapshot tests.
- Task 3: RED API contract test `2b9da21` failed because the methods were absent; GREEN implementation `0528f19` passed the focused test and UI build.
- No refactor commits were needed.

## Files Created/Modified

- `src/backend/server/handlers_findings.go` - source-row request validation, provenance resolution, and response shaping.
- `src/backend/server/handlers.go` - source-row route registration.
- `src/backend/duckdb/snapshot.go` - bounded parameterized ordinal lookup.
- `src/backend/server/handlers_source_rows_test.go` - endpoint round-trip, malformed ID, cap, and reserved-column tests.
- `src/backend/duckdb/snapshot_test.go` - ordinal lookup and public projection test.
- `src/backend/duckdb/snapshot_bounds_test.go` - duplicate total/cap test.
- `src/ui/src/types/index.ts` - compare findings and source-row contracts.
- `src/ui/src/api/workflow.ts` - typed findings/source-row request wrappers.
- `src/ui/src/api/__tests__/compareFindings.test.ts` - request serialization tests.

## Decisions Made

- Source evidence is resolved exclusively through immutable run provenance and side-qualified ordinals.
- Duplicate groups use a 50-row response cap while preserving total available count and omitted request context.

## Deviations from Plan

None - plan executed exactly as written.

## Issues Encountered

- Initial test fixture table names contained hyphens, which DuckDB parsed as invalid identifiers; the fixture IDs were changed to underscore names. This did not alter production behavior.

## User Setup Required

None - no external service configuration required.

## Next Phase Readiness

The backend and typed API contracts are ready for the Phase 26 compare editor and investigation workbench to consume. Existing run provenance and findings pagination remain authoritative.

## Self-Check: PASSED

- All created test files exist.
- All five task commits, the summary commit, and the state metadata commit are ancestors of the current HEAD.
- Focused and wave verification commands passed.

---
*Phase: 26-desktop-compare-view-and-investigation-loop*
*Completed: 2026-12-18*
