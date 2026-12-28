---
phase: compare-contract-and-core-engine
fixed_at: 2026-12-16T19:55:00Z
review_path: .planning/phases/24-compare-contract-and-core-engine/24-REVIEW.md
iteration: 1
findings_in_scope: 5
fixed: 5
skipped: 0
status: all_fixed
---

# Phase 24: Code Review Fix Report

**Fixed at:** 2026-12-16T19:55:00Z  
**Source review:** `.planning/phases/24-compare-contract-and-core-engine/24-REVIEW.md`  
**Iteration:** 1

**Summary:**
- Findings in scope: 5
- Fixed: 5
- Skipped: 0

## Fixed Issues

### CR-01: User-supplied key casts are interpolated as SQL type syntax

**Files modified:** `src/backend/catalog/validate.go`, `src/backend/catalog/compare_validate_test.go`, `src/backend/duckdb/compare.go`, `src/backend/duckdb/compare_test.go`  
**Commit:** `ea63bdf`  
**Applied fix:** Added a closed cast-type allowlist shared by catalog validation and SQL compilation, with injection-shaped regression coverage.

### CR-02: Stable source ordinals are lost before compare while lineage metadata can survive

**Files modified:** `src/backend/duckdb/compare.go`, `src/backend/duckdb/transform.go`, `src/backend/duckdb/sqlstep.go`, `src/backend/duckdb/transform_test.go`, `src/backend/duckdb/compare_test.go`, `src/backend/server/run_binding.go`  
**Commit:** `01b378c`  
**Applied fix:** Preserved source ordinals through bound and single-input projections, rejected explicitly lineage-less datasets instead of using unordered row numbers, and added regression coverage.

### WR-01: Duplicate actual-side field mappings are accepted

**Files modified:** `src/backend/catalog/compare_validate_test.go`, `src/backend/duckdb/compare_test.go`  
**Commit:** `9bd641d`  
**Applied fix:** Added validation and compiler regression coverage for duplicate actual-side mappings; implementation rejects duplicates in both paths.

### WR-02: Invalid tolerance types silently become zero

**Files modified:** `src/backend/catalog/validate.go`, `src/backend/catalog/compare_validate_test.go`, `src/backend/duckdb/compare.go`, `src/backend/duckdb/compare_test.go`  
**Commit:** `9bd641d`  
**Applied fix:** Require finite numeric, non-negative tolerance values and parse them consistently in compilation, with invalid-string regression coverage.

### WR-03: Public snapshot fallback can expose the hidden ordinal for an empty public schema

**Files modified:** `src/backend/duckdb/snapshot.go`, `src/backend/duckdb/preview_test.go`  
**Commit:** `ebf1e34`  
**Applied fix:** Replaced the reserved-column `SELECT *` fallback with an explicit zero-column projection and added preview regression coverage.

## Verification

Verification ran in the isolated review-fix worktree, not the main checkout.

- `go build ./...`: passed
- `go vet ./...`: passed
- Targeted Go tests for catalog, duckdb, and server: passed
- `go test ./...`: failed in pre-existing unrelated backend tests (`TestGenerateDraftsRecipeFromIssueScan` and a reconciliation sample expectation)
- `npm run lint`: could not run because `tsc` is unavailable in the worktree environment
- `npm test`: passed (188 tests)
- `go run honnef.co/go/tools/cmd/staticcheck@v0.8.2 ./...`: passed

## Skipped Issues

None — all in-scope findings were fixed.

---

_Fixed: 2026-12-16T19:55:00Z_  
_Fixer: Claude (gsd-code-fixer)  
_Iteration: 1_

## Iteration 2: CR-02 Regression Fix

**Regression:** Commit `01b378c` allowed the reserved `__datamancer_source_ordinal` to survive single-input projections, so whole-row deduplication treated each row's unique ordinal as data and retained exact duplicates.

**Fix:** Whole-row operations now exclude the reserved ordinal from user-column semantics while preserving it through single-input projections. Deduplication selects survivors deterministically by the minimum import ordinal. Select/rename/sort/shape paths retain the hidden column without exposing it as a user column; union and empty-schema projections exclude it from whole-row behavior. Added regression coverage proving exact duplicates are removed and a subsequent compare reports `expected:0` and `expected:2` for the surviving imported rows.

**Commit:** `68bf207` — `fix(24): CR-02 keep reserved ordinal out of whole-row semantics`

