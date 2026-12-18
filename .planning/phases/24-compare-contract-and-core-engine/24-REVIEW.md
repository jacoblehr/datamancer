---
phase: 24-compare-contract-and-core-engine
reviewed: 2026-12-18T12:00:00Z
depth: standard
files_reviewed: 8
files_reviewed_list:
  - src/backend/domain/run.go
  - src/backend/duckdb/compare.go
  - src/backend/duckdb/compare_test.go
  - src/backend/duckdb/snapshot.go
  - src/backend/server/compare_parity_test.go
  - src/backend/server/handlers_runs.go
  - src/ui/src/types/index.ts
  - src/ui/src/views/TransformView.tsx
findings:
  critical: 1
  warning: 0
  info: 0
  total: 1
  necessity: 0
status: issues_found
---

# Phase 24: Code Review Report

**Reviewed:** 2026-12-18T12:00:00Z  
**Depth:** standard  
**Files Reviewed:** 8  
**Status:** issues_found

## Summary

Incremental review of `acfc0f8..HEAD` checked compare direction, finding shape/order, duplicate/null-key handling, typed semantics, and source-row identity after Phases 25–26 changes and the CMP-08 tests. The prior review's lineage finding is resolved: `sourceRowID` now rejects lineage-break metadata first, and the transform path clears stale `sourceOrdinal`. The prior SQL-literal validator warning is outside this file scope and remains in `src/backend/duckdb/sqlstep.go`.

One current contract defect remains: the UI finding types and consumers use camelCase names while the backend returns raw DuckDB column names in snake_case, so source-row investigation and field rendering fail for real API responses.

## Critical Issues

### CR-01: UI finding model does not match the backend finding row contract

**File:** `src/ui/src/types/index.ts:94-105`

**Issue:** `FindingRow` declares `fieldResult`, `rowCount`, `expectedRowIds`, and `actualRowIds`, but the findings endpoint serializes `domain.Row` with the database column names (`field_result`, `row_count`, `expected_row_ids`, and `actual_row_ids`). `scanRows` preserves `rows.Columns()` verbatim, and `QueryFindingsPage` returns those rows without a key conversion. Therefore a real response such as `{ "field_result": "different", "expected_row_ids": ["expected:1"] }` is typed and consumed as though those properties existed in camelCase. `CompareView` then passes an empty ID list to `sourceRows` and displays blank field/status values instead of opening the source rows.

**Fix:** Either make `FindingRow` and all consumers use the wire-format snake_case names, or normalize finding rows at the API boundary before returning them. Add an API/component test using the actual snake_case response shape and assert that field result and source-row IDs are rendered and requested.

## Warnings

_No warnings._

## Info

_No info items._

---

_Reviewed: 2026-12-18T12:00:00Z_  
_Reviewer: Claude (gsd-code-reviewer)  
_Depth: standard_
