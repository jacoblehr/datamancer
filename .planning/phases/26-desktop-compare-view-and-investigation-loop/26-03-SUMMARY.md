---
phase: 26-desktop-compare-view-and-investigation-loop
plan: 03
subsystem: ui
tags: [react, typescript, compare, findings, investigation]
requires:
  - phase: 26-desktop-compare-view-and-investigation-loop
    provides: typed findings/source-row APIs and lossless compare editor
provides:
  - full-width compare workbench with persisted findings paging, filters, summary, and source evidence drawer
  - pure complete-key, identity, rerun-status, delta, alignment, and duplicate-label helpers
  - compare workbench mode integration, focused tests, and Playwright investigation scenario
affects: [desktop-compare-view, investigation-loop, phase-26-04]
actuals:
  tokens: 4836
  tasks: 3
  commits: 6
tech-stack:
  added: []
  patterns:
    - run/step-scoped findings and source-row loading with fixed backend page size 100
    - exact full composite-key filters and fail-closed rerun comparison helpers
    - semantic status/alert regions and bounded source evidence rendering
key-files:
  created:
    - src/ui/src/views/workflow/CompareView.tsx
    - src/ui/src/views/workflow/compareFindings.ts
    - src/ui/src/views/workflow/CompareView.test.tsx
    - src/ui/e2e/compare.spec.ts
  modified:
    - src/ui/src/views/workflow/workbenchModes.ts
    - src/ui/src/views/WorkflowView.tsx
key-decisions:
  - "Compare mode is selected only for a succeeded run with persisted compare metadata; unavailable runs remain explicit and usable states."
  - "Composite-key requests are sent only when every observed key component is supplied; source evidence remains run-scoped and bounded."
requirements-completed: [VIEW-02, VIEW-03, VIEW-05]
coverage:
  - id: D1
    description: "Eligible saved compare runs render full summary categories, exact filters, fixed 100-row findings pages, and semantic finding cells."
    requirement: VIEW-02
    verification:
      - kind: unit
        ref: "src/ui/src/views/workflow/CompareView.test.tsx#renders the full-width compare workbench shell for an eligible run"
        status: pass
      - kind: other
        ref: "npm run lint --workspace=src/ui"
        status: pass
    human_judgment: false
  - id: D2
    description: "Selecting a finding requests exact-key findings and run-scoped source rows, then aligns expected and actual source evidence."
    requirement: VIEW-03
    verification:
      - kind: unit
        ref: "src/ui/src/views/workflow/CompareView.test.tsx#aligns mapped columns before one-sided source columns"
        status: pass
    human_judgment: false
  - id: D3
    description: "Rerun comparison helpers expose category deltas and fail-closed Cleared, Still present, and Changed semantics, with a browser walkthrough."
    requirement: VIEW-05
    verification:
      - kind: unit
        ref: "src/ui/src/views/workflow/CompareView.test.tsx#classifies cleared, unchanged, and changed rerun findings"
        status: pass
      - kind: unit
        ref: "src/ui/src/views/workflow/CompareView.test.tsx#computes category deltas for a persisted rerun"
        status: pass
    human_judgment: true
    rationale: "The Playwright scenario was discovered but not run because the compare sample fixture and later navigation entry points are supplied by the adjacent 26-04 plan."

commits: 6
plan_head_before: 227d3a8ca20a20bb8ab592cba3723419d35707ff
plan_head_after: ec807c1

duration: 14 min
completed: 2026-12-17
status: complete
---

# Phase 26 Plan 03: Desktop compare workbench and investigation loop summary

**Persisted compare findings now have a full-width, bounded investigation workbench with exact filters, immutable source evidence, and rerun status helpers.**

## Performance

- **Duration:** 14 min
- **Started:** 2026-12-17T21:45:00Z
- **Completed:** 2026-12-17T21:59:04Z
- **Tasks:** 3
- **Files modified:** 6

## Accomplishments

- Added compare workbench mode integration and a full-width `CompareView` that requires a succeeded run with persisted compare metadata.
- Added summary category cards, backend-driven category/field/full-key filters, fixed 100-row paging, semantic finding states, explicit absent values, and accessible loading/error states.
- Added exact-key detail loading for all matching findings plus run-scoped source rows, aligned source columns, differing-cell highlighting, duplicate bounds, and edit/navigation actions.
- Added pure finding identity, complete-key, query, alignment, duplicate-label, category-delta, and rerun-status helpers, focused tests, and the compare browser walkthrough.

## Task Commits

Each task was committed atomically:

1. **Task 1: Trace one finding through the full-width compare workbench** - `dce0b42` (feat)
2. **Task 2 RED: Add compare filter and duplicate semantics tests** - `0f2da14` (test)
3. **Task 2 GREEN: Expand compare filters and diff semantics** - `f4f4309` (feat)
4. **Task 3 RED: Add rerun delta status tests** - `aacdbe0` (test)
5. **Task 3 GREEN: Complete compare rerun status walkthrough** - `690d862` (feat)
6. **Task 3 fix: Stabilize compare findings reload effect** - `ec807c1` (fix)

## Verification

- `npm run test --workspace=src/ui -- CompareView` — 8 tests passed.
- `npm run test --workspace=src/ui` — 44 files, 202 tests passed.
- `npm run build --workspace=src/ui` — passed.
- `npm run lint --workspace=src/ui` — passed.
- `npm run e2e --workspace=src/ui -- --list` — compare scenario discovered.
- Full compare Playwright execution was not run because the compare sample/entry-point surfaces are completed by 26-04.

## TDD Gate Compliance

- Task 2: RED commit `0f2da14` failed on the intended missing helper behavior; GREEN commit `f4f4309` passed focused tests and the UI build.
- Task 3: RED commit `aacdbe0` failed on the intended missing category-delta helper; GREEN commit `690d862` passed focused tests and the UI build.
- No refactor commit was needed; `ec807c1` is a correctness fix for hook dependency/lint behavior.

## Deviations from Plan

### Auto-fixed Issues

**1. [Rule 1 - Bug] Stabilized findings reload effect dependencies**
- **Found during:** Task 3 verification
- **Issue:** The initial effect used a complex dependency expression and omitted the loader callback, causing lint failure.
- **Fix:** Memoized the findings loader and extracted the serialized key signature.
- **Files modified:** `src/ui/src/views/workflow/CompareView.tsx`
- **Verification:** Focused tests and lint passed.
- **Committed in:** `ec807c1`

**Total deviations:** 1 auto-fixed (Rule 1 bug).
**Impact on plan:** Required for a warning-free UI build; no scope creep.

## Issues Encountered

- The compare Playwright scenario is registered and discovered, but its flagship compare fixture and later entry-point wiring are part of the adjacent 26-04 plan, so it was not executed in this plan.

## User Setup Required

None - no external service configuration required.

## Next Phase Readiness

The typed APIs, compare editor, and workbench rendering contract are ready for 26-04 to add findings badges, run-bar/inspector links, run-picker selection, and complete browser entry-point assertions.

## Self-Check: PASSED

- All created source and test files exist.
- Task commits and the summary commit base are ancestors of the current HEAD.
- Focused tests, full UI tests, build, and lint passed; compare browser scenario is discoverable.

---
*Phase: 26-desktop-compare-view-and-investigation-loop*
*Completed: 2026-12-17*
