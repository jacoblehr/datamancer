---
phase: 24-compare-contract-and-core-engine
reviewed: 2026-12-16T00:00:00Z
depth: standard
files_reviewed: 27
files_reviewed_list:
  - src/backend/catalog/catalog.go
  - src/backend/catalog/validate.go
  - src/backend/catalog/compare_validate_test.go
  - src/backend/domain/dataset.go
  - src/backend/domain/run.go
  - src/backend/domain/step.go
  - src/backend/duckdb/compare.go
  - src/backend/duckdb/compare_test.go
  - src/backend/duckdb/snapshot.go
  - src/backend/duckdb/snapshot_export.go
  - src/backend/duckdb/stage.go
  - src/backend/duckdb/transform.go
  - src/backend/server/bounded_execution.go
  - src/backend/server/compare_parity_test.go
  - src/backend/server/compare_test.go
  - src/backend/server/datasets.go
  - src/backend/server/handlers_materialize.go
  - src/backend/server/handlers_runs.go
  - src/backend/server/run_binding.go
  - src/backend/transform/transform.go
  - src/backend/workflow/plan.go
  - src/backend/workflow/compare_plan_test.go
  - src/ui/src/types/index.ts
  - src/ui/src/views/transform/spec.ts
  - src/ui/src/views/TransformView.tsx
  - src/ui/src/views/workflow/stepText.ts
  - examples/sample-compare/customers.recipe.yaml
findings:
  critical: 2
  warning: 3
  info: 0
  total: 5
  necessity: 0
status: issues_found
---

# Phase 24: Code Review Report

**Reviewed:** 2026-12-16T00:00:00Z  
**Depth:** standard  
**Files Reviewed:** 27  
**Status:** issues_found

## Summary

The compare engine has good duplicate-safe relation construction and SQL literal quoting in most paths, but user-controlled key casts bypass quoting/validation, and source ordinals are discarded by intermediate transforms while metadata still claims lineage is available. These can cause SQL injection and unstable finding IDs. Validation also accepts malformed tolerance values and duplicate actual-side field mappings.

## Critical Issues

### CR-01: User-supplied key casts are interpolated as SQL type syntax

**File:** `src/backend/duckdb/compare.go:329-331, 400-406`

**Issue:** `params.keys[*].cast` is copied into `CAST(... AS ` + cast + `)` without an allowlist. A recipe crossing the YAML/JSON trust boundary can inject arbitrary DuckDB SQL into the generated compare query (for example, a cast value containing `) ...`). The catalog validator does not validate `cast`.

**Fix:** Remove arbitrary casts or validate against a closed set of supported type names (including any required parameterized forms) before compilation; never concatenate user text into type syntax.

### CR-02: Stable source ordinals are lost before compare while lineage metadata can survive

**File:** `src/backend/duckdb/compare.go:405-408`; `src/backend/duckdb/transform.go:185-229`; `src/backend/server/bounded_execution.go:80-91`; `src/backend/server/datasets.go:140-145`

**Issue:** Imported snapshots contain `__datamancer_source_ordinal`, but normal transform projections select only `Dataset.Columns`, so the hidden ordinal is dropped by preceding pipeline steps and by `reference_steps`. Compare then falls back to `row_number() OVER ()`, which is not stable under replay, filtering, sorting, or DuckDB scan-plan changes. This violates the requirement that every finding retain a stable source row ID; repeated comparisons can identify different source rows.

**Fix:** Carry the hidden ordinal through every single-input projection and preserve it through snapshot publication, or explicitly detect its absence and fail rather than silently using an unordered row number. Keep it excluded from public columns/exports.

## Warnings

### WR-01: Duplicate actual-side field mappings are accepted

**File:** `src/backend/catalog/validate.go:285-317`; `src/backend/duckdb/compare.go:335-367`

**Issue:** Validation tracks duplicate expected fields but not duplicate actual fields. Two mappings can compare different expected columns against the same actual column, producing duplicate/ambiguous findings and overstating `FieldsCompared`.

**Fix:** Maintain a second `seenActual` set and reject repeated actual names, unless one-to-many mappings are explicitly part of the contract.

### WR-02: Invalid tolerance types silently become zero

**File:** `src/backend/catalog/validate.go:312-315`; `src/backend/duckdb/compare.go:370-379`

**Issue:** `absolute` and `relative` are checked only when `isNumber` is true. A string, boolean, or unsupported numeric representation is accepted by validation, then `numberParam` returns `0`, silently disabling the requested tolerance.

**Fix:** If a tolerance key is present, require a finite numeric value, reject non-numbers, and reject NaN/Infinity; parse it consistently in validation and compilation.

### WR-03: Public snapshot fallback can expose the hidden ordinal for an empty public schema

**File:** `src/backend/duckdb/snapshot.go:17-30`

**Issue:** After removing `SourceOrdinalColumn`, the zero-column case returns `SELECT *`, reintroducing the reserved lineage column to previews/exports. This is an edge case, but it contradicts the explicit hidden-column invariant.

**Fix:** Return an explicit projection with no ordinal (or a safe empty-schema relation) instead of `SELECT *` after filtering reserved columns.

---

_Reviewed: 2026-12-16T00:00:00Z_  
_Reviewer: Claude (gsd-code-reviewer)  
_Depth: standard_
