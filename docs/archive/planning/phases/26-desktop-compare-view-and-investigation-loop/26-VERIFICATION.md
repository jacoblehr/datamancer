---
phase: 26-desktop-compare-view-and-investigation-loop
verified: 2026-12-18T13:44:00Z
status: human_needed
score: 26/26 must-haves verified
covered_files:
  - .planning/phases/26-desktop-compare-view-and-investigation-loop/26-01-PLAN.md
  - .planning/phases/26-desktop-compare-view-and-investigation-loop/26-01-SUMMARY.md
  - .planning/phases/26-desktop-compare-view-and-investigation-loop/26-02-PLAN.md
  - .planning/phases/26-desktop-compare-view-and-investigation-loop/26-02-SUMMARY.md
  - .planning/phases/26-desktop-compare-view-and-investigation-loop/26-03-PLAN.md
  - .planning/phases/26-desktop-compare-view-and-investigation-loop/26-03-SUMMARY.md
  - .planning/phases/26-desktop-compare-view-and-investigation-loop/26-04-PLAN.md
  - .planning/phases/26-desktop-compare-view-and-investigation-loop/26-04-SUMMARY.md
  - .planning/phases/26-desktop-compare-view-and-investigation-loop/26-05-PLAN.md
  - .planning/phases/26-desktop-compare-view-and-investigation-loop/26-05-SUMMARY.md
  - .planning/phases/26-desktop-compare-view-and-investigation-loop/26-06-PLAN.md
  - .planning/phases/26-desktop-compare-view-and-investigation-loop/26-06-SUMMARY.md
  - .planning/phases/26-desktop-compare-view-and-investigation-loop/26-07-PLAN.md
  - .planning/phases/26-desktop-compare-view-and-investigation-loop/26-07-SUMMARY.md
  - .planning/phases/26-desktop-compare-view-and-investigation-loop/26-08-PLAN.md
  - .planning/phases/26-desktop-compare-view-and-investigation-loop/26-08-SUMMARY.md
  - .planning/phases/26-desktop-compare-view-and-investigation-loop/26-09-PLAN.md
  - .planning/phases/26-desktop-compare-view-and-investigation-loop/26-09-SUMMARY.md
  - .planning/phases/26-desktop-compare-view-and-investigation-loop/26-10-PLAN.md
  - .planning/phases/26-desktop-compare-view-and-investigation-loop/26-10-SUMMARY.md
  - src/backend/catalog/compare_validate_test.go
  - src/backend/catalog/validate.go
  - src/backend/duckdb/snapshot.go
  - src/backend/duckdb/snapshot_bounds_test.go
  - src/backend/duckdb/snapshot_test.go
  - src/backend/server/handlers.go
  - src/backend/server/handlers_findings.go
  - src/backend/server/handlers_source_rows_test.go
  - src/ui/e2e/compare.spec.ts
  - src/ui/src/api/__tests__/compareFindings.test.ts
  - src/ui/src/api/workflow.ts
  - src/ui/src/components/RunHistory.tsx
  - src/ui/src/components/StepStack.tsx
  - src/ui/src/components/useRunHistory.ts
  - src/ui/src/types/index.ts
  - src/ui/src/views/TransformView.tsx
  - src/ui/src/views/WorkflowView.tsx
  - src/ui/src/views/transform/CompareOptions.test.tsx
  - src/ui/src/views/transform/CompareOptions.tsx
  - src/ui/src/views/workflow/CompareEntryPoints.test.tsx
  - src/ui/src/views/workflow/CompareView.test.tsx
  - src/ui/src/views/workflow/CompareView.tsx
  - src/ui/src/views/workflow/RunBar.tsx
  - src/ui/src/views/workflow/RunsPanel.tsx
  - src/ui/src/views/workflow/WorkflowInspector.tsx
  - src/ui/src/views/workflow/compareFindings.ts
  - src/ui/src/views/workflow/compareInvestigation.test.ts
  - src/ui/src/views/workflow/compareInvestigation.ts
  - src/ui/src/views/workflow/runInputs.ts
  - src/ui/src/views/workflow/useCompareInvestigation.ts
  - src/ui/src/views/workflow/useWorkflowRun.test.ts
  - src/ui/src/views/workflow/useWorkflowRun.ts
  - src/ui/src/views/workflow/workbenchModes.ts
covered_digest: "v4:sha256:04b90768163ac74453226c5ba9fae96bded64dd9de5eef8acbb6524c1f51ea99"
behavior_unverified: 0
overrides_applied: 0
re_verification:
  previous_status: gaps_found
  previous_score: 26/26
  gaps_closed:
    - "Plan 26-10 CompareView component regression now asserts normalized snake_case row IDs drive sourceRows requests and recorded source values are preserved."
    - "All prior automated phase checks remain green after commit cbe427e."
  gaps_remaining: []
advisory: []
decision_coverage:
  honored: 20
  total: 20
  not_honored: []
