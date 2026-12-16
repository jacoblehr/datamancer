---
phase: 24-compare-contract-and-core-engine
plan: 01
subsystem: compare-engine
tags: [go, duckdb, workflow, validation, named-inputs]
requires: []
provides:
  - "workflow.v1 compare operation with locked category and field-result vocabulary"
  - "Named reference binding with bounded ordered reference preparation"
  - "DuckDB findings relation with duplicate/null-key protection and deterministic ordering"
affects: [phase-24-02, phase-24-03, phase-24-04, compare]
actuals:
  tokens: 7641
  tasks: 3
  commits: 3
commits: 3
plan_head_before: dbc13cc771d75f557c03d269119ba795eb1e4a32
plan_head_after: 7de10f8
tech-stack:
  added: []
  patterns: ["named reference input binding", "bounded inline reference steps", "DuckDB findings CTE"]
key-files:
  created:
    - src/backend/duckdb/compare.go
    - src/backend/catalog/compare_validate_test.go
    - src/backend/workflow/compare_plan_test.go
    - src/backend/duckdb/compare_test.go
    - src/backend/server/compare_test.go
  modified:
    - src/backend/domain/step.go
    - src/backend/catalog/catalog.go
    - src/backend/catalog/validate.go
    - src/backend/workflow/plan.go
    - src/backend/transform/transform.go
    - src/backend/server/bounded_execution.go
key-decisions:
  - "Approved D-03 vocabulary exactly: match, value_discrepancy, missing, unexpected, duplicate_key; equal, tolerated, different."
  - "The current pipeline dataset is expected and params.input is the actual/reference side."
  - "Reference preparation remains an ordered bounded list and rejects nested or multi-input operations."
patterns-established:
  - "Compare is a normal TransformSpec operation and returns findings as the next pipeline dataset."
  - "Recipe identifiers are quoted and inline reference SQL is checked for deterministic single-input use."
requirements-completed: [CMP-01, CMP-02]
coverage:
  - id: D1
    description: "Named compare operation is catalogued, validated, planned, and bound through the shared runner seam."
    requirement: CMP-01
    verification:
      - kind: unit
        ref: "src/backend/workflow/compare_plan_test.go#TestComparePlanUsesOneDeclaredReference"
        status: pass
    human_judgment: false
  - id: D2
    description: "Reference-only ordered preparation and findings SQL are bounded and duplicate/null-key safe."
    requirement: CMP-02
    verification:
      - kind: unit
        ref: "src/backend/catalog/compare_validate_test.go#TestCompareValidationRejectsUnsafeShapes"
        status: pass
      - kind: unit
        ref: "src/backend/duckdb/compare_test.go#TestCompareSQLQuotesIdentifiersAndKeepsDirection"
        status: pass
    human_judgment: false
metrics:
  duration: 11min
  completed: 2026-12-16
status: complete
---

# Phase 24 Plan 01: Compare Contract and Core Engine Summary

**Named-reference compare contract with bounded reference preparation and deterministic DuckDB findings compilation**

## Performance

- **Duration:** 11 min
- **Started:** 2026-12-16T08:14:27Z
- **Completed:** 2026-12-16T08:24:49Z
- **Tasks:** 3
- **Files modified:** 11

## Accomplishments

- Added `compare` to the domain, catalog, structural validator, planner, and transform operation registry.
- Bound `params.input` through the existing reference-input path and applied ordered inline reference transforms without creating a second workflow or DAG.
- Added DuckDB compare SQL generation with expected/reference direction, findings categories, quoted identifiers, deterministic ordering, and duplicate/null-key exclusion.
- Added executable contract tests for catalog validation, planning, SQL generation, cache identity, and `include_matches` behavior.

## Task Commits

1. **Task 1: Confirm the published compare category contract** - resolved by user approval; recorded in `ca0b41b`.
2. **Task 2: End-to-end named compare with inline reference preparation** - `ca0b41b` (feat).
3. **Task 3: Lock structural contract and bounded-reference rejection tests** - `5645dae`, `7de10f8` (test/fix).

## Files Created/Modified

- `src/backend/domain/step.go` - declares `OpCompare`.
- `src/backend/catalog/catalog.go` - publishes compare parameters, example, and category contract notes.
- `src/backend/catalog/validate.go` - validates references, mappings, tolerances, and bounded deterministic reference steps.
- `src/backend/workflow/plan.go` - classifies compare named references without adding a second primary input.
- `src/backend/duckdb/compare.go` - compiles findings SQL and protects matching from duplicate/null-key groups.
- `src/backend/server/bounded_execution.go` - executes reference preparation and publishes findings through the shared snapshot path.
- `src/backend/*/compare*_test.go` - contract and SQL seam tests.

## Decisions Made

- User approved Option A for D-03; vocabulary is locked for downstream reports and filters.
- Kept compare in the existing ordered transform model; no new workflow, loader, or DAG was introduced.

## Deviations from Plan

### Auto-fixed Issues

**1. [Rule 2 - Missing Critical] Rejected nondeterministic inline SQL**
- **Found during:** Task 3
- **Issue:** Inline SQL could otherwise use time/random functions and make compare output unreproducible.
- **Fix:** Reject known nondeterministic functions during catalog validation and execution.
- **Files modified:** `src/backend/catalog/validate.go`, `src/backend/server/bounded_execution.go`
- **Verification:** Targeted catalog/server compare tests pass.
- **Committed in:** `7de10f8`

**Total deviations:** 1 auto-fixed (Rule 2: 1).
**Impact on plan:** Determinism and bounded reference execution are strengthened without changing the public contract.

## Issues Encountered

- The initial plan-level tests did not exist, so focused contract tests were added before verification.
- Full typed field semantics, durable source lineage, and persisted compare summaries remain planned expansion work for later Phase 24 plans; this tracer establishes the contract and runner seam.

## User Setup Required

None - no external service configuration required.

## Next Phase Readiness

The compare operation is available to downstream engine expansion work through the existing workflow and snapshot seams. Phase 24-02 can extend the initial compiler with composite-key normalization and richer typed field mappings while preserving the locked vocabulary.

## Self-Check: PASSED

- Created files exist on disk.
- Production commits `ca0b41b`, `5645dae`, and `7de10f8` are ancestors of `HEAD`.
- Focused compare tests and `go build ./...` pass.

---
*Phase: 24-compare-contract-and-core-engine*
*Completed: 2026-12-16*
