---
phase: 26-desktop-compare-view-and-investigation-loop
plan: 07
subsystem: ui
tags: [react, typescript, compare, findings, rerun, playwright, vitest]
requires:
  - phase: 26-desktop-compare-view-and-investigation-loop
    provides: persisted compare workbench, immutable history, origin-aware rerun status, and save/run lifecycle
provides:
  - functional CompareView save-and-run CTA
  - terminal-run selection for matched and unmatched successful results
  - request ownership for findings and source-detail loads
  - input-context ownership for run and binding busy cleanup
affects: [desktop-compare-view, investigation-loop, VIEW-02, VIEW-05]
actuals:
  tokens: 2260
  tasks: 2
  commits: 4
tech-stack:
  added: []
  patterns:
    - monotonically increasing request generations gate asynchronous UI commits
    - input-context tokens gate obsolete run and binding cleanup
key-files:
  created:
    - src/ui/src/views/workflow/useWorkflowRun.test.ts
  modified:
    - src/ui/src/views/WorkflowView.tsx
    - src/ui/src/views/workflow/CompareView.tsx
    - src/ui/src/views/workflow/CompareView.test.tsx
    - src/ui/src/views/workflow/useWorkflowRun.ts
    - src/ui/e2e/compare.spec.ts
    - .planning/phases/26-desktop-compare-view-and-investigation-loop/26-REVIEW-DISPOSITION.md
key-decisions:
  - "Every successful terminal run becomes the selected compare context, including runs without a persisted compare summary; CompareView owns the truthful unmatched state."
  - "The compare CTA reuses WorkflowView's existing guarded handleRun path, so unsaved navigation still enters UnsavedChangesNotice and historical runs remain read-only."
  - "Origin state is retained across the active rerun long enough to render Cleared, while manual historical selection clears stale origin context."
requirements-completed: [VIEW-02, VIEW-05]
coverage:
  - id: D1
    description: "CompareView runs a saved full rerun through the existing lifecycle and selects the new successful result, including an unmatched result."
    requirement: VIEW-05
    verification:
      - kind: e2e
        ref: "src/ui/e2e/compare.spec.ts#compare investigation: open finding, correct mapping, rerun, and observe cleared"
        status: pass
      - kind: unit
        ref: "npm run test --workspace=src/ui -- CompareView CompareEntryPoints"
        status: pass
    human_judgment: false
  - id: D2
    description: "Findings and source-detail responses cannot overwrite newer run, filter, page, or selected-finding state."
    requirement: VIEW-02
    verification:
      - kind: unit
        ref: "src/ui/src/views/workflow/CompareView.test.tsx#CompareView request ownership"
        status: pass
      - kind: unit
        ref: "npm run test --workspace=src/ui -- CompareView useWorkflowRun"
        status: pass
    human_judgment: false
  - id: D3
    description: "Obsolete run and binding completions cannot release busy controls owned by a newer input context."
    requirement: VIEW-05
    verification:
      - kind: unit
        ref: "src/ui/src/views/workflow/useWorkflowRun.test.ts#useWorkflowRun context ownership"
        status: pass
      - kind: other
        ref: "npm run test --workspace=src/ui"
        status: pass
    human_judgment: false

commits: 4
plan_head_before: 5edb42afa14c4e1a1260c7e99101f4eefee497f6
plan_head_after: 342e79e
duration: 6 min
completed: 2026-12-17
status: complete
---

# Phase 26 Plan 07: Compare rerun lifecycle and async ownership summary

**The desktop compare workbench now runs corrected immutable comparisons from its primary CTA, selects every successful terminal result including unmatched runs, and rejects obsolete asynchronous updates.**

## Performance

- **Duration:** 6 min
- **Started:** 2026-12-17T23:45:00Z
- **Completed:** 2026-12-17T23:51:09Z
- **Tasks:** 2
- **Files modified:** 7

## Accomplishments

