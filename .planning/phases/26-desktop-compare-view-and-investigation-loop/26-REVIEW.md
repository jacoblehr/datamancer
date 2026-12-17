---
phase: 26-desktop-compare-view-and-investigation-loop
reviewed: 2026-12-18T09:58:00Z
depth: standard
files_reviewed: 6
files_reviewed_list:
  - src/ui/e2e/compare.spec.ts
  - src/ui/src/views/WorkflowView.tsx
  - src/ui/src/views/workflow/CompareView.tsx
  - src/ui/src/views/workflow/CompareView.test.tsx
  - src/ui/src/views/workflow/useWorkflowRun.ts
  - src/ui/src/views/workflow/useWorkflowRun.test.ts
findings:
  critical: 0
  warning: 2
  info: 0
  total: 2
  necessity: 0
status: issues_found
---

# Phase 26: Code Review Report

**Reviewed:** 2026-12-18T09:58:00Z  
**Depth:** standard  
**Files Reviewed:** 6  
**Status:** issues_found

## Summary

Round 3 fixes genuinely address all four round-2 findings: list and detail requests are generation-owned, successful unmatched runs become selected, the CTA enters the normal run lifecycle and is disabled while busy, and obsolete run/binding operations cannot clear current-context busy state. The focused UI tests pass (17 tests).

Two state regressions remain around originating-finding scope and historical selection.

## Confirmed Fixed Prior Findings

- **R2-WR-01 fixed:** `CompareView` guards findings-list and source/detail page, error, and loading commits with request generations (`CompareView.tsx:56-71`, `103-117`), and invalidates detail requests on run/step changes and drawer close.
- **R2-WR-02 fixed:** every successful terminal run is assigned to `selectedCompareRun`, including unmatched runs (`WorkflowView.tsx:129-134`); the unmatched branch is now reachable.
- **R2-WR-03 fixed:** `running` and both `bindingBusy` cleanup paths require ownership of the input-context token (`useWorkflowRun.ts:112-157`); the input-context reset also releases stale UI state.
- **R2-WR-04 fixed:** `Run comparison` is wired to the existing guarded `handleRun` path and disabled while running/binding work is active (`WorkflowView.tsx:363-371`, `CompareView.tsx:125`). The e2e flow now clicks this CTA and verifies the earlier run's evidence remains unchanged.

## Warnings

### WR-01: Originating-finding status is not limited to the rerun it originated from

**File:** `src/ui/src/views/workflow/CompareView.tsx:85-94`

**Issue:** The rerun-status guard checks only that the current run has *some* previous run, is successful, and has a summary. It does not require `run.previousRunId === originRunId`, even though `originRunId` is passed into the component and included only as an unused effect dependency. Consequently, after a finding is rerun once, a later unrelated full run (or another run from the same view) can query the old finding key and display `Cleared`, `Still present`, or `Changed` as though it were the current run's originating finding. The same stale origin is retained when switching to another step in the same selected run because `openFindings` clears origin state only when the run ID changes (`WorkflowView.tsx:232-242`).

**Fix:** Scope the status request to `run.previousRunId === originRunId`, and clear `originFinding`/`originRunId` whenever the selected step or input context changes. Preserve the origin only for the single CTA-initiated rerun that directly follows the originating run.

### WR-02: Historical run selection is lost during step navigation and input changes

**File:** `src/ui/src/views/WorkflowView.tsx:142-144,222-228`

**Issue:** `selectStep` chooses `run ?? lastRun` instead of `selectedCompareRun ?? run ?? lastRun`, so selecting a compare step while viewing an older historical run silently switches the workbench back to the latest run. Separately, changing `inputContext` resets only binding mode; it leaves `selectedCompareRun`, `originFinding`, and the active compare mode intact, allowing evidence from the previous input selection to remain selected/rendered against the new input context. This violates the read-only historical-selection contract and can show evidence unrelated to the currently selected inputs.

**Fix:** Use `selectedCompareRun ?? run ?? lastRun` when navigating steps, and invalidate selected historical run/origin/compare mode on input-context changes (or explicitly return to the input/grid state) before allowing new-context evidence to render.

## Info

---

_Reviewed: 2026-12-18T09:58:00Z_  
_Reviewer: Claude (gsd-code-reviewer)  
_Depth: standard_
