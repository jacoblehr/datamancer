---
phase: 26-desktop-compare-view-and-investigation-loop
reviewed: 2026-12-18T11:37:00Z
depth: standard
files_reviewed: 4
files_reviewed_list:
  - src/ui/src/views/workflow/compareInvestigation.ts
  - src/ui/src/views/workflow/compareInvestigation.test.ts
  - src/ui/src/views/WorkflowView.tsx
  - src/ui/src/views/workflow/CompareView.test.tsx
findings:
  critical: 0
  warning: 1
  info: 0
  total: 1
  necessity: 0
status: issues_found
---

# Phase 26: Code Review Report

**Reviewed:** 2026-12-18T11:37:00Z  
**Depth:** standard  
**Files Reviewed:** 4  
**Status:** issues_found

## Summary

Round-5 reviewed the incremental render-time context gate and its tests. `investigationForContext` correctly withholds reducer-owned selected run, origin, and pending rerun state on a context mismatch, and the focused UI tests pass (26 tests). R4-WR-01 is partially fixed: the centre view, step-stack badge, and inspector run are gated synchronously.

One entry point remains ungated. The old `run` is retained by `useWorkflowRun` across input changes, and `WorkflowView` continues rendering its `RunBar` with an `Open findings` action. That action can re-select the old run after reducer normalization, making the new context appear valid and rendering old findings against the newly selected inputs.

## Warnings

### WR-01: Stale RunBar entry can reintroduce old findings after input changes

**File:** `src/ui/src/views/WorkflowView.tsx:239-247,572-580`

**Issue:** Changing the primary/reference input changes `inputContext`, but the bottom `RunBar` is still rendered from the retained `run` state and its `Open findings` callback remains active. After the passive investigation reset has run, `investigation.selectedCompareRun` is null, so clicking that stale button calls `selectHistoricalRun(selectedRun, stepId)` and sets compare mode. The subsequent render has the current context key and therefore passes `investigationContextValid`, causing the old run's findings to render under the new inputs. This violates D-20 and means the synchronous gate does not cover every compare entry point.

**Concrete scenario:** View compare run `A`, change the primary dataset to `B`, wait for the input-change effect, then click the still-visible `Open findings` link in the bottom run bar. The UI opens run `A`'s findings while `B` is selected.

**Fix:** Suppress or context-invalidate the RunBar findings entry when the displayed run is not owned by the current input context, and reject `openFindings` callbacks for stale contexts. For example, clear `run` when `inputContext` changes in `useWorkflowRun`, or pass `onOpenFindings` only when the run carries the current input-context ownership token; additionally have `openFindings` verify the callback's run/context before dispatching historical selection. Add a WorkflowView-level regression that changes inputs, clicks the retained RunBar entry, and asserts the old run cannot enter compare mode.

## Confirmed Fixed Prior Findings

- **R4-WR-01 render flash:** The new `investigationForContext` projection returns a reset/default state synchronously on context mismatch, and `renderCentre` no longer passes the stale selected run or origin to `CompareView`.
- **R3-WR-01:** Direct rerun origin/status remains gated by the matching `previousRunId`, succeeded status, and persisted compare summary.
- **R3-WR-02:** Historical run selection remains explicit and read-only; step changes preserve the selected run while clearing origin context when the step changes; input-context reducer normalization still clears selected evidence.

---

_Reviewed: 2026-12-18T11:37:00Z_  
_Reviewer: Claude (gsd-code-reviewer)  
_Depth: standard_
