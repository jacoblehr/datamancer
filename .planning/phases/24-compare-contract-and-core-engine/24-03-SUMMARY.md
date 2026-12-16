---
phase: 24-compare-contract-and-core-engine
plan: 03
subsystem: compare-engine
tags: [go, duckdb, typed-comparison, provenance, preview]
requires:
  - phase: 24-compare-contract-and-core-engine
    provides: duplicate-safe compare compiler and locked findings contract
provides:
  - stable source ordinals and temporal provenance through imported and bound snapshots
  - typed CompareSummary metadata keyed by compare step
  - post-binding type and naive-timestamp policy enforcement
  - preview and execution parity for compare findings and summary metadata
affects: [phase-24-04, phase-25, compare, preview]
actuals:
  tokens: 10830
  tasks: 3
  commits: 3
commits: 3
plan_head_before: c3c42d9
plan_head_after: d4e8d0e
tech-stack:
  added: []
  patterns:
    - hidden persisted source ordinal with public-schema filtering
    - compare summaries carried as bounded dataset metadata and attached by outer step ID
    - conservative post-binding temporal validation
key-files:
  created: []
  modified:
    - src/backend/domain/run.go
    - src/backend/domain/dataset.go
    - src/backend/duckdb/stage.go
    - src/backend/duckdb/compare.go
    - src/backend/duckdb/transform.go
    - src/backend/duckdb/snapshot.go
    - src/backend/duckdb/snapshot_export.go
    - src/backend/server/datasets.go
    - src/backend/server/run_binding.go
    - src/backend/server/bounded_execution.go
    - src/backend/server/handlers_runs.go
    - src/backend/server/handlers_materialize.go
    - src/backend/duckdb/compare_test.go
    - src/backend/catalog/compare_validate_test.go
    - src/backend/server/compare_test.go
key-decisions:
  - "Persist source ordinals in immutable snapshots while filtering the reserved lineage column from public datasets, previews, and exports."
  - "Attach CompareSummary to Run.CompareSummaries and MaterializeResult without changing findings composability or generic row metrics."
  - "Reject naive timestamp comparisons unless a field declares a timezone policy; allow numeric integer-to-decimal widening only."
requirements-completed: [CMP-08]
coverage:
  - id: D1
    description: "Compare output and preview expose stable source-row IDs and typed summary metadata."
    requirement: CMP-08
    verification:
      - kind: integration
        ref: "src/backend/duckdb/compare_test.go#TestCompareSourceRowIDUsesImmutableOrdinal"
        status: pass
      - kind: integration
        ref: "src/backend/duckdb/compare_test.go#TestCompareSummaryIsIndependentOfMatchRows"
        status: pass
    human_judgment: false
  - id: D2
    description: "Post-binding compare validation preserves exact typed semantics and rejects incompatible or ambiguous temporal fields."
    requirement: CMP-08
    verification:
      - kind: integration
        ref: "src/backend/duckdb/compare_test.go#TestCompareRejectsIncompatibleAndNaiveTemporalTypes"
        status: pass
      - kind: unit
        ref: "src/backend/catalog/compare_validate_test.go#TestCompareTypeValidationStructural"
        status: pass
    human_judgment: false
  - id: D3
    description: "Reference provenance remains scoped and compare summaries stay attached to compare while later pipeline steps consume findings."
    verification:
      - kind: unit
        ref: "src/backend/server/compare_test.go#TestCompareReferenceProvenanceUsesDeclaredInput"
        status: pass
      - kind: unit
        ref: "src/backend/server/compare_test.go#TestCompareFollowingStepsRetainSummaryStepID"
        status: pass
    human_judgment: false
metrics:
  duration: 10h 13m
  completed: 2026-12-16
  status: complete
---

# Phase 24 Plan 03: Typed Compare Provenance and Summary Metadata Summary

**Typed compare validation with stable source lineage, independent summary counts, and shared preview/execution metadata**

## Performance

- **Duration:** 10h 13m
- **Started:** 2026-12-16T09:04:48Z
- **Completed:** 2026-12-16T19:17:00Z
- **Tasks:** 3
- **Files modified:** 15

## Accomplishments

