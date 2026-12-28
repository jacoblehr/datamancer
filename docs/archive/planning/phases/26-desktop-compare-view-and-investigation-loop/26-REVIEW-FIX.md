---
phase: 26-desktop-compare-view-and-investigation-loop
fixed_at: 2026-12-18T13:34:00Z
review_path: /home/jake/workspace/refinery/.planning/phases/26-desktop-compare-view-and-investigation-loop/26-REVIEW.md
iteration: 1
findings_in_scope: 1
fixed: 1
skipped: 0
status: all_fixed
---

# Phase 26: Code Review Fix Report

**Fixed at:** 2026-12-18T13:34:00Z  
**Source review:** `/home/jake/workspace/refinery/.planning/phases/26-desktop-compare-view-and-investigation-loop/26-REVIEW.md`  
**Iteration:** 1

**Prior rounds:** Existing round-1 report overwritten with this report as requested.

**Summary:**
- Findings in scope: 1
- Fixed: 1
- Skipped: 0

## Fixed Issues

### CR-01: CamelCase key columns collide with normalized finding metadata

**Files modified:** `src/backend/catalog/compare_validate_test.go`, `src/backend/catalog/validate.go`  
**Commits:** `4112fde`, `2214259`  
**Applied fix:** Added failing-first coverage for reserved `fieldResult` and `rowCount` key/field names and a normal key. Compare validation now rejects all listed camelCase UI adapter names in explicit key and field mappings with an error naming the reserved column. Automatic same-name comparisons remain unaffected unless the column is explicitly mapped as a key or field.

## Verification

Verification ran in the isolated review-fix worktree, not the main checkout.

- `go test ./src/backend/... -count=1` — passed.
- `npm run test --workspace=src/ui` — passed (47 files, 229 tests).
- `npm run lint` — could not run to completion: `tsc: not found` in the isolated worktree (exit 127).
- `npm run e2e --workspace=src/ui -- compare` — passed (1 test).

---

_Fixed: 2026-12-18T13:34:00Z_  
_Fixer: Claude (gsd-code-fixer)  
_Iteration: 1_
