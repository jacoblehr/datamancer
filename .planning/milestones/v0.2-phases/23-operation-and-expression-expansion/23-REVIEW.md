---
phase: 23-operation-and-expression-expansion
reviewed: 2026-12-13T21:04:42Z
depth: standard
files_reviewed: 49
files_reviewed_list:
  - .github/workflows/test-discovery.yml
  - Makefile
  - README.md
  - docs/GENERATIVE-TESTING-PLAN.md
  - docs/ROADMAP.md
  - examples/line-totals.csv
  - examples/line-totals.recipe.yaml
  - examples/sample-inventory/reorder.recipe.yaml
  - examples/sample-orders/monthly-orders.recipe.yaml
  - examples/sample-orders/regional-summary.recipe.yaml
  - examples/sample-reconciliation/reconciliation.recipe.yaml
  - scripts/step0-generate-eval.py
  - scripts/test-discovery.sh
  - src/backend/assist/assist_test.go
  - src/backend/assist/refine.go
  - src/backend/catalog/catalog.go
  - src/backend/catalog/catalog_test.go
  - src/backend/catalog/validate.go
  - src/backend/duckdb/expression_parse_test.go
  - src/backend/duckdb/expression_steps.go
  - src/backend/duckdb/parity_properties_test.go
  - src/backend/duckdb/preview_test.go
  - src/backend/duckdb/sqlexpr.go
  - src/backend/duckdb/sqlexpr_cookbook.go
  - src/backend/duckdb/sqlexpr_cookbook_test.go
  - src/backend/duckdb/sqlexpr_internal_test.go
  - src/backend/duckdb/sqlexpr_run_test.go
  - src/backend/duckdb/sqlexpr_test.go
  - src/backend/duckdb/transform.go
  - src/backend/duckdb/udf.go
  - src/backend/reconciliation_sample_test.go
  - src/backend/samples/inventory/reorder.recipe.yaml
  - src/backend/samples/orders/monthly-orders.recipe.yaml
  - src/backend/samples/reconciliation/reconciliation.recipe.yaml
  - src/backend/server/bounded_execution_test.go
  - src/backend/server/expression_cost_test.go
  - src/backend/server/handlers.go
  - src/backend/server/handlers_assist_test.go
  - src/backend/transform/transform.go
  - src/backend/transform/transform_test.go
  - src/ui/e2e/audit.spec.ts
  - src/ui/e2e/sql-expression.spec.ts
  - src/ui/src/api/catalog.ts
  - src/ui/src/views/TransformView.tsx
  - src/ui/src/views/transform/ExpressionNotes.test.tsx
  - src/ui/src/views/transform/ExpressionNotes.tsx
  - src/ui/src/views/transform/ExpressionOptions.tsx
  - src/ui/src/views/transform/RowOptions.tsx
  - src/ui/src/views/transform/spec.ts
findings:
  critical: 0
  warning: 2
  info: 0
  total: 2
status: issues_found
---

# Phase 23: Code Review Report

**Reviewed:** 2026-12-13T21:04:42Z  
**Depth:** standard  
**Files Reviewed:** 49  
**Status:** issues_found

## Summary

Reviewed the Phase 23 diff, including the SQL expression allow-list, catalog/validation paths, DuckDB execution paths, UI editor, examples, CI scripts, and deletion impact from the removed classic DSL. `go test ./...` and the focused UI test pass, but the opt-in expression-cost test is stale and fails as soon as enabled because every expression recipe omits the now-required `lang: sql`.

## Warnings

### WR-01: Enabled expression-cost benchmark still uses removed expression syntax

**File:** `src/backend/server/expression_cost_test.go:41-45`

**Issue:** The benchmark is explicitly enabled with `DATAMANCER_BENCH_ROWS`, but all derived/filter recipes in its cases omit `lang: sql` and several still use removed classic syntax (`if`, `split`, `parse_number`, `==`). The new runtime rejects the first such step with `this step has no lang: sql`, so the benchmark cannot measure any of its advertised cases. Verified with `DATAMANCER_BENCH_ROWS=1 go test ./src/backend/server -run '^TestExpressionFallbackCost$' -count=1`, which fails at the second case.

**Fix:** Update the benchmark recipes to valid Phase 23 SQL and include `lang: sql` in every expression step; replace removed fallback cases with supported SQL/UDF operations, or remove/rename the benchmark if fallback measurement is no longer applicable. Add a small enabled smoke test so this opt-in path cannot drift again.

### WR-02: Public example documents a behavior that no longer exists

**File:** `examples/line-totals.recipe.yaml:4`

**Issue:** The example says “Steps without `lang: sql` use the classic expression language, unchanged,” but Phase 23 removes that language and the execution/validation code rejects expression steps without `lang: sql` with a migration error. This instruction can lead authors to omit `lang` and produce recipes that fail validation, contradicting the otherwise correct SQL example and the catalog documentation.

**Fix:** Replace the comment with the actual rule, e.g. “Every `derived` and `filter_rows` step must set `lang: sql`; steps without it are rejected,” and point to the SQL expression catalog/migration guidance.

---

_Reviewed: 2026-12-13T21:04:42Z_  
_Reviewer: Claude (gsd-code-reviewer)  
_Depth: standard_
