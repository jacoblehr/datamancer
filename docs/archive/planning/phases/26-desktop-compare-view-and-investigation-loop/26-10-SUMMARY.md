---
phase: 26-desktop-compare-view-and-investigation-loop
plan: 10
subsystem: ui
tags: [react, typescript, compare, findings, normalization, vitest, playwright]
requires:
  - phase: 26-desktop-compare-view-and-investigation-loop
    provides: persisted compare findings, source-row drawer, and rerun investigation loop
provides:
  - idempotent snake_case findings normalization at workflowApi.findings
  - fieldResult-driven Different/Tolerated rendering and source-row lookup
  - fixture-backed source evidence regression coverage
 affects: [desktop-compare-view, investigation-loop, VIEW-03, VIEW-04, VIEW-05]
actuals:
  tokens: 4762
  tasks: 2
  commits: 5
tech-stack:
  added: []
  patterns:
    - normalize backend wire metadata once at the workflow API boundary
    - preserve complete finding rows and prefer existing camelCase values
key-files:
  created: []
  modified:
    - src/ui/src/api/workflow.ts
    - src/ui/src/api/__tests__/compareFindings.test.ts
    - src/ui/src/types/index.ts
    - src/ui/src/views/workflow/compareFindings.ts
    - src/ui/src/views/workflow/CompareView.tsx
    - src/ui/src/views/workflow/CompareView.test.tsx
    - src/ui/e2e/compare.spec.ts
key-decisions:
  - "Keep the backend findings contract in snake_case and normalize only at workflowApi.findings."
  - "Drive finding cell state from fieldResult, including tolerated rows whose category remains value_discrepancy."
requirements-completed: [VIEW-03, VIEW-04, VIEW-05]
coverage:
  - id: D1
    description: "Backend snake_case findings rows are normalized into the camelCase FindingRow metadata consumed by the compare UI without losing key or unrelated columns."
    requirement: VIEW-03
    verification:
      - kind: unit
        ref: "src/ui/src/api/__tests__/compareFindings.test.ts#normalizes the backend findings wire shape without losing row data"
        status: pass
      - kind: unit
        ref: "npm run test --workspace=src/ui"
        status: pass
    human_judgment: false
  - id: D2
    description: "Compare findings use normalized fieldResult and side-qualified IDs for Different/Tolerated styling, duplicate metadata, rerun status, and source-row requests."
    requirement: VIEW-03
    verification:
      - kind: unit
        ref: "src/ui/src/views/workflow/CompareView.test.tsx#derives Different and Tolerated styling from normalized fieldResult metadata"
        status: pass
      - kind: e2e
        ref: "npm run e2e --workspace=src/ui -- compare"
        status: pass
    human_judgment: false
  - id: D3
    description: "The real compare fixture opens source rows containing recorded CSV values, shows Different, and does not render the source-row load error while preserving correction, rerun, and history behavior."
    requirement: VIEW-04
    verification:
      - kind: e2e
        ref: "src/ui/e2e/compare.spec.ts#compare investigation: open finding, correct mapping, rerun, and observe cleared"
        status: pass
      - kind: other
        ref: "make test"
        status: pass
    human_judgment: false
---

# Phase 26 Plan 10: Findings wire-format normalization summary

**Real backend findings now cross one workflow API boundary into a complete camelCase FindingRow contract, restoring source evidence and truthful field-state rendering.**

## Performance

- **Duration:** approximately 12 min
- **Started:** 2026-12-18T12:46:00Z
- **Completed:** 2026-12-18T12:59:00Z
- **Tasks:** 2
- **Files modified:** 7

## Accomplishments

- Added an idempotent adapter inside `workflowApi.findings` that copies every row, maps `field_result`, `row_count`, side-qualified row IDs, raw keys, and types only when camelCase values are absent, and safely handles empty backend pages.
- Updated compare metadata exclusion and types so normalized raw-key/type fields cannot contaminate exact-key behavior; CompareView now derives Different/Tolerated styling and visible state badges from `fieldResult`.
- Strengthened API, component, and Playwright coverage against the actual backend wire shape. The browser test proves `12500` and `150.00` appear in the source drawer, Different is visible, the source-row error is absent, and existing cleared/unrelated/history assertions remain green.

## Task Commits

1. **Task 1 RED: Add failing findings normalization regressions** - `68d0acc` (test)
2. **Task 1 GREEN: Normalize findings metadata at workflow boundary** - `ddfa039` (fix)
3. **Task 1 bug fix: Handle empty findings pages** - `600c411` (fix)
4. **Task 2: Prove fixture source values in compare drawer** - `e396988` (test)
5. **Test lint cleanup** - `b573bd8` (test)

**Plan metadata:** pending summary/state metadata commit.

## TDD Gate Compliance

- **RED:** `68d0acc` contains the API and component tests before production normalization. The focused TAP-flat run exited 1 with the target API assertion failing because camelCase metadata was absent; the component assertion also failed because the field-state helper was not yet available. Evidence is stored under ignored `.gsd/tdd-evidence/26-10/`.
- **GREEN:** `ddfa039` made the focused suite pass with 2 files and 23 tests.
- **REFACTOR:** No separate refactor was needed.

## Verification

- `npm run test --workspace=src/ui -- compareFindings CompareView` — PASS, 2 files / 23 tests.
- `npm run test --workspace=src/ui` — PASS, 47 files / 229 tests.
- `npm run lint` — PASS, TypeScript and oxlint.
- `npm run e2e --workspace=src/ui -- compare` — PASS, 1 test.
- `make test` — PASS, all Go packages and 47 UI test files / 229 tests.

## Deviations from Plan

### Auto-fixed Issues

**1. [Rule 1 - Bug] Normalize empty findings pages safely**
- **Found during:** Task 2 Playwright verification
- **Issue:** The backend serializes a zero-row findings page with a null `rows` slice; calling `.map` at the API boundary caused the UI to show the generic findings-load error after a corrected rerun.
- **Fix:** Treat a missing/null page row list as an empty list before mapping.
- **Files modified:** `src/ui/src/api/workflow.ts`
- **Verification:** Focused UI tests, compare Playwright scenario, full UI suite, lint, and `make test` all passed.
- **Committed in:** `600c411`

**Total deviations:** 1 auto-fixed (Rule 1 bug)
**Impact on plan:** Required for the existing cleared-rerun behavior; no backend or contract changes.

## Issues Encountered

- The supplied `gsd_run` command was not on PATH in this executor environment, so the RED evidence classifier command could not be invoked. The complete TAP-flat failing output and semantic evidence record were captured at `.gsd/tdd-evidence/26-10/red-task1.{txt,json}`; all required project verification commands were run and passed.

## Known Stubs

None.

## User Setup Required

None - no external service configuration required.

## Next Phase Readiness

CR-01 is closed without backend changes. VIEW-03, VIEW-04, and VIEW-05 evidence is valid against real snake_case findings responses; the compare fixture source drawer and rerun loop are green.

## Self-Check: PASSED

- All seven changed UI files exist.
- RED and GREEN commits, plus the empty-page fix and e2e regression commits, are ancestors of HEAD.
- Baseline `src/backend/duckdb/sqlstep.go`, `.planning/.gsd-allow-shrink`, `.planning/state.json`, `.planning/tmp/`, and Playwright output were not staged.

---
*Phase: 26-desktop-compare-view-and-investigation-loop*
*Completed: 2026-12-18*
