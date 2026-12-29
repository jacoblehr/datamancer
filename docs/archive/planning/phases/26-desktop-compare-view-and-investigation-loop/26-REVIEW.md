---
phase: 26-desktop-compare-view-and-investigation-loop
reviewed: 2026-12-18T03:02:07Z
depth: standard
files_reviewed: 8
files_reviewed_list:
  - src/ui/src/api/workflow.ts
  - src/ui/src/api/__tests__/compareFindings.test.ts
  - src/ui/src/types/index.ts
  - src/ui/src/views/workflow/CompareView.tsx
  - src/ui/src/views/workflow/CompareView.test.tsx
  - src/ui/src/views/workflow/compareFindings.ts
  - src/ui/e2e/compare.spec.ts
  - src/backend/duckdb/compare_test.go
findings:
  critical: 1
  warning: 0
  info: 0
  total: 1
status: issues_found
---

# Phase 26: Code Review Report

**Reviewed:** 2026-12-18T03:02:07Z  
**Depth:** standard  
**Files Reviewed:** 8  
**Status:** issues_found

## Summary

Round-6 reviewed the incremental diff from `80ea09d..HEAD` against the actual Go wire shapes. The normalizer now maps all current snake_case finding metadata at the workflow API boundary, is copy-based and idempotent for ordinary rows, preserves unrelated row properties, and does not remap the source-rows response (whose `rows` are raw source-column maps). `fieldResult` now drives Different/Tolerated display semantics. The focused API/component tests pass (23 tests).

One edge-case contract defect remains: backend key columns are not reserved against camelCase metadata names, but the UI treats those names as metadata. A valid key/data column can therefore be lost or misinterpreted after normalization. The prior Phase 24 CR-01 snake_case/camelCase defect for ordinary finding rows is confirmed fixed; this is a separate collision case.

## Critical Issues

### CR-01: CamelCase key columns collide with normalized finding metadata

**File:** `src/ui/src/views/workflow/compareFindings.ts:3-8`; `src/ui/src/api/workflow.ts:4-22`

**Issue:** The backend findings query reserves only its snake_case fixed columns (`field_result`, `row_count`, `expected_row_ids`, etc.), so a legitimate compare key can be named `fieldResult`, `rowCount`, `expectedRawKey`, or another camelCase adapter name. The API adapter copies that key into the same property used for UI metadata and only fills the property when it is `undefined`; consequently a row containing a `fieldResult` key value will not receive the backend `field_result` value as `row.fieldResult`. Independently, `completeKey` always excludes these camelCase names as metadata, so the key is omitted from the displayed key columns and exact-key queries. For example, with key column `fieldResult`, a backend row containing `{fieldResult: "A", field_result: "different"}` is rendered with no `fieldResult` key and its finding state is read as `"A"` rather than `Different`.

**Fix:** Prevent this namespace collision at the contract boundary: either reject/reserve camelCase adapter names for compare key columns in the backend, or represent normalized metadata in a collision-safe structure and update `completeKey`/query serialization accordingly. Add a regression using a key named `fieldResult` (and the other adapter names) that verifies the key remains searchable and `field_result` still controls state rendering.

## Confirmed Fixed Prior Findings

- **Phase 24 CR-01:** Ordinary backend snake_case finding metadata (`field_result`, `row_count`, side-qualified row IDs, raw keys, and types) is now normalized once in `workflowApi.findings`; key and unrelated row properties pass through for non-colliding names.
- **Round-5 R4-WR-01:** The prior review artifact's stale RunBar/context-gating finding remains outside this incremental file diff and is not reclassified here.

---

_Reviewed: 2026-12-18T03:02:07Z_  
_Reviewer: Claude (gsd-code-reviewer)  
_Depth: standard_
