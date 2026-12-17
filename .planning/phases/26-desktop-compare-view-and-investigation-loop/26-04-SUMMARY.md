---
phase: 26-desktop-compare-view-and-investigation-loop
plan: 04
subsystem: ui
tags: [react, typescript, compare, runs, accessibility, playwright]
requires:
  - phase: 26-desktop-compare-view-and-investigation-loop
    provides: persisted compare workbench and compare-mode selection contract
provides:
  - compare findings entry points from the step stack, run bar, and runs inspector
  - bounded newest-first compare run history with read-only selection affordances
  - accessible loading, empty, error, keyboard, and eligibility states
  - e2e coverage for all compare navigation entry points
affects: [desktop-compare-view, investigation-loop]
actuals:
  tokens: 5358
  tasks: 2
  commits: 3
tech-stack:
  added: []
  patterns:
    - persisted run-scoped compare eligibility for every findings action
    - 50-run initial history page with explicit older-history expansion
    - shared navigation callback preserving immutable run and step identity
key-files:
  created:
    - src/ui/src/views/workflow/CompareEntryPoints.test.tsx
  modified:
    - src/ui/src/components/StepStack.tsx
    - src/ui/src/components/RunHistory.tsx
    - src/ui/src/components/useRunHistory.ts
    - src/ui/src/views/workflow/RunBar.tsx
    - src/ui/src/views/workflow/RunsPanel.tsx
    - src/ui/src/views/workflow/WorkflowInspector.tsx
    - src/ui/src/views/WorkflowView.tsx
    - src/ui/e2e/compare.spec.ts
key-decisions:
  - "All findings actions require a succeeded run and persisted compare summary for the selected compare step."
  - "Historical run selection reuses the existing compare-mode callback and never edits saved findings or source values."
  - "Initial history is fetched newest-first in 50-entry pages and exposes Show older runs for continuation."
patterns-established:
  - "Entry-point actions pass only run ID context through the existing WorkflowView selection state."
  - "Loading uses role=status, failures use role=alert, and no-eligible history explains the successful-run prerequisite."
requirements-completed: [VIEW-02, VIEW-05]
coverage:
  - id: D1
    description: "Eligible persisted compare runs expose Open findings from the step stack, run bar, and runs inspector while ineligible runs expose no action."
    requirement: VIEW-02
    verification:
      - kind: unit
        ref: "src/ui/src/views/workflow/CompareEntryPoints.test.tsx#exposes the step-stack findings action only for an eligible saved run"
        status: pass
      - kind: e2e
        ref: "src/ui/e2e/compare.spec.ts#compare investigation entry-point assertions"
        status: pass
    human_judgment: false
  - id: D2
    description: "Compare history is bounded, newest-first, read-only, and retains run/step context through accessible empty and loading states."
    requirement: VIEW-05
    verification:
      - kind: unit
        ref: "src/ui/src/views/workflow/CompareEntryPoints.test.tsx#keeps eligibility tied to persisted compare summaries and bounds history at 50"
        status: pass
      - kind: other
        ref: "npm run test --workspace=src/ui && npm run lint"
        status: pass
    human_judgment: false

commits: 3
plan_head_before: 3b4bd53
plan_head_after: 5f3955a

duration: 12 min
completed: 2026-12-17
status: complete
---

# Phase 26 Plan 04: Compare entry points and bounded run history summary

**Compare findings are now reachable from every required desktop surface with persisted-run eligibility, immutable history selection, and accessible navigation states.**

## Performance

- **Duration:** 12 min
- **Started:** 2026-12-17T08:30:00Z
- **Completed:** 2026-12-17T08:42:20Z
- **Tasks:** 2
- **Files modified:** 9

## Accomplishments

- Added findings actions to eligible compare steps, the latest-run bar, and historical runs in the runs inspector.
- Connected every action to the existing WorkflowView compare-mode selection contract, preserving the selected run and step without editing historical data.
- Changed run history to newest-first 50-entry pages with explicit Show older runs expansion, plus truthful empty/loading/error and focus-visible states.
- Added focused entry-point tests and extended the real Playwright compare walkthrough across the step-stack, run-bar, and runs-inspector paths.

## Task Commits

Each task was committed atomically:

1. **Task 1: Trace a compare finding from history entry point into the workbench** - `9370349` (feat)
2. **Task 2 RED: Add bounded compare history assertions** - `49b5049` (test)
3. **Task 2 GREEN: Bound compare history and accessible states** - `5f3955a` (feat)

## Verification

- `npm run test --workspace=src/ui -- CompareEntryPoints` — 3 tests passed.
- `npm run test --workspace=src/ui` — 45 files, 205 tests passed.
- `npm run lint` — passed.
- `npm run e2e --workspace=src/ui -- compare` — 1 passed.

## TDD Gate Compliance

- Task 2 RED commit `49b5049` failed on the intended missing 50-entry history contract; the target assertion executed and failed semantically.
- Task 2 GREEN commit `5f3955a` passed focused tests, the full UI suite, lint, and the compare browser walkthrough.
- No refactor commit was needed.

## Deviations from Plan

### Auto-fixed Issues

**1. [Rule 2 - Missing Critical] Increased the run-history page size to the required 50 entries**
- **Found during:** Task 2
- **Issue:** The existing shared history hook fetched only 20 entries, preventing the plan's bounded 50-entry picker contract.
- **Fix:** Changed the initial/page fetch size to 50 and retained explicit older-page loading.
- **Files modified:** `src/ui/src/components/useRunHistory.ts`
- **Verification:** Focused tests, full UI tests, lint, and e2e passed.
- **Committed in:** `5f3955a`

**2. [Rule 1 - Bug] Stabilized Playwright selectors after adding multiple findings entry points**
- **Found during:** Task 2 e2e verification
- **Issue:** The original exact text selector became ambiguous once the same compare step appeared in the step stack and input chooser, and the runs inspector remained open during rerun navigation.
- **Fix:** Used role-scoped selectors, explicitly closed the runs inspector before the final navigation, and asserted the run-bar action after rerun.
- **Files modified:** `src/ui/e2e/compare.spec.ts`
- **Verification:** `npm run e2e --workspace=src/ui -- compare` — 1 passed.
- **Committed in:** `5f3955a`

**Total deviations:** 2 auto-fixed (1 Rule 2, 1 Rule 1).
**Impact on plan:** Both changes were required to satisfy the specified history bound and keep the mandated real browser verification deterministic; no architectural scope changed.

## Issues Encountered

None remaining.

## User Setup Required

None - no external service configuration required.

## Next Phase Readiness

The desktop compare workbench can now be entered from all required navigation surfaces, and historical compare runs remain bounded and read-only. The phase is ready for final UI walkthrough/verification.

## Self-Check: PASSED

- Summary file exists.
- Task commits `9370349`, `49b5049`, and `5f3955a` are ancestors of the plan head.
- Required focused tests, full UI tests, lint, and real compare e2e verification passed.

---
*Phase: 26-desktop-compare-view-and-investigation-loop*
*Completed: 2026-12-17*
