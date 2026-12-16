---
phase: 24-compare-contract-and-core-engine
reviewed: 2026-12-16T10:18:54Z
depth: standard
files_reviewed: 12
files_reviewed_list:
  - src/backend/duckdb/combine.go
  - src/backend/duckdb/combine_test.go
  - src/backend/duckdb/compare.go
  - src/backend/duckdb/compare_test.go
  - src/backend/duckdb/preview.go
  - src/backend/duckdb/preview_test.go
  - src/backend/duckdb/snapshot.go
  - src/backend/duckdb/sqlstep.go
  - src/backend/duckdb/sqlstep_test.go
  - src/backend/server/bounded_execution.go
  - src/backend/server/run_binding.go
  - src/backend/server/run_binding_test.go
findings:
  critical: 1
  warning: 1
  info: 0
  total: 2
  necessity: 0
status: issues_found
---

# Phase 24: Code Review Report

**Reviewed:** 2026-12-16T10:18:54Z  
**Depth:** standard  
**Files Reviewed:** 12  
**Status:** issues_found

## Summary

Final re-review of `git diff d4fb484..HEAD`, focused on CR-03, CR-04, CR-05, WR-04, and WR-05 plus regressions introduced by their fixes. CR-03, CR-05, WR-04, and WR-05 are resolved. CR-04 remains open: lineage-breaking results retain the inherited `sourceOrdinal=true` metadata, so compare proceeds with a physical ordinal that is not present and fails at query execution. A new warning covers the SQL validator rejecting harmless string literals containing the reserved name.

## Critical Issues

### CR-04: Lineage-breaking results still retain the trusted ordinal marker — OPEN

**File:** `src/backend/server/bounded_execution.go:117-121`; `src/backend/duckdb/compare.go:443-447`

**Issue:** `applyDatasetTransform` adds `lineageBrokenBy` for SQL, join, union, and aggregate operations, but `sqlDataset` merges that metadata with the input metadata and leaves `sourceOrdinal: "true"` intact. `sourceRowID` checks `sourceOrdinal` first, so it accepts the result instead of returning the explicit lineage error. For example, an imported dataset passed through a SQL reference step produces a snapshot without `__datamancer_source_ordinal`, yet `CompareRelation` generates `CAST("__datamancer_source_ordinal" AS VARCHAR)` and DuckDB fails when the compare query is created.

**Fix:** Clear `sourceOrdinal` when setting `lineageBrokenBy`, or make `sourceRowID` reject `lineageBrokenBy` before accepting `sourceOrdinal`. Add an integration test covering compare with a SQL/join/union reference step and assert the intended lineage error.

## Warnings

### WR-06: Reserved-name check rejects harmless SQL literals — OPEN (new)

**File:** `src/backend/duckdb/sqlstep.go:90-91`

**Issue:** The regex scans raw SQL text rather than SQL identifiers, so valid queries such as `SELECT '__datamancer_source_ordinal' AS label FROM input` are rejected even though they neither read nor create the reserved column. The same false positive applies to comments and other string content.

**Fix:** Tokenize/parse the SQL and reject only identifier references or aliases using the reserved name; at minimum, avoid matching quoted literals and comments. Keep explicit rejection for `SELECT * REPLACE (... AS "__datamancer_source_ordinal")` and equivalent identifier uses.

## Info

_No info findings._

## Resolution Status

- **CR-03 — RESOLVED:** Preview input and output use explicit public projections and filter the hidden ordinal.
- **CR-04 — OPEN:** Metadata precedence still allows compare to trust lineage after SQL/join/union/aggregate steps; detailed above.
- **CR-05 — RESOLVED:** The unordered `row_number()` compare identity fallback was removed; verified lineage is required.
- **WR-04 — RESOLVED:** Binding selects the ordinal-preserving helper only for verified imported snapshots.
- **WR-05 — RESOLVED:** Union always projects declared public columns, independent of stale metadata.

---

_Reviewed: 2026-12-16T10:18:54Z_  
_Reviewer: Claude (gsd-code-reviewer)  
_Depth: standard_
