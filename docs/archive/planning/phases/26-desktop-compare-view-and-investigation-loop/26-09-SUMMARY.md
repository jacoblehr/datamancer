---
phase: 26-desktop-compare-view-and-investigation-loop
plan: 09
subsystem: ui
tags: [react, typescript, compare, investigation, input-context, vitest, playwright]
requires:
  - phase: 26-desktop-compare-view-and-investigation-loop
    provides: reducer-owned compare investigation state and passive input-context normalization
provides:
  - synchronous render-time context validation for reducer-derived compare evidence
  - regression coverage preventing stale compare evidence during input changes
  - closed R4-WR-01 review disposition
 affects: [desktop-compare-view, investigation-loop, VIEW-02, VIEW-05]
tech-stack:
  added: []
  patterns:
    - pure investigationForContext selector fails closed to a default projection on context mismatch
    - WorkflowView withholds compare mode, selected run, origin, and inspector evidence until context matches
key-files:
  created: []
  modified:
    - src/ui/src/views/workflow/compareInvestigation.ts
    - src/ui/src/views/workflow/compareInvestigation.test.ts
    - src/ui/src/views/WorkflowView.tsx
    - src/ui/src/views/workflow/CompareView.test.tsx
    - .planning/phases/26-desktop-compare-view-and-investigation-loop/26-REVIEW-DISPOSITION.md
key-decisions:
  - "Keep INPUT_CONTEXT_CHANGED in the existing passive effect for reducer convergence, but make investigationForContext the first render-time evidence boundary."
  - "On mismatch, return an invalid/default projection and require the raw reducer context key to match before CompareView or other reducer-derived run evidence is consumed."
requirements-completed: [VIEW-05, VIEW-02]
coverage:
  - id: D1
    description: "Compare investigation evidence is synchronously gated to the current input context before rendering."
    requirement: VIEW-02
    verification:
      - kind: unit
        ref: "src/ui/src/views/workflow/compareInvestigation.test.ts#investigationForContext > returns only context-valid reducer state during an input change"
        status: pass
      - kind: unit
        ref: "npm run test --workspace=src/ui"
        status: pass
      - kind: e2e
        ref: "npm run e2e --workspace=src/ui -- compare"
        status: pass
    human_judgment: false
  - id: D2
    description: "The intervening render after an input change withholds the prior run identity and findings before passive normalization."
    requirement: VIEW-05
    verification:
      - kind: unit
        ref: "src/ui/src/views/workflow/CompareView.test.tsx#withholds stale findings in the render before passive input invalidation"
        status: pass
      - kind: other
        ref: "npm run lint"
        status: pass
      - kind: other
        ref: "make test"
        status: pass
    human_judgment: false
metrics:
  duration: 6 min
  completed: 2026-12-18
status: complete
commits: 3
plan_head_before: 5c798fe
plan_head_after: 16b22e6
---

# Phase 26 Plan 09: Synchronous compare context gating summary

**Compare investigation now fails closed during input-context transitions, preventing stale historical findings from flashing before passive reducer normalization.**

## Performance

- **Duration:** approximately 6 min
- **Started:** 2026-12-18T01:26:42Z
- **Completed:** 2026-12-18T01:32:13Z
- **Tasks:** 1
- **Files modified:** 5

## Accomplishments

- Added `investigationForContext` as a pure selector that preserves matching investigation state and returns a safe default projection for mismatched input contexts.
- Gated `WorkflowView` compare rendering, selected historical run, origin evidence, step-stack run, and inspector run synchronously while retaining the passive `INPUT_CONTEXT_CHANGED` reducer normalization effect.
- Added unit and component regression coverage for the pre-effect render and verified valid compare behavior through the complete UI suite and compare browser scenario.
- Marked R4-WR-01 fixed with commit `5fd6b79` and confirming test commands; disposition `open:` is now `0` in `26-REVIEW-DISPOSITION.md`.

## Task Commits

1. **Task 1 RED: Add context-gated compare regression tests** - `84165ab` (test)
2. **Task 1 GREEN: Gate compare evidence by input context** - `5fd6b79` (fix)
3. **Review disposition: Close R4-WR-01** - `16b22e6` (docs)

**Plan metadata:** summary commit follows this write.

## TDD Gate Compliance

- **RED:** `84165ab` added the selector and intervening-render regression tests. The focused TAP-flat run failed intentionally on the missing `investigationForContext` export; the classifier returned `RED_EVIDENCE_OK`, with the target test discovered and 24 existing tests passing.
- **GREEN:** `5fd6b79` implemented the pure selector and synchronous `WorkflowView` gate. Focused tests passed with 2 files and 26 tests.
- **REFACTOR:** None required.

## Verification

- `npm run test --workspace=src/ui -- compareInvestigation CompareView` — PASS, 2 files / 26 tests.
- `npm run test --workspace=src/ui` — PASS, 47 files / 226 tests.
- `npm run e2e --workspace=src/ui -- compare` — PASS, 1 test.
- `npm run lint` — PASS, TypeScript and oxlint.
- `make test` — PASS, all Go packages and 47 UI test files / 226 tests.

## Deviations from Plan

None - plan executed exactly as written.

## Issues Encountered

- The initial RED evidence capture used Vitest's nested TAP reporter, which the evidence classifier rejected as malformed. The same failing target was rerun with the supported `tap-flat` reporter; the resulting record passed `RED_EVIDENCE_OK`. No production work proceeded before valid RED evidence.

## Known Stubs

None.

## User Setup Required

None - no external service configuration required.

## Next Phase Readiness

R4-WR-01 is closed and Phase 26's automated verification commands are green. The remaining previously documented human item is the packaged/native Tauri walkthrough; no code blocker remains for phase verification and transition to Phase 27 planning.

## Self-Check: PASSED

- Selector, WorkflowView, and regression test changes exist.
- RED commit `84165ab`, GREEN commit `5fd6b79`, and disposition commit `16b22e6` are ancestors of `HEAD`.
- Baseline `src/backend/duckdb/sqlstep.go`, `.planning/.gsd-allow-shrink`, `.planning/state.json`, `.planning/tmp/`, and Playwright output were not staged.
- All required verification commands passed.

---
*Phase: 26-desktop-compare-view-and-investigation-loop*
*Completed: 2026-12-18*
