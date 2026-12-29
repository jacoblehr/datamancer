---
phase: 26-desktop-compare-view-and-investigation-loop
plan: 08
subsystem: ui
tags: [react, typescript, reducer, compare, findings, rerun, playwright, vitest]
requires:
  - phase: 26-desktop-compare-view-and-investigation-loop
    provides: compare workbench, immutable run history, guarded save-and-run lifecycle, and async ownership protections
provides:
  - reducer-owned compare investigation state and transitions
  - direct-origin-only rerun status eligibility
  - historical step and input-context invalidation regressions
  - closed R3-WR-01 and R3-WR-02 review findings
affects: [desktop-compare-view, investigation-loop, VIEW-02, VIEW-05]
actuals:
  tokens: 5776
  tasks: 2
  commits: 5
tech-stack:
  added: []
  patterns:
    - pure React-free reducer owns selected run, step, origin, input context, and pending rerun state
    - terminal-run transitions retain origin only for a matching previousRunId marker
    - historical and input-context transitions fail closed before rendering stale evidence
key-files:
  created:
    - src/ui/src/views/workflow/compareInvestigation.ts
    - src/ui/src/views/workflow/useCompareInvestigation.ts
    - src/ui/src/views/workflow/compareInvestigation.test.ts
  modified:
    - src/ui/src/views/WorkflowView.tsx
    - src/ui/src/views/workflow/CompareView.tsx
    - src/ui/src/views/workflow/CompareView.test.tsx
    - src/ui/src/views/workflow/useWorkflowRun.ts
    - src/ui/e2e/compare.spec.ts
    - .planning/phases/26-desktop-compare-view-and-investigation-loop/26-REVIEW-DISPOSITION.md
key-decisions:
  - "One reducer is the sole owner of compare selection, origin, pending rerun, step, and input-context transitions; WorkflowView no longer carries parallel ad hoc state for these fields."
  - "Terminal runs, including failed and unmatched results, are selected by the investigation owner, while origin status remains eligible only for succeeded persisted runs whose previousRunId equals the originating run ID."
  - "Opening findings for the already-selected run preserves a pending direct rerun origin; selecting a different historical run clears it."
requirements-completed: [VIEW-02, VIEW-05]
coverage:
  - id: D1
    description: "Compare investigation state is consolidated behind a pure reducer and thin hook with explicit terminal, historical, step, input-context, and rerun transitions."
    requirement: VIEW-02
    verification:
      - kind: unit
        ref: "src/ui/src/views/workflow/compareInvestigation.test.ts"
        status: pass
      - kind: unit
        ref: "npm run test --workspace=src/ui -- compareInvestigation CompareView"
        status: pass
    human_judgment: false
  - id: D2
    description: "Originating-finding status is fail-closed to the direct CTA rerun and cannot leak across unrelated runs, steps, or input contexts."
    requirement: VIEW-05
    verification:
      - kind: unit
        ref: "src/ui/src/views/workflow/compareInvestigation.test.ts#originStatusApplies"
        status: pass
      - kind: e2e
        ref: "src/ui/e2e/compare.spec.ts#compare investigation: open finding, correct mapping, rerun, and observe cleared"
        status: pass
    human_judgment: false
  - id: D3
    description: "Historical compare selection remains read-only and survives step navigation while input changes invalidate stale evidence."
    requirement: VIEW-05
    verification:
      - kind: e2e
        ref: "src/ui/e2e/compare.spec.ts#historical run remains selected after compare step navigation"
        status: pass
      - kind: other
        ref: "npm run test --workspace=src/ui"
        status: pass
    human_judgment: false
metrics:
  duration: 13 min
  started: 2026-12-18T10:58:00Z
  completed: 2026-12-18
status: complete
commits: 5
plan_head_before: ac36705c421a8e2e23f172366784d7a3f39cf014
plan_head_after: c4c9765
---

# Phase 26 Plan 08: Consolidated compare investigation state summary

**Reducer-backed compare investigation state prevents stale originating status and historical evidence from crossing runs, steps, or input contexts.**

## Performance

