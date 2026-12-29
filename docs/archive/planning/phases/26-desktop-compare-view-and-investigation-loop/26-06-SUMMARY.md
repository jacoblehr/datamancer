---
phase: 26-desktop-compare-view-and-investigation-loop
plan: 06
subsystem: ui
tags: [react, typescript, compare, findings, run-history, playwright]
requires:
  - phase: 26-desktop-compare-view-and-investigation-loop
    provides: persisted compare findings, origin-aware rerun status, and bounded run-history entry points
provides:
  - selected historical compare runs remain the CompareView data source
  - terminal runs replace selected compare runs only when persisted compare summaries exist
  - exact unmatched-step messaging with an existing run-details action
  - browser coverage proving immutable prior findings remain visible after a corrected rerun
affects: [desktop-compare-view, investigation-loop, VIEW-05]
actuals:
  tokens: 2761
  tasks: 2
  commits: 3
tech-stack:
  added: []
  patterns:
    - selected historical Run objects are passed directly through the existing compare-mode callback
    - compare evidence availability is checked before replacing historical selection
    - unavailable compare evidence fails closed with a run-scoped details action
key-files:
  created: []
  modified:
    - src/ui/src/views/WorkflowView.tsx
    - src/ui/src/views/workflow/CompareView.tsx
    - src/ui/src/views/workflow/CompareView.test.tsx
    - src/ui/src/views/workflow/CompareEntryPoints.test.tsx
    - src/ui/e2e/compare.spec.ts
key-decisions:
  - "Historical run selection remains read-only and uses the exact Run object supplied by the existing run-picker callback."
  - "A completed run replaces selected compare state only when it contains persisted compare summary evidence."
  - "Missing compare findings use the approved unmatched-step copy and navigate to the existing Runs inspector rather than inventing a new endpoint."
patterns-established:
  - "CompareView receives selected run identity directly; it never falls back to the latest run once history selection occurs."
  - "First, failed, and unmatched states do not render originating-finding status labels."
requirements-completed: [VIEW-05]
coverage:
  - id: D1
    description: "Selecting a historical run retains its exact run and compare-step identity, and a persisted terminal run can replace it without mutating prior evidence."
    requirement: VIEW-05
    verification:
      - kind: unit
        ref: "src/ui/src/views/workflow/CompareEntryPoints.test.tsx#replaces the selected compare run only when persisted compare evidence exists"
        status: pass
      - kind: unit
        ref: "src/ui/src/views/workflow/CompareView.test.tsx#renders the exact selected historical run without substituting another run"
        status: pass
      - kind: e2e
        ref: "src/ui/e2e/compare.spec.ts#history reopens the original immutable run after correction"
        status: pass
    human_judgment: false
  - id: D2
    description: "First-run and unmatched-step states use truthful approved copy, expose run details, and never claim Cleared, Still present, or Changed."
    requirement: VIEW-05
    verification:
      - kind: unit
        ref: "src/ui/src/views/workflow/CompareView.test.tsx#shows the exact unmatched-step message and run-details action without a status"
        status: pass
      - kind: unit
        ref: "src/ui/src/views/workflow/CompareView.test.tsx#labels a first run without exposing a finding status"
        status: pass
      - kind: e2e
        ref: "npm run e2e --workspace=src/ui -- compare"
        status: pass
    human_judgment: false

commits: 3
plan_head_before: 82e53cf
plan_head_after: 520bae9
duration: 6 min
completed: 2026-12-18
status: complete
---

# Phase 26 Plan 06: Historical compare selection and truthful unmatched states summary

**Historical compare findings now remain selected and read-only across reruns, while missing persisted evidence uses exact truthful messaging instead of misleading status output.**

## Performance

- **Duration:** 6 min
- **Started:** 2026-12-18T09:20:00Z
- **Completed:** 2026-12-18T09:26:00Z
- **Tasks:** 2
- **Files modified:** 5

## Accomplishments
- Preserved the exact historical `Run` selected from the existing findings picker and added regression coverage for the selected run identity.
- Prevented a terminal run without persisted compare evidence from replacing an older selected run.
- Added the exact unmatched-step message and a link-style action into the existing Runs inspector; failed and unmatched states remain fail-closed.
- Extended the real compare Playwright walkthrough to reopen the earlier run after correction and verify its original balance discrepancy remains visible.

## Task Commits

Each task was committed atomically:

1. **Task 1: Render the exact historical run selected from the run picker** - `8e1e322` (feat)
2. **Task 2 RED: Add unmatched compare state coverage** - `80077a2` (test)
3. **Task 2 GREEN: Explain unmatched compare runs and verify historical read-only selection** - `520bae9` (feat)

**Plan metadata:** pending

## Verification

- `npm run test --workspace=src/ui -- CompareEntryPoints CompareView` — 2 files, 18 tests passed.
- `npm run e2e --workspace=src/ui -- compare` — 1 passed, including reopening the earlier run and checking original values.
- `npm run test --workspace=src/ui` — 45 files, 213 tests passed.
- `npm run lint` — passed with no warnings.
- `make test` — passed all Go packages and the UI suite (45 files, 213 tests).

## TDD Gate Compliance

- RED commit `80077a2` followed a failing semantic run of the unmatched-step assertion; the target failed because CompareView still rendered the generic unavailable state.
- GREEN commit `520bae9` made the unmatched state and run-details action pass, and the final browser scenario passed.
- No refactor commit was needed.

## Deviations from Plan

### Auto-fixed Issues

**1. [Rule 1 - Bug] Stabilized the historical-run Playwright selector**
- **Found during:** Task 2 verification
- **Issue:** The Runs inspector toggle was ambiguous while the inspector was already open, and an unscoped Open findings selector could target the latest-run bar instead of history.
- **Fix:** Used the exact Runs control, preserved an already-visible history panel, and scoped the historical action to `section[aria-labelledby="run-history"]`.
- **Files modified:** `src/ui/e2e/compare.spec.ts`
- **Verification:** `npm run e2e --workspace=src/ui -- compare` passed.
- **Committed in:** `520bae9`

---

**Total deviations:** 1 auto-fixed (1 Rule 1).
**Impact on plan:** The fix only made the required historical browser regression deterministic; no scope or architecture changed.

## Issues Encountered

The first historical browser assertion selected the wrong Runs control/action due to duplicate accessible labels. The selectors were scoped and the mandated e2e command was rerun successfully.

## User Setup Required

None - no external service configuration required.

## Next Phase Readiness

VIEW-05 gap closure is implemented: historical findings are selected read-only, unmatched compare steps explain missing persisted evidence, and the full UI, lint, Go, and compare browser checks pass. The remaining phase-level native packaged-shell walkthrough is still a human verification item from `26-VERIFICATION.md`.

## Self-Check: PASSED

- Summary file exists.
- Task commits `8e1e322`, `80077a2`, and `520bae9` are ancestors of `HEAD`.
- Required focused tests, compare e2e, full UI tests, lint, and `make test` all passed.
- Baseline `src/backend/duckdb/sqlstep.go` and unrelated planning/runtime artifacts were not staged.

---
*Phase: 26-desktop-compare-view-and-investigation-loop*
*Completed: 2026-12-18*