**Verification:** Ran in the main checkout (`/home/jake/workspace/refinery`) after fast-forwarding the isolated fix branch. All passed:

- `go build ./... && go vet ./...`
- `go test ./...`
- `npm run lint`
- `npm test` — 41 files, 188 tests
- `go run honnef.co/go/tools/cmd/staticcheck@v0.8.2 ./...`

_Fixed: 2026-12-16T10:02:33Z_
_Fixer: Claude (gsd-code-fixer)_
_Iteration: 2_

## Iteration 3: Final Lineage Boundary Fixes

**Fixed at:** 2026-12-16T20:18:00Z  
**Findings in scope:** 5  
**Fixed:** 5  
**Skipped:** 0

### CR-03: Hide reserved ordinal from previews

**Commit:** `b6579d4`  
**Files:** `src/backend/duckdb/preview.go`, `src/backend/duckdb/snapshot.go`, `src/backend/duckdb/preview_test.go`  
**Fix:** Added a shared explicit public projection and regression coverage proving single-input previews omit the reserved column.

### CR-04: Isolate SQL steps from lineage ordinals

**Commit:** `1b3599b`  
**Files:** `src/backend/duckdb/sqlstep.go`, `src/backend/duckdb/sqlstep_test.go`, `src/backend/server/bounded_execution.go`  
**Fix:** SQL receives only public input columns, reserved-identifier references are rejected, SQL outputs are lineage-breaking, and compare errors identify the breaking SQL step.

### CR-05: Require verified compare lineage

**Commit:** `30919ee`  
**Files:** `src/backend/duckdb/compare.go`, `src/backend/duckdb/compare_test.go`  
**Fix:** Removed the `row_number()` identity fallback; compare now requires `sourceOrdinal=true` on both datasets and reports missing/broken lineage explicitly.

### WR-04: Select binding projection from verified lineage

**Commit:** `93c502d`  
**Files:** `src/backend/server/run_binding.go`, `src/backend/server/run_binding_test.go`  
**Fix:** Legacy snapshots use `BindingSQL`, while verified imported snapshots use `BindingSQLWithOrdinal`; added a legacy binding regression test.

### WR-05: Enforce hidden ordinal exclusion in unions

**Commit:** `72bb6dc`  
**Files:** `src/backend/duckdb/combine.go`, `src/backend/duckdb/combine_test.go`  
**Fix:** Union source projections always use public columns regardless of metadata, clearing the reserved ordinal invariant with stale-metadata regression coverage.

**Verification:** Go gates ran in the isolated review-fix worktree; UI gates ran from the main checkout because the isolated worktree has no `node_modules`.

- `go build ./... && go vet ./...`: passed
- `go test ./...`: passed
- `npm run lint`: passed
- `npm test`: passed (41 files, 188 tests)
- `go run honnef.co/go/tools/cmd/staticcheck@v0.8.2 ./...`: passed

_Fixed: 2026-12-16T20:18:00Z_  
_Fixer: Claude (gsd-code-fixer)  
_Iteration: 3_

## Iteration 4 (user-approved targeted)

Exactly the two approved findings were fixed.

### CR-04: Clear trusted ordinal when lineage breaks

**Commit:** `485cc78`
**Files:** `src/backend/server/bounded_execution.go`, `src/backend/duckdb/compare.go`, `src/backend/server/compare_parity_test.go`
**Applied fix:** Lineage-breaking metadata now removes `sourceOrdinal`; compare checks `lineageBrokenBy` first and reports the breaking operation. Added server-level real-run coverage for SQL and aggregate reference steps, a primary union, and lineage-preserving filter/sort/derived steps.

### WR-06: Match reserved name only in SQL identifiers

**Commit:** `fe8dc1e`
**Files:** `src/backend/duckdb/sqlstep.go`, `src/backend/duckdb/sqlstep_test.go`
**Applied fix:** SQL string literals, dollar-quoted strings, line comments, and block comments are masked before case-insensitive matching of bare or double-quoted reserved identifiers. Added acceptance and rejection coverage.

**Verification:** Go gates ran in the isolated review-fix worktree; UI gates ran from the main checkout (`/home/jake/workspace/refinery`). All passed:

- `go build ./... && go vet ./...`
- `go test ./...`
- `npm run lint`
- `npm test`
- `go run honnef.co/go/tools/cmd/staticcheck@v0.8.2 ./...`

_Fixed: 2026-12-16T20:47:30Z_
_Fixer: Claude (gsd-code-fixer)
_Iteration: 4_