- Wired `Run comparison` through WorkflowView's existing save guard and `useWorkflowRun` full-run lifecycle; the CTA is disabled during active run or binding work.
- Changed successful terminal selection to include unmatched compare runs while preserving immutable historical selection and the originating finding's Cleared status during a rerun.
- Added generation ownership to findings/detail requests and context-token ownership to run/binding cleanup.
- Updated the real compare browser flow to initiate the correction from the CompareView CTA and verify Cleared plus immutable prior-run evidence.
- Closed R2-WR-01 through R2-WR-04 in `26-REVIEW-DISPOSITION.md` with confirming commits and tests.

## Task Commits

Each task was committed atomically:

1. **Task 1: Wire CompareView through the immutable save-and-run loop and replace every terminal compare selection** - `44225ec` (feat), `3563dbd` (fix)
2. **Task 2: Guard compare requests and busy-state cleanup against obsolete contexts** - `d2b211b` (fix)

**Review disposition:** `342e79e` (docs: close round-two compare review findings)

## Verification

- `npm run test --workspace=src/ui -- CompareView CompareEntryPoints` — PASS, 2 files / 19 tests.
- `npm run e2e --workspace=src/ui -- compare` — PASS, 1 test.
- `npm run test --workspace=src/ui -- CompareView useWorkflowRun` — PASS, 2 files / 17 tests.
- `npm run test --workspace=src/ui` — PASS, 46 files / 216 tests.
- `npm run lint` — PASS.
- `make test` — PASS, all Go packages and 46 UI test files / 216 tests.
- `go test ./src/backend/server ./src/backend/duckdb -run 'Test.*(SourceRows|Snapshot)' -count=1` — PASS.

## TDD Gate Compliance

- Added focused request and context ownership regression coverage for the second task.
- GREEN verification passed for the focused ownership tests and full UI suite. The repository config does not enable phase-wide `workflow.tdd_mode`; no separate RED/REFACTOR gate commits were required by the active configuration.

## Deviations from Plan

### Auto-fixed Issues

**1. [Rule 1 - Bug] Retained the originating finding during the active rerun**
- **Found during:** Task 1 tracer e2e verification
- **Issue:** Clearing origin state immediately when selecting the new terminal run prevented the required `Cleared` status from rendering.
- **Fix:** Preserve origin state for the rerun relationship; existing manual historical selection still clears stale origin state.
- **Files modified:** `src/ui/src/views/WorkflowView.tsx`
- **Verification:** `npm run e2e --workspace=src/ui -- compare` passed.
- **Committed in:** `3563dbd`

**Total deviations:** 1 auto-fixed (1 Rule 1 bug).
**Impact on plan:** Required to preserve D-19's exact originating-finding status while also selecting the new terminal run; no architecture or scope change.

## Issues Encountered

The first tracer e2e run exposed that clearing origin state on terminal selection removed the expected `Cleared` label. The origin is now cleared on manual context selection, while active reruns retain it for exact-key status evaluation.

## User Setup Required

None - no external service configuration required.

## Next Phase Readiness

All Phase 26 round-2 review findings are closed. VIEW-02 and VIEW-05 automated coverage passes, including the corrected compare browser flow and immutable historical evidence. The packaged/native Tauri walkthrough remains the phase-level human verification item from `26-VERIFICATION.md`.

## Self-Check: PASSED

- Summary exists and commits `44225ec`, `3563dbd`, `d2b211b`, `342e79e`, and `8303eed` are ancestors of `HEAD`.
- `26-07-SUMMARY.md` written at the required phase path.
- Commits `44225ec`, `3563dbd`, `d2b211b`, and `342e79e` are ancestors of `HEAD`.
- All plan verification commands and the phase-level lint, Go backend checks, and `make test` passed.
- Baseline `src/backend/duckdb/sqlstep.go`, `.planning/.gsd-allow-shrink`, `.planning/state.json`, `.planning/tmp/`, and Playwright output were not staged.

---
*Phase: 26-desktop-compare-view-and-investigation-loop*
*Completed: 2026-12-17*