human_verification:
  - test: "Launch the packaged/native Tauri shell and perform the flagship legacy/replacement compare walkthrough: configure inputs, run, open the balance finding, edit the mapping, rerun, observe Cleared, and select the earlier run."
    expected: "The corrected result appears only after persisted findings exist, Cleared is shown for the originating finding, and the earlier run remains unchanged and readable."
    why_human: "Playwright covers the web UI and sidecar, not the packaged/native Tauri shell."
---

# Phase 26: Desktop Compare View and Investigation Loop Verification Report

**Phase Goal:** Desktop users can configure a comparison and move from a bounded visual discrepancy to source evidence, a recipe correction, and a fresh result.

**Verified:** 2026-12-18T13:44:00Z  
**Status:** human_needed  
**Re-verification:** Yes — after commit `cbe427e`

## Goal Achievement

### Observable Truths

| # | Truth | Status | Evidence |
|---|---|---|---|
| 1 | Users can configure inputs, keys, field mappings, normalization, expressions, and tolerances without YAML. | ✓ VERIFIED | `CompareOptions` is integrated into `TransformView`; focused editor tests and the full UI suite pass, with lossless preservation of unrendered params. |
| 2 | Users can view summary counts, filter findings by category/field/complete key, page at 100, and see highlighted side-by-side differences. | ✓ VERIFIED | `CompareView` uses persisted summaries/findings, exact-key filters, fixed page size 100, and request ownership; `make test` and compare e2e pass. |
| 3 | Users can open a finding and see original expected/actual source rows from the selected run. | ✓ VERIFIED | Provenance-scoped Go handlers and bounded snapshot lookup pass focused tests; the component regression now asserts `expected_row_ids`/`actual_row_ids` drive `sourceRows`, and e2e shows recorded values `12500` and `150.00`. |
| 4 | Users can edit a mapping/step, run a fresh comparison, see exact originating-finding status, and retain earlier runs unchanged. | ✓ VERIFIED | Reducer transitions, direct `previousRunId` gating, save-and-run CTA, async ownership, `Cleared` flow, unrelated-rerun regression, and historical read-only flow are implemented and tested. |
| 5 | Required entry points and truthful empty/loading/error states are available. | ✓ VERIFIED | Step-stack, run-bar, runs-inspector, bounded history, first/unmatched states, and accessible status/alert states are wired and covered. |
| 6 | Real backend snake_case finding metadata is normalized once and drives source IDs and Different/Tolerated semantics. | ✓ VERIFIED | `workflowApi.findings` maps the backend wire shape idempotently; API/component tests and the real fixture e2e pass. |
| 7 | Reserved camelCase adapter names cannot collide with UI metadata. | ✓ VERIFIED | Compare validation rejects reserved adapter names and the backend/UI suites pass. |

**Score:** 26/26 must-haves verified.

## Required Artifacts

All plan-declared artifacts pass existence, substantive-content, and wiring checks. The previously missing `sourceRows` component regression is present in `src/ui/src/views/workflow/CompareView.test.tsx` (lines 135–151).

| Artifact | Status | Evidence |
|---|---|---|
| Backend source-row handlers and snapshot lookup | ✓ VERIFIED | `handlers_findings.go`, `handlers.go`, and `snapshot.go`; focused Go tests pass. |
| Typed workflow findings/source-row API | ✓ VERIFIED | `src/ui/src/api/workflow.ts` and type contracts; normalization and serialization tests pass. |
| Compare editor | ✓ VERIFIED | `CompareOptions.tsx`, `TransformView.tsx`, and focused editor tests. |
| Compare workbench and helpers | ✓ VERIFIED | `CompareView.tsx`, `compareFindings.ts`, reducer/hook modules, and focused tests. |
| Entry points/history | ✓ VERIFIED | Step stack, run bar, runs inspector, bounded history, and entry-point tests. |
| Fixture walkthrough | ✓ VERIFIED | `src/ui/e2e/compare.spec.ts`; one compare scenario passes. |
| Component regression | ✓ VERIFIED | `CompareView.test.tsx` calls `workflowApi.sourceRows` with normalized side-qualified IDs and checks returned values. |

## Key Link Verification

| From | To | Status | Evidence |
|---|---|---|---|
| Source-row handler | Snapshot lookup | ✓ WIRED | `handleGetSourceRows` resolves run provenance and calls bounded ordinal lookup. |
| Workflow API | Findings/source-row endpoints | ✓ WIRED | `workflowApi.findings` and `sourceRows` call encoded run/step endpoints. |
| WorkflowView | CompareView | ✓ WIRED | Context-valid reducer projection supplies selected run, step, and origin props. |
| CompareView | compareFindings | ✓ WIRED | Exact keys, alignment, deltas, and rerun status helpers are imported and used. |
| Compare CTA | Save/run lifecycle | ✓ WIRED | `onRunComparison` uses the existing guarded full-run path. |
| Run history | WorkflowView | ✓ WIRED | Historical selection passes the exact selected run and step read-only. |

