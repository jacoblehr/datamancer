---
phase: 26-desktop-compare-view-and-investigation-loop
fixed_at: 2026-12-18T08:55:40Z
review_path: /home/jake/workspace/refinery/.planning/phases/26-desktop-compare-view-and-investigation-loop/26-REVIEW.md
iteration: 1
findings_in_scope: 3
fixed: 3
skipped: 0
status: all_fixed
---

# Phase 26: Code Review Fix Report

**Fixed at:** 2026-12-18T08:55:40Z
**Source review:** `/home/jake/workspace/refinery/.planning/phases/26-desktop-compare-view-and-investigation-loop/26-REVIEW.md`
**Iteration:** 1

**Summary:**
- Findings in scope: 3
- Fixed: 3
- Skipped: 0

## Fixed Issues

### CR-01: Source-row lookup does not resolve the run's actual expected snapshot and can select the wrong reference

**Files modified:** `src/backend/server/handlers_findings.go`, `src/backend/server/handlers_source_rows_test.go`
**Commit:** `5f61a49`
**Applied fix:** Resolve expected rows from the primary contract's recorded raw snapshot and actual rows from the compare step's named reference snapshot; reject unresolved references. Added bound-input and multiple-reference regression coverage.

### WR-01: Clearing compare key/field options does not remove the persisted value

**Files modified:** `src/ui/src/views/transform/CompareOptions.tsx`, `src/ui/src/views/transform/CompareOptions.test.tsx`
**Commit:** `8e3c4a0`
**Applied fix:** Preserve only unknown row properties, explicitly replacing editable fields so cleared values are removed. Added coverage for all optional key/field values and unknown parameter round-tripping.

### WR-02: Rerun status says “Cleared” when discrepancy findings disappear but other findings remain

**Files modified:** `src/ui/src/views/workflow/CompareView.tsx`, `src/ui/src/views/workflow/compareFindings.ts`, `src/ui/src/views/workflow/CompareView.test.tsx`
**Commit:** `9d1af0b`
**Applied fix:** Compute rerun status from all finding categories, including tolerated, missing, unexpected, and duplicate-key counts, and fail closed when summaries are unavailable. Added regression coverage.

## Verification

Go tests, UI tests, and E2E ran in the isolated review-fix worktree `/home/jake/workspace/refinery/.claude/worktrees/rf-26-3070568-1797547901`; lint ran in the main checkout after the fixes were fast-forwarded because the isolated worktree has no dependency installation:

- `go test ./src/backend/server ./src/backend/duckdb -count=1` — passed
- `npm run test --workspace=src/ui` — passed (208 tests)
- `npm run e2e --workspace=src/ui -- compare` — passed (1 test)
- `npm run lint` — passed in the main checkout

---

_Fixed: 2026-12-18T08:55:40Z_
_Fixer: Claude (gsd-code-fixer)_
_Iteration: 1_
