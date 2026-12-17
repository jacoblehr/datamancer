---
phase: 26-desktop-compare-view-and-investigation-loop
reviewed: 2026-12-17T23:29:11Z
depth: standard
files_reviewed: 11
files_reviewed_list:
  - src/backend/server/handlers_findings.go
  - src/backend/server/handlers_source_rows_test.go
  - src/ui/e2e/compare.spec.ts
  - src/ui/src/views/transform/CompareOptions.tsx
  - src/ui/src/views/transform/CompareOptions.test.tsx
  - src/ui/src/views/workflow/CompareEntryPoints.test.tsx
  - src/ui/src/views/workflow/compareFindings.ts
  - src/ui/src/views/workflow/CompareView.tsx
  - src/ui/src/views/workflow/CompareView.test.tsx
  - src/ui/src/views/workflow/useWorkflowRun.ts
  - src/ui/src/views/WorkflowView.tsx
findings:
  critical: 0
  warning: 4
  info: 0
  total: 4
  necessity: 0
status: issues_found
---

# Phase 26: Code Review Report

**Reviewed:** 2026-12-17T23:29:11Z
**Depth:** standard
**Files Reviewed:** 11
**Status:** issues_found

## Summary

The incremental fixes address all three prior findings: source rows now resolve the primary snapshot and the compare step's named reference, cleared editor values are removed, and rerun status considers the full summary vector. The new originating-finding path is also gated on a succeeded run with a persisted compare summary and queries the rerun by the originating key. However, remaining state-management defects can display stale findings after rapid context changes, retain a historical run after a new unmatched run, and leave the run busy flag controlled by an obsolete run. The visible `Run comparison` CTA is still not wired to execute a run.

The focused Go tests, UI tests (25 tests), and UI production build pass.

## Confirmed Fixed Prior Findings

- **CR-01 fixed:** `sourceRowSnapshotPaths` resolves the primary input snapshot and the exact `params.input` reference rather than choosing an arbitrary reference (`handlers_findings.go:191-218`).
- **WR-01 fixed:** `compareParamsPatch` removes known editable properties before rebuilding rows, so cleared normalization, cast, tolerance, and expression values are not retained (`CompareOptions.tsx:29-55`).
- **WR-02 fixed:** summary status uses all discrepancy categories, and originating-finding status uses category + complete key + field with a changed-value comparison (`compareFindings.ts:24-39`).
- Failed, cancelled, and unmatched runs do not produce a rerun status: `CompareView` requires `run.status === 'succeeded'` and a step summary before querying the rerun (`CompareView.tsx:73-82`).

## Warnings

### WR-01: Stale findings responses can overwrite the selected run or filter state

**File:** `src/ui/src/views/workflow/CompareView.tsx:53-62`

**Issue:** `load` starts an asynchronous findings request without cancellation or a request-generation guard. If the user switches historical runs, changes filters quickly, or changes pages before an earlier response returns, the older response can call `setPage` after the newer request and display findings from the wrong run/filter. The same component also has an unguarded `selectFinding` request (`CompareView.tsx:84-95`), so an earlier drawer request can overwrite the detail for a later clicked row.

**Fix:** Track an incrementing request ID (or use `AbortController`) for both list and detail requests, and only commit `page`, `detail`, `error`, and loading state when the response belongs to the latest run/step/filter/selection.

### WR-02: A new successful unmatched run can leave an older historical run selected

**File:** `src/ui/src/views/WorkflowView.tsx:129-134`

**Issue:** After a run completes, `onSucceeded` updates `selectedCompareRun` only when `hasPersistedCompareEvidence(completedRun, compareStepIds)` is true. If the user was viewing an older historical run and the new successful run has no compare summary for the selected step, the old `selectedCompareRun` remains in state. The compare workbench therefore continues rendering the old run instead of the new unmatched run and never shows the required “compare step has no findings in this run” state.

**Fix:** Set the selected run to every new terminal successful run, including runs without compare evidence; let `CompareView` render its explicit unavailable/unmatched state. Clear the originating finding when the run context changes.

### WR-03: Obsolete run completion can clear the busy state for a newer input context

**File:** `src/ui/src/views/workflow/useWorkflowRun.ts:73-101`

**Issue:** The run's `isCurrent()` guard prevents stale work from updating most result state, but `finally` always executes `setRunning(false)`. If inputs change while an old run is polling, the old invocation can clear `running` for the new context. The UI can then allow a second run while the obsolete poll is still active, producing overlapping runs and stale completion/error interactions.

**Fix:** Guard the final state transition with the same context check, or associate each execution with a run token/ref and only clear `running` if that token is still current. Apply the same ownership rule to `bindingBusy` if its operations can overlap context changes.

### WR-04: The primary `Run comparison` action is not wired to run anything

**File:** `src/ui/src/views/workflow/CompareView.tsx:102`

**Issue:** The rendered button has no `onClick`, disabled state, or callback prop. It presents the UI-SPEC's primary rerun action but clicking it is a no-op; users must leave the workbench and use the global Run control. This leaves the edit-and-rerun loop incomplete and makes the visible CTA misleading.

**Fix:** Pass a run callback from `WorkflowView` that goes through the existing save/unsaved-changes and `useWorkflowRun` lifecycle, or remove the button until the action is implemented. Do not start a preview or mutate the selected historical run.

---

_Reviewed: 2026-12-17T23:29:11Z_
_Reviewer: Claude (gsd-code-reviewer)_
_Depth: standard_
