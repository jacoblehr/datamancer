---
phase: 26-desktop-compare-view-and-investigation-loop
plan: 05
subsystem: ui
tags: [react, typescript, compare, findings, rerun, playwright]
requires:
  - phase: 26-desktop-compare-view-and-investigation-loop
    provides: persisted compare workbench, findings queries, and save/run lifecycle
provides:
  - originating-finding identity retained across compare edit and rerun
  - exact-key persisted rerun lookup with fail-closed D-19 status
  - deterministic balance-mapping Playwright regression
 affects: [desktop-compare-view, investigation-loop, VIEW-05]
actuals:
  tokens: 5525
  tasks: 2
  commits: 4
tech-stack:
  added: []
  patterns:
    - origin finding state is carried separately from selected historical run state
    - rerun status is computed only after a succeeded run has persisted findings
key-files:
  created: []
  modified:
    - src/ui/src/views/WorkflowView.tsx
    - src/ui/src/views/workflow/CompareView.tsx
    - src/ui/src/views/workflow/compareFindings.ts
    - src/ui/src/views/workflow/useWorkflowRun.ts
    - src/ui/src/views/workflow/CompareView.test.tsx
    - src/ui/e2e/compare.spec.ts
key-decisions:
  - "The selected finding is retained as origin state while the existing full-run lifecycle creates the next immutable run."
  - "The originating status query uses the new run and the origin's complete normalized key; API failure or non-persisted state produces no status."
requirements-completed: [VIEW-02, VIEW-05]
coverage:
  - id: D1
    description: "CompareView carries an originating finding through save-and-run and renders Cleared, Still present, or Changed from exact-key persisted findings while category deltas remain independent."
    requirement: VIEW-05
    verification:
      - kind: unit
        ref: "src/ui/src/views/workflow/CompareView.test.tsx#classifies cleared, unchanged, and changed rerun findings"
        status: pass
      - kind: unit
        ref: "npm run test --workspace=src/ui -- CompareView"
        status: pass
    human_judgment: false
  - id: D2
    description: "The real legacy/replacement browser fixture corrects the balance mapping and observes the originating finding as Cleared after persisted findings load."
    requirement: VIEW-05
    verification:
      - kind: e2e
        ref: "src/ui/e2e/compare.spec.ts#compare investigation: open finding, correct mapping, rerun, and observe cleared"
        status: pass
      - kind: other
        ref: "npm run e2e --workspace=src/ui -- compare"
        status: pass
    human_judgment: false

commits: 4
plan_head_before: 1ea7aa5
plan_head_after: 82e53cf
duration: 8 min
completed: 2026-12-18
status: complete
---

# Phase 26 Plan 05: Origin-aware compare rerun summary

**Originating compare findings now survive recipe edits and report exact-key Cleared, Still present, or Changed status only after the new run's persisted evidence is available.**

## Performance

- **Duration:** 8 min
- **Started:** 2026-12-18T09:08:00Z
- **Completed:** 2026-12-18T09:18:00Z
- **Tasks:** 2
- **Files modified:** 6

## Accomplishments

- Retained the selected historical compare run and originating finding in `WorkflowView`, and passed the completed run through the existing run hook.
- Switched production `CompareView` rerun labeling from whole-summary status to an exact complete-key findings query evaluated by `rerunFindingStatus`; pending, failed, and unavailable evidence remain unlabeled.
- Hardened finding-key normalization against persisted metadata columns and added regression coverage for category/value changes and non-persisted reruns.
- Corrected the real browser scenario to edit the actual balance expression (`balance - 25`), wait for the persisted empty findings page, and assert `Cleared`.

## Task Commits

Each task was committed atomically:

1. **Task 1: Carry one originating finding through edit, run, and exact-key status** - `538a043` (feat)
2. **Task 2 RED: Add rerun persistence regression coverage** - `52e817e` (test)
3. **Task 2 GREEN: Verify persisted balance finding reruns** - `5aa3559` (feat)
4. **Task 2 fix: Satisfy rerun effect dependencies** - `82e53cf` (fix)

## Verification

- `npm run test --workspace=src/ui -- CompareView` — 11 tests passed.
- `npm run e2e --workspace=src/ui -- compare` — 1 passed.
- `npm run test --workspace=src/ui` — 45 files, 209 tests passed.
- `npm run lint` — passed with no warnings.
- `make test` — passed: all Go packages and the UI suite (45 files, 209 tests).

## TDD Gate Compliance

- RED commit `52e817e` preceded implementation and failed on the intended changed-category and non-persisted-rerun assertions; the target tests executed and failed semantically.
- GREEN commit `5aa3559` made the assertions pass and added the real fixture correction; final `82e53cf` resolved the exhaustive-dependencies lint gate without changing behavior.

## Deviations from Plan

### Auto-fixed Issues

**1. [Rule 1 - Bug] Corrected the browser expression used for the balance rerun**
- **Found during:** Task 2 e2e verification
- **Issue:** The first expression used `balance_cents` in the compare-side expression, but that column is unavailable at that point in the pipeline.
- **Fix:** Used the established compare-side `balance - 25` expression, which corrects 150/275/115 to the transformed expected values.
- **Files modified:** `src/ui/e2e/compare.spec.ts`
- **Verification:** `npm run e2e --workspace=src/ui -- compare` passed.
- **Committed in:** `5aa3559`

**2. [Rule 1 - Bug] Excluded persisted finding metadata from normalized complete keys**
- **Found during:** Task 2 e2e verification
- **Issue:** Raw-key, type, row-ID, and snake_case metadata fields were being sent as key components, so the originating finding query did not match the new run.
- **Fix:** Expanded the metadata exclusion set while retaining only normalized compare key columns.
- **Files modified:** `src/ui/src/views/workflow/compareFindings.ts`
- **Verification:** Focused tests and compare Playwright scenario passed.
- **Committed in:** `5aa3559`

**3. [Rule 1 - Bug] Resolved rerun effect lint dependencies
- **Found during:** Final verification
- **Issue:** TypeScript/oxlint reported a missing `originKey` effect dependency.
- **Fix:** Added the memoized key to the dependency list and re-ran lint/tests.
- **Files modified:** `src/ui/src/views/workflow/CompareView.tsx`
- **Verification:** `npm run lint`, focused tests, and e2e passed.
- **Committed in:** `82e53cf`

**Total deviations:** 3 auto-fixed (3 Rule 1 bugs).
**Impact on plan:** All fixes were directly required for the exact-key rerun behavior and verification; no architectural scope changed.

## Issues Encountered

The first two browser attempts exposed an invalid expression and then a metadata-contaminated exact-key query; both were corrected and the required scenario passed.

## User Setup Required

None - no external service configuration required.

## Next Phase Readiness

D-19 and the Phase 26 VIEW-05 rerun gap are closed in the web compare workflow. The prior run remains available through run history, and all required automated verification passes. Native packaged-shell walkthrough remains the phase-level human verification item from `26-VERIFICATION.md`.

## Self-Check: PASSED

- `26-05-SUMMARY.md` exists.
- Task commits `538a043`, `52e817e`, `5aa3559`, and `82e53cf` are ancestors of `HEAD`.
- Required focused tests, compare e2e, full UI tests, lint, and `make test` all pass.

---
*Phase: 26-desktop-compare-view-and-investigation-loop*
*Completed: 2026-12-18*