## Data-Flow Trace (Level 4)

| Artifact | Data variable | Source | Status |
|---|---|---|---|
| Findings summary/page | `run.compareSummaries` and findings query | Persisted run records and DuckDB findings snapshot | ✓ FLOWING |
| Source evidence | Side-qualified row IDs → source-row endpoint → Parquet snapshots | Selected run provenance | ✓ FLOWING |
| Compare editor | Step params and entered controls | Saved workflow recipe | ✓ FLOWING |
| Compare history | Run history API → selected `Run` | Persisted run records | ✓ FLOWING |

## Behavioral Spot-Checks

| Behavior | Command | Result | Status |
|---|---|---|---|
| Focused component regression | `npm run test --workspace=src/ui -- CompareView` | 1 file, 20 tests passed | ✓ PASS |
| Focused source-row backend tests | `go test ./src/backend/server ./src/backend/duckdb -run 'Test.*(SourceRows|Snapshot)' -count=1` | Passed | ✓ PASS |
| UI lint/type checks | `npm run lint` | Passed | ✓ PASS |
| Full backend and UI tests | `make test` | All Go packages; Vitest 47 files, 230 tests passed | ✓ PASS |
| Real compare investigation | `npm run e2e --workspace=src/ui -- compare` | 1 passed; source values, Different, Cleared, unrelated rerun, and history assertions pass | ✓ PASS |

## Requirements Coverage

| Requirement | Source plans | Status | Evidence |
|---|---|---|---|
| VIEW-01 | 26-02 | ✓ SATISFIED | CompareOptions tests, full UI suite, build/lint evidence, and lossless save implementation. |
| VIEW-02 | 26-01, 26-03, 26-04, 26-05, 26-07, 26-08, 26-09, 26-10 | ✓ SATISFIED | Findings/filter/paging implementation, request ownership, context gate, full suite, and e2e. |
| VIEW-03 | 26-01, 26-03, 26-10 | ✓ SATISFIED | Normalized real wire shape, Different/Tolerated tests, and e2e. |
| VIEW-04 | 26-01, 26-10 | ✓ SATISFIED | Provenance-backed Go tests, component sourceRows regression, and fixture e2e. |
| VIEW-05 | 26-03 through 26-10 | ✓ SATISFIED | Reducer, direct-origin gating, CTA, historical selection, and e2e. |

`REQUIREMENTS.md` still contains stale `[ ]` / `Gaps Found` markers for VIEW-01; implementation evidence satisfies the requirement, but the requirements document was not modified during verification.

## Decision Coverage

`check.decision-coverage-verify`: 20/20 CONTEXT decisions honored.

## Test Quality Audit

| Test File | Linked Requirement | Active | Skipped | Circular | Assertion Level | Verdict |
|---|---|---:|---:|---:|---|---|
| `CompareOptions.test.tsx` | VIEW-01 | 5 | 0 | 0 | Behavioral/value | PASS |
| `CompareView.test.tsx` | VIEW-02/03/04/05 | 20 | 0 | 0 | Behavioral/value | PASS |
| `CompareEntryPoints.test.tsx` | VIEW-02/05 | active | 0 | 0 | Behavioral/value | PASS |
| `compareInvestigation.test.ts` | VIEW-02/05 | active | 0 | 0 | Behavioral transition/value | PASS |
| `useWorkflowRun.test.ts` | VIEW-02/05 | active | 0 | 0 | Behavioral transition | PASS |
| `compareFindings.test.ts` | VIEW-02/03/04 | active | 0 | 0 | Value-level wire normalization | PASS |
| `compare.spec.ts` | VIEW-02/03/04/05 | 1 | 0 | 0 | Behavioral/value | PASS |
| Backend source-row/catalog tests | VIEW-03/04 | active | 0 | 0 | Integration/value | PASS |

Disabled requirement tests: 0. Circular patterns detected: 0. Test-quality blockers: 0.

## Anti-Patterns Found

None. No unreferenced `TBD`, `FIXME`, or `XXX` markers were found. Placeholder text in form inputs is normal UI affordance, not an implementation stub.

## Human Verification Required

### 1. Packaged/native Tauri walkthrough

**Test:** Launch the packaged/native Tauri shell and perform the flagship legacy/replacement compare walkthrough: configure inputs, run, open the balance finding, edit the mapping, rerun, observe `Cleared`, and select the earlier run.

**Expected:** The corrected result appears only after persisted findings exist, `Cleared` is shown for the originating finding, and the earlier run remains unchanged and readable.

**Why human:** Playwright covers the web UI and sidecar, not the packaged/native Tauri shell.

## Gaps Summary

No automated gaps remain. The phase is awaiting the native packaged-shell walkthrough; status is `human_needed` rather than `passed` until that user-facing verification is completed.

---

_Verified: 2026-12-18T13:44:00Z_  
_Verifier: Claude (gsd-verifier)_
