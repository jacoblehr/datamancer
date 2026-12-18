---
phase: 26-desktop-compare-view-and-investigation-loop
reviewed: 2026-12-18T11:08:00Z
depth: standard
files_reviewed: 8
files_reviewed_list:
  - src/ui/src/views/workflow/compareInvestigation.ts
  - src/ui/src/views/workflow/compareInvestigation.test.ts
  - src/ui/src/views/workflow/useCompareInvestigation.ts
  - src/ui/src/views/WorkflowView.tsx
  - src/ui/src/views/workflow/CompareView.tsx
  - src/ui/src/views/workflow/CompareView.test.tsx
  - src/ui/src/views/workflow/useWorkflowRun.ts
  - src/ui/e2e/compare.spec.ts
findings:
  critical: 0
  warning: 1
  info: 0
  total: 1
  necessity: 0
status: issues_found
---

# Phase 26: Code Review Report

**Reviewed:** 2026-12-18T11:08:00Z  
**Depth:** standard  
**Files Reviewed:** 8  
**Status:** issues_found

## Summary

Round-4 review covered the reducer integration, terminal-run ownership, direct-origin status gating, historical selection, input-context invalidation, async request guards, and the saved full-run CTA. The focused reducer/CompareView tests pass (24 tests).

R3-WR-01 and R3-WR-02 are genuinely fixed in the committed state: `originStatusApplies` requires the direct `previousRunId` relationship plus a succeeded persisted summary; step changes clear origin; historical step navigation preserves the reducer-selected run; and input changes reset selected run/origin/pending state. No parallel investigation `useState` owner remains in `WorkflowView`.

One transient context-leak remains: input changes are invalidated through a passive effect, allowing one render/paint of the old compare evidence under the new input selection.

## Warnings

### WR-01: Old compare evidence can flash after changing inputs

**File:** `src/ui/src/views/workflow/useCompareInvestigation.ts:8-10`; `src/ui/src/views/WorkflowView.tsx:141-147`

**Issue:** `useCompareInvestigation` dispatches `INPUT_CONTEXT_CHANGED` from `useEffect`. When an input selection changes while the compare workbench is visible, `inputContext` changes first, but the reducer still contains the previous `selectedCompareRun` and `WorkflowView` still has `mode === 'compare'` during the render before that passive effect runs. `renderCentre()` can therefore paint the prior run's findings against the newly selected inputs. This violates D-20's requirement that stale evidence cannot render in a new input context, even though the following effect clears it.

**Fix:** Gate compare rendering and other reducer-derived evidence on `investigation.inputContextKey === inputContext` (fall back to the default/grid state immediately), or synchronize the invalidation before paint with an appropriate layout-phase mechanism. Add a component regression that changes the input context while compare mode is displayed and asserts the old run is not rendered in the intervening render.

## Confirmed Fixed Prior Findings

- **R3-WR-01 fixed:** `originStatusApplies` now requires `run.previousRunId === originRunId`, a succeeded run, and persisted compare evidence (`src/ui/src/views/workflow/compareInvestigation.ts:94-97`); `SELECT_STEP` clears origin when the step changes, and the unrelated-rerun e2e assertion is present.
- **R3-WR-02 fixed:** `SELECT_STEP` preserves `selectedCompareRun`, `WorkflowView.selectStep` prefers the reducer-selected run, and `INPUT_CONTEXT_CHANGED` clears selected run/origin/pending state and requests the default view (`compareInvestigation.ts:66-82`, `WorkflowView.tsx:141-147,226-231`).
- **R2 async/run-ownership guarantees preserved:** list/detail request generations remain in `CompareView`, and input-context tokens still guard run/binding cleanup in `useWorkflowRun`.
- **Run comparison CTA guarantee preserved:** the CTA dispatches the rerun marker and enters the existing guarded full-run lifecycle; it remains disabled while active work is running.

---

_Reviewed: 2026-12-18T11:08:00Z_  
_Reviewer: Claude (gsd-code-reviewer)  
_Depth: standard_