- **Duration:** approximately 13 min
- **Started:** 2026-12-18T10:58:00Z
- **Completed:** 2026-12-18
- **Tasks:** 2
- **Files modified:** 9

## Accomplishments

- Added a pure reducer and thin React hook for selected compare run/step, originating finding identity, input context, and pending rerun state.
- Wired terminal, historical, step, input-context, and rerun events through the single owner while preserving `useWorkflowRun` context/request guards.
- Added direct `previousRunId` plus succeeded/persisted-evidence gating for originating status and fail-closed tests for failed/unmatched results.
- Added browser coverage proving unrelated global reruns do not show stale `Cleared`/`Still present`/`Changed` labels and historical step navigation keeps the prior run selected.
- Updated the phase disposition: R3-WR-01 and R3-WR-02 are fixed and `open: 0`.

## Task Commits

1. **Task 1: Build and wire the single reducer-backed investigation path** - `c1842b5`, `7e5556a` (feat/fix)
2. **Task 2: Prove unrelated reruns and historical step navigation cannot leak context** - `fa9c6fc`, `7151ac8` (test/fix)

**Review disposition:** `c4c9765` (docs: close round-three compare review findings)

## Verification

- `npm run test --workspace=src/ui -- compareInvestigation CompareView` — PASS, 2 files / 24 tests.
- `npm run e2e --workspace=src/ui -- compare` — PASS, 1 test.
- `npm run test --workspace=src/ui` — PASS, 47 files / 224 tests.
- `npm run lint` — PASS, TypeScript and oxlint.
- `make test` — PASS, all Go packages and 47 UI test files / 224 tests.
- `go test ./src/backend/server ./src/backend/duckdb -run 'Test.*(SourceRows|Snapshot)' -count=1` — PASS.

## TDD Gate Compliance

- RED: `fa9c6fc` added the unrelated-rerun and first-step origin regression coverage; the reducer test failed on the assertion that origin must clear (`1 failed, 6 passed`).
- GREEN: `7151ac8` updated reducer transitions to treat a step change from an unselected context as a change and retain the requested step context; focused tests, full UI tests, and e2e passed.
- REFACTOR: None required.

## Deviations from Plan

### Auto-fixed Issues

**1. [Rule 1 - Bug] Preserved direct rerun origin through same-run findings entry points**
- **Found during:** Task 2 e2e verification
- **Issue:** Treating every `Open findings` callback as historical selection cleared the pending origin before the corrected rerun, so `Cleared` could not render.
- **Fix:** Same-run findings entry points dispatch step selection, while a different run dispatches historical selection and clears stale origin.
- **Files modified:** `src/ui/src/views/WorkflowView.tsx`
- **Verification:** `npm run e2e --workspace=src/ui -- compare` passed.
- **Committed in:** `7151ac8`

**Total deviations:** 1 auto-fixed (1 Rule 1 bug).
**Impact on plan:** Required to preserve D-19 direct-rerun status without weakening D-20 historical immutability.

## Issues Encountered

- The first new CompareView assertion expected the previous-run strip during server rendering, but the prior summary is loaded asynchronously. The assertion was corrected to verify the truthful first-run copy and absence of stale status; all focused tests pass.

## Known Stubs

None. The existing `placeholder="Exact value"` is an input affordance, not a data/UI stub.

## User Setup Required

None - no external service configuration required.

## Next Phase Readiness

R3-WR-01 and R3-WR-02 are closed with automated unit, browser, lint, backend, and full-suite evidence. The remaining Phase 26 verification item is the previously documented packaged/native Tauri walkthrough.

## Self-Check: PASSED

- All created reducer/hook/test files exist.
- Task commits `c1842b5`, `7e5556a`, `fa9c6fc`, `7151ac8`, and disposition commit `c4c9765` are ancestors of `HEAD`.
- The baseline `src/backend/duckdb/sqlstep.go`, `.planning/.gsd-allow-shrink`, `.planning/state.json`, `.planning/tmp/`, and Playwright output were not staged.
- Self-check result: PASSED.

---
*Phase: 26-desktop-compare-view-and-investigation-loop*
*Completed: 2026-12-18*
