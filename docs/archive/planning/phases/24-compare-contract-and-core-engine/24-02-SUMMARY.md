---
phase: 24-compare-contract-and-core-engine
plan: 02
subsystem: compare-engine
tags: [go, duckdb, typed-comparison, composite-keys, findings]
requires:
  - phase: 24-compare-contract-and-core-engine
    provides: compare operation contract and runner seam from plan 01
provides:
  - duplicate-safe typed comparison findings with stable source IDs
  - raw and normalized composite-key evidence columns
  - deterministic field, missing, unexpected, and duplicate findings
affects: [phase-24-03, phase-24-04, phase-25, compare]
actuals:
  tokens: 11025
  tasks: 3
  commits: 3
commits: 3
plan_head_before: d0b607ac55aa1d2eb18c193832033699c314de70
plan_head_after: af0aef4
tech-stack:
  added: []
  patterns:
    - duplicate/null profiles precede valid-key FULL OUTER JOIN
    - tagged display values retain type metadata while numeric metadata remains DECIMAL
    - source IDs combine immutable dataset identity with source ordinal
key-files:
  created: []
  modified:
    - src/backend/duckdb/compare.go
    - src/backend/duckdb/compare_test.go
key-decisions:
  - "Approved D-12/D-13 with amendment: retain expected_raw_key and actual_raw_key as stable display text, including deterministic composite-key JSON-array encoding; CSV list flattening remains deferred to Phase 25."
  - "Findings use one row per tolerated/different field and one row per missing, unexpected, or duplicate/null-key group, with LIST source-ID evidence."
requirements-completed: [CMP-03, CMP-04, CMP-05, CMP-06, CMP-07]
coverage:
  - id: D1
    description: "Positional composite keys support declared trim/lowercase normalization and preserve raw pre-normalization key encodings."
    requirement: CMP-03
    verification:
      - kind: integration
        ref: "src/backend/duckdb/compare_test.go#TestCompareRawKeysAndCompositeNormalization"
        status: pass
    human_judgment: false
  - id: D2
    description: "Duplicate key groups produce one finding per side with complete row-count and source-ID evidence."
    requirement: CMP-07
    verification:
      - kind: integration
        ref: "src/backend/duckdb/compare_test.go#TestCompareDuplicateGroupsAreSingleFindings"
        status: pass
    human_judgment: false
  - id: D3
    description: "Absolute and relative tolerance boundaries classify values as tolerated or different without lossy field comparison."
    requirement: CMP-06
    verification:
      - kind: integration
        ref: "src/backend/duckdb/compare_test.go#TestCompareRelativeToleranceBoundary"
        status: pass
    human_judgment: false
  - id: D4
    description: "Repository-wide backend and UI lint/test verification remains green after the compare engine changes."
    verification:
      - kind: other
        ref: "go test ./..."
        status: pass
      - kind: other
        ref: "go vet ./..."
        status: pass
      - kind: other
        ref: "npm run lint"
        status: pass
    human_judgment: false
duration: 50min
completed: 2026-12-16
status: complete
---

# Phase 24 Plan 02: Duplicate-Safe Typed Compare Engine Summary

**Duplicate-safe DuckDB comparison with normalized composite keys, typed field findings, raw-key evidence, and tolerance boundaries**

## Performance

- **Duration:** approximately 50 min
- **Started:** 2026-12-16T08:30:00Z
- **Completed:** 2026-12-16T09:20:00Z
- **Tasks:** 3
- **Files modified:** 2

## Accomplishments

- Replaced the initial compare tracer SQL with duplicate/null profiling, valid unique-key matching, FULL OUTER JOIN classification, field unpivoting, and deterministic output columns.
- Added `expected_raw_key` and `actual_raw_key` evidence, including deterministic composite-key JSON-array display values, alongside normalized expected-side key columns.
- Preserved typed comparison semantics through tagged display values, DECIMAL delta/tolerance metadata, allow-listed field expressions, and exact absolute/relative tolerance predicates.
- Added executable coverage for composite normalization/raw keys, duplicate group cardinality and LIST source IDs, and relative tolerance boundary behavior.

## Task Commits

1. **Task 1: Confirm the public one-finding-per-field shape** - approved continuation decision; recorded in this summary and STATE.md.
2. **Task 2: End-to-end duplicate-safe composite-key comparison** - `96d65a7` (feat).
3. **Task 3: Expand typed and property coverage for matching semantics** - `b0270bc` (test), `af0aef4` (fix).

**Plan metadata:** `f30e0fd` (docs).

## Files Created/Modified

- `src/backend/duckdb/compare.go` - compiles the duplicate-safe CTE pipeline, finding schema, normalization, typed display values, tolerance classification, and source-ID evidence.
- `src/backend/duckdb/compare_test.go` - covers raw-key normalization, duplicate groups, include-matches behavior, and tolerance boundaries.

## Decisions Made

- Approved the checkpoint contract with the amendment that both raw-key columns are public and composite raw keys use deterministic JSON-array display text.
- Kept CSV flattening of LIST source-ID columns deferred to Phase 25.
- Kept compare findings in the existing snapshot pipeline; no new export or API surface was introduced.

## Deviations from Plan

### Auto-fixed Issues

**1. [Rule 1 - Bug] Corrected heterogeneous finding relation construction**
- **Found during:** Task 2
- **Issue:** The tracer relation used scan-order row numbers, omitted the amended raw-key evidence columns, and could not represent LIST source-ID evidence or typed numeric metadata in the locked public shape.
- **Fix:** Rebuilt the SQL as duplicate/null profiles plus valid-key matching and aligned all UNION branches to the full finding contract.
- **Files modified:** `src/backend/duckdb/compare.go`
- **Verification:** Compare integration tests, full Go tests, and `go vet ./...` pass.
- **Committed in:** `96d65a7`

**Total deviations:** 1 auto-fixed (Rule 1: 1).
**Impact on plan:** The planned finding contract is implemented. Source IDs are deterministic dataset-identity plus source-ordinal values at comparison time; deeper persisted staging lineage remains a follow-up seam for the next engine plan if required by replay fixtures.

## Issues Encountered

- DuckDB UNION branches required explicit alignment of all 17 finding columns, including typed nulls and LIST source-ID columns; this was resolved in the compare compiler and regression-tested.
- No shipped example required column updates because the sample compare example does not materialize findings columns.

## User Setup Required

None - no external service configuration required.

## Next Phase Readiness

The compare relation now exposes the amended public finding shape for downstream summary persistence and export work. Phase 24-03 can extend durable staging lineage and broader parity/property fixtures without changing the locked finding columns.

## Post-completion amendment

The user reversed the D-12/D-13 raw-key amendment after completion. `expected_raw_key`/`actual_raw_key` were removed in refactor commit `6894eaa` and are deferred to Phase 25 (FND-01). The locked column list is now: category, field_result, <normalised key columns>, field, expected, actual, expected_type, actual_type, delta, tolerance, reason, row_count, expected_row_ids, actual_row_ids.

## Self-Check: PASSED

- `git rev-list --count d0b607a..HEAD` measured 3 production commits before final metadata.
- `go test ./...` passed.
- `go vet ./...` passed.
- `npm run lint` passed.
- `src/backend/duckdb/compare.go` and `src/backend/duckdb/compare_test.go` exist and their task commits are ancestors of HEAD.

---
*Phase: 24-compare-contract-and-core-engine*
*Completed: 2026-12-16*
