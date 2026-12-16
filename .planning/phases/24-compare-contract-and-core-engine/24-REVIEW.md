---
phase: 24-compare-contract-and-core-engine
reviewed: 2026-12-16T10:04:41Z
depth: standard
files_reviewed: 13
files_reviewed_list:
  - src/backend/catalog/validate.go
  - src/backend/catalog/compare_validate_test.go
  - src/backend/duckdb/combine.go
  - src/backend/duckdb/compare.go
  - src/backend/duckdb/compare_test.go
  - src/backend/duckdb/preview_test.go
  - src/backend/duckdb/shape.go
  - src/backend/duckdb/snapshot.go
  - src/backend/duckdb/sqlstep.go
  - src/backend/duckdb/stage.go
  - src/backend/duckdb/transform.go
  - src/backend/duckdb/transform_test.go
  - src/backend/server/run_binding.go
findings:
  critical: 3
  warning: 2
  info: 0
  total: 5
  necessity: 0
status: issues_found
---

# Phase 24: Code Review Report

**Reviewed:** 2026-12-16T10:04:41Z  
**Depth:** standard  
**Files Reviewed:** 13  
**Status:** issues_found

## Summary

Re-review of the five original findings and the ordinal regression fix. CR-01, CR-02, WR-01, WR-02, and WR-03 are resolved in their original scope. The remaining defects are in the boundaries around the hidden ordinal: previews expose it, SQL steps can forge or leak it, and one compare fallback still silently manufactures unstable IDs. There is also a binding path that unconditionally assumes every source snapshot contains the reserved column.

## Narrative Findings (AI reviewer)

### Resolved original findings

- **CR-01 — RESOLVED:** Compare key casts are constrained by the shared `castTypes` allowlist in catalog validation and compiler parsing; injection-shaped coverage is present.
- **CR-02 — RESOLVED in the fixed single-input/dedup paths:** Ordinary projections carry the ordinal, explicitly lineage-less datasets with non-nil metadata are rejected, and whole-row dedup excludes the ordinal from user semantics while retaining the survivor's ID.
- **WR-01 — RESOLVED:** Both catalog validation and `compareFields` reject duplicate actual-side mappings.
- **WR-02 — RESOLVED:** Validation and compiler parsing reject non-numeric, negative, NaN, and infinite tolerances.
- **WR-03 — RESOLVED:** Public and typed snapshot projections use an explicit zero-column projection instead of falling back to `SELECT *`.

## Critical Issues

### CR-03: Preview results expose the reserved source ordinal

**File:** `src/backend/duckdb/preview.go:48-65`

**Issue:** `Preview` describes the transform view and passes all described columns to `previewRows`. Single-input transforms intentionally carry `__datamancer_source_ordinal`, so `afterColumns` and `SELECT * FROM preview_view` include that physical implementation column in `PreviewResult.After.Rows` and `After.Columns`. This leaks an internal row locator to the UI/API and makes preview shape differ from the public snapshot shape.

**Fix:** Filter `SourceOrdinalColumn` from `afterColumns` and read an explicit projection of the remaining columns for preview rows (rather than `SELECT *`). Use the same reserved-column filtering invariant as `publicSnapshotQuery` and `typedProjection`.

### CR-04: SQL steps can forge or expose lineage IDs

**File:** `src/backend/duckdb/sqlstep.go:120, 130-143`

**Issue:** The SQL sandbox copies the complete physical snapshot into `input`, including `__datamancer_source_ordinal`, and returns `SELECT * FROM result`. User SQL can select, rewrite, duplicate, or synthesize a column with that reserved name. `publishDatasetSnapshot` then sees the name and marks the result `sourceOrdinal=true`, so compare trusts attacker-/recipe-controlled values as immutable source IDs. A plain `SELECT *` also leaks the reserved column into the intermediate result and preview path.

**Fix:** Do not expose the reserved column to recipe SQL, and reject references to the reserved identifier. Treat SQL output that cannot be proven to preserve the original ordinal as lineage-breaking so compare fails explicitly; never infer `sourceOrdinal=true` merely from a user-produced column with the reserved name.

### CR-05: Missing metadata still enables unordered compare row IDs

**File:** `src/backend/duckdb/compare.go:440-451`

**Issue:** `sourceRowID` rejects non-nil metadata that does not say `sourceOrdinal=true`, but when `Meta == nil` it falls back to `row_number() OVER () - 1`. That is exactly the unstable renumbering the fix was intended to eliminate: filtering, sorting, replay, or a changed DuckDB scan plan can assign different IDs. The comment limits this to synthetic tests, but the exported compiler accepts such datasets and the runtime does not enforce that distinction.

**Fix:** Require `sourceOrdinal=true` and use the persisted column in all production and compiler paths. Update unit tests that need synthetic SQL generation to provide a physical-lineage contract or test a separate query builder; do not emit `row_number()` as a compare identity fallback.

## Warnings

### WR-04: Binding always references an ordinal that may not exist

**File:** `src/backend/server/run_binding.go:196-199`

**Issue:** `boundSnapshot` calls `BindingSQLWithOrdinal` unconditionally; the following conditional calls the exact same function again. For a valid lineage-less/legacy snapshot, the generated projection references `__datamancer_source_ordinal` even though the physical file has no such column, causing binding to fail. The branch was presumably intended to select `BindingSQL` when `raw.Meta["sourceOrdinal"]` is not true.

**Fix:** Select the helper from the metadata/physical-lineage invariant: call `BindingSQLWithOrdinal` only when the source is verified to contain the ordinal, otherwise call `BindingSQL` (or reject legacy sources before binding if lineage is mandatory for all runs).

### WR-05: Union relies on metadata instead of enforcing the reserved-column invariant

**File:** `src/backend/duckdb/combine.go:26-42`

**Issue:** Union excludes the reserved column only when each dataset's metadata says `sourceOrdinal=true`. If a legacy or manually constructed dataset has the physical reserved column but stale/missing metadata, `UNION ALL BY NAME` includes it. The output can then become a user-visible column or make otherwise identical rows distinct, and publication may incorrectly reclassify the result as lineage-bearing even though union intentionally has no single source identity.

**Fix:** Make union's source projections explicitly exclude `SourceOrdinalColumn` whenever it is present, independently of metadata, or validate the metadata/physical schema pair before combining. The union result should always omit the reserved column and clear lineage.

---

_Reviewed: 2026-12-16T10:04:41Z_  
_Reviewer: Claude (gsd-code-reviewer)  
_Depth: standard_