- Added immutable source ordinals to imported snapshots and preserved them through binding/reference preparation while keeping the reserved physical column out of public previews and exports.
- Added typed `CompareSummary` metadata for rows, key quality, match/discrepancy categories, tolerated fields, compared fields, and one-sided columns; summaries are invariant under `include_matches`.
- Added temporal provenance from staged inputs and post-binding validation for incompatible types and undeclared naive timestamps, with integer-to-decimal widening retained.
- Routed preview and execution through the same compare compiler and kept summaries keyed to the original compare step after following transforms.

## Task Commits

Each task was committed atomically:

1. **Task 1: End-to-end typed compare with summary metadata** - `c79f9b3` (feat)
2. **Task 2: Enforce typed and temporal policies after binding** - `0e60cde` (feat)
3. **Task 3: Verify reference provenance and preview composability** - `d4e8d0e` (fix)

## Files Created/Modified

- `src/backend/domain/run.go` - typed compare summary collection on runs.
- `src/backend/domain/dataset.go` - documented provenance metadata contract.
- `src/backend/duckdb/stage.go` - source ordinal staging and temporal provenance inference.
- `src/backend/duckdb/compare.go` - type/temporal validation and independent summary computation.
- `src/backend/duckdb/transform.go`, `snapshot.go`, `snapshot_export.go` - lineage-preserving binding and public snapshot reads.
- `src/backend/server/datasets.go`, `run_binding.go` - provenance creation and binding preservation.
- `src/backend/server/bounded_execution.go` - shared compare preparation and summary metadata.
- `src/backend/server/handlers_runs.go`, `handlers_materialize.go` - run/preview summary attachment.
- `src/backend/duckdb/compare_test.go`, `src/backend/catalog/compare_validate_test.go`, `src/backend/server/compare_test.go` - typed, summary, provenance, and composability coverage.

## Decisions Made

- Persist source ordinals physically for replay stability, but reserve and filter the lineage column from public schemas and exports.
- Keep findings as the normal composable step dataset; summary metadata is bounded and keyed separately by compare step.
- Treat timestamp-like fields conservatively: explicit timezone policy is required whenever naive temporal provenance is present.

## Deviations from Plan

### Auto-fixed Issues

**1. [Rule 1 - Bug] Prevented hidden lineage columns from leaking into user exports**
- **Found during:** Task 3 (Verify reference provenance and preview composability)
- **Issue:** Persisting source ordinals in snapshots initially caused ordinary CSV/Parquet exports and command output to include the reserved lineage column.
- **Fix:** Added public snapshot projections for previews/loads/exports and synchronized metadata detection with physical snapshot columns.
- **Files modified:** `src/backend/duckdb/snapshot.go`, `src/backend/duckdb/snapshot_export.go`, `src/backend/server/datasets.go`
- **Verification:** `go test ./src/backend`, `go test ./...`, and export regression tests pass.
- **Committed in:** `d4e8d0e`

**Total deviations:** 1 auto-fixed (Rule 1: 1).
**Impact on plan:** Required for the hidden source identity contract and does not alter public finding columns.

## Issues Encountered

- Existing stage tests expected the public inferred schema without the new physical ordinal; the ordinal was moved to the post-inference snapshot view so staged type inference remains unchanged.
- The repository already contains baseline untracked `.planning` runtime files; they were left untouched as required.

## User Setup Required

None - no external service configuration required.

## Next Phase Readiness

The compare engine now has stable source identity, independent summary metadata, post-binding typed/temporal validation, and shared preview/reference preparation. Phase 24-04 can focus on desktop/headless parity and repeated-output fixtures without reintroducing raw-key columns deferred to Phase 25.

## Verification

- `go build ./...` — PASS
- `go vet ./...` — PASS
- `go test ./...` — PASS
- `npm run lint` — PASS
- `npm test` — PASS (188 tests)
- `go test ./src/backend/server ./src/backend/duckdb -run 'TestCompare' -count=1` — PASS

## Self-Check: PASSED

- Summary file exists.
- Task commits `c79f9b3`, `0e60cde`, and `d4e8d0e` are ancestors of `HEAD`.
- Targeted, repository-wide Go, vet, build, UI lint, and UI test verification passed.

---
*Phase: 24-compare-contract-and-core-engine*
*Completed: 2026-12-16*
