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
  tokens: 5509
  tasks: 3
  commits: 10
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
    - src/ui/e2e/fixtures/compare-customers.recipe.yaml
    - src/ui/e2e/fixtures/legacy-customers.csv
    - src/ui/e2e/fixtures/replacement-customers.csv
  modified:
    - src/ui/src/views/workflow/workbenchModes.ts
    - src/ui/src/views/WorkflowView.tsx
    - src/ui/src/views/workflow/CompareView.tsx
    - src/ui/src/views/workflow/runInputs.ts
    - src/ui/src/views/transform/CompareOptions.tsx
    - src/ui/e2e/fixtures.ts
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
      - kind: e2e
        ref: "src/ui/e2e/compare.spec.ts#compare investigation: open finding, correct mapping, rerun, and observe cleared"
        status: pass
    human_judgment: false

commits: 10
plan_head_before: dce0b422ed732b69747604e5587154e4a03da104
plan_head_after: cb894c2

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
- **Files modified:** 8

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
7. **Task 3 gap fix: Close compare investigation e2e gap** - `cb894c2` (fix)

## Verification

- `npm run test --workspace=src/ui -- CompareView` — 8 tests passed.
- `npm run test --workspace=src/ui` — 44 files, 202 tests passed.
- `npm run build --workspace=src/ui` — passed.
- `npm run lint --workspace=src/ui` — passed.
- `npm run e2e --workspace=src/ui -- compare` — 1 passed.
- `npm run test --workspace=src/ui` — 44 files, 202 tests passed.
- `npm run lint` — passed.
- `npm run e2e --workspace=src/ui` — 21 passed, 1 skipped (README screenshots).

## TDD Gate Compliance

- Task 2: RED commit `0f2da14` failed on the intended missing helper behavior; GREEN commit `f4f4309` passed focused tests and the UI build.
- Task 3: RED commit `aacdbe0` failed on the intended missing category-delta helper; GREEN commit `690d862` passed focused tests and the UI build.
- No refactor commit was needed; `ec807c1` is a correctness fix for hook dependency/lint behavior.

## Deviations from Plan

### Auto-fixed Issues

**1. [Rule 1 - Bug] Added the missing compare reference-input contract to the run-input resolver**
- **Found during:** Task 3 gap verification
- **Issue:** Compare steps were not included when deriving required named reference inputs, so the fixture run omitted `replacement` and could not execute the compare step.
- **Fix:** Treat `compare` like other named-input transforms in `referenceInputIds`.
- **Files modified:** `src/ui/src/views/workflow/runInputs.ts`
- **Verification:** Compare Playwright scenario and full UI e2e suite passed.
- **Committed in:** `cb894c2`

**2. [Rule 1 - Bug] Prevented invalid automatic compare fields when the reference dataset is not yet resolved**
- **Found during:** Task 3 gap verification
- **Issue:** Compare editor fallback inferred expected-side columns as actual-side automatic fields, and saving them caused incompatible mappings.
- **Fix:** Only derive automatic same-name fields when the selected reference dataset is available.
- **Files modified:** `src/ui/src/views/transform/CompareOptions.tsx`
- **Verification:** Compare Playwright scenario, UI tests, and lint passed.
- **Committed in:** `cb894c2`

**3. [Rule 1 - Bug] Made empty findings pages and cleared rerun status render safely**
- **Found during:** Task 3 browser verification
- **Issue:** The backend can return a null rows value for an empty page, and the workbench lacked a visible cleared status after a persisted rerun.
- **Fix:** Normalize empty rows, guard key extraction, and render `Cleared` when a comparable rerun removes prior discrepancies.
- **Files modified:** `src/ui/src/views/workflow/CompareView.tsx`
- **Verification:** `npm run e2e --workspace=src/ui -- compare` passed with 1 test.
- **Committed in:** `cb894c2`

**4. [Rule 3 - Blocking] Supplied a deterministic test-only flagship compare fixture**
- **Found during:** Task 3 browser verification
- **Issue:** The original scenario opened the monthly-orders sample, which has no compare step or fixture.
- **Fix:** Added local e2e recipe/data and a fixture installer that creates a temporary project, imports both datasets, selects named inputs, and imports the workflow without changing the user-facing sample gallery.
- **Files modified:** `src/ui/e2e/fixtures.ts`, `src/ui/e2e/fixtures/`, `src/ui/e2e/compare.spec.ts`
- **Verification:** Compare scenario passes and is discovered as exactly 1 test.
- **Committed in:** `cb894c2`

**5. [Rule 1 - Bug] Stabilized findings reload effect dependencies**
- **Found during:** Task 3 verification
- **Issue:** The initial effect used a complex dependency expression and omitted the loader callback, causing lint failure.
- **Fix:** Memoized the findings loader and extracted the serialized key signature.
- **Files modified:** `src/ui/src/views/workflow/CompareView.tsx`
- **Verification:** Focused tests and lint passed.
- **Committed in:** `ec807c1`

**Total deviations:** 5 auto-fixed (4 Rule 1 bugs, 1 Rule 3 blocker).
**Impact on plan:** The gap fixes are limited to deterministic fixture setup, compare input correctness, safe empty-state rendering, and the required rerun status; no 26-04 entry-point surfaces were added.

## Issues Encountered

- The orchestrator-directed spot-check exposed that the original scenario used the wrong sample and that compare reference resolution, editor fallback fields, empty findings handling, and rerun status needed small corrections. These were fixed without adding 26-04 entry-point surfaces.

## User Setup Required

None - no external service configuration required.

## Next Phase Readiness

The compare workbench and investigation walkthrough now pass end to end through the selected compare-step mode. 26-04 can add findings badges, run-bar/inspector links, run-picker selection, and later entry-point assertions.

## Self-Check: PASSED

- All created source and test files exist.
- Task commits and the summary commit base are ancestors of the current HEAD.
- Focused tests, full UI tests, lint, the compare browser scenario (1 passed), and the full browser suite (21 passed, 1 skipped) passed.

---
*Phase: 26-desktop-compare-view-and-investigation-loop*
*Completed: 2026-12-17*
