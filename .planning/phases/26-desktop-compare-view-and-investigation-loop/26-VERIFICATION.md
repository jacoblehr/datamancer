---
phase: 26-desktop-compare-view-and-investigation-loop
verified: 2026-12-18T11:12:00Z
status: gaps_found
score: 22/23 must-haves verified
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
covered_digest: "v4:sha256:ccb374c2909b2a8bb9ac4551f35c3da6b214a5e47b220d5b93276ab575c946c0"
behavior_unverified: 0
overrides_applied: 0
re_verification:
  previous_status: gaps_found
  previous_score: 21/23
  gaps_closed:
    - "A new successful unmatched run now replaces the selected compare run and reaches the truthful unmatched state."
    - "The Run comparison CTA now uses the guarded save-and-run lifecycle and is disabled while work is active."
    - "Originating-finding status is scoped to the direct rerun through previousRunId and cleared on step/context transitions."
    - "Historical compare selection is retained across step navigation and invalidated on input-context changes."
  gaps_remaining:
    - "Old compare evidence can flash for one render after changing inputs because invalidation is dispatched from a passive effect."
  regressions: []
gaps:
  - truth: "Changing input context must prevent old compare evidence from rendering in the new context."
    status: failed
    reason: "R4-WR-01 is reproducible in the current wiring: useCompareInvestigation dispatches INPUT_CONTEXT_CHANGED from useEffect, so inputContext changes first while selectedCompareRun and mode === compare remain active for one render. WorkflowView can therefore render the previous run's findings against the newly selected inputs before the passive invalidation runs. This directly violates D-20 and the 26-08 must-have that stale evidence cannot render against a different input context; it is goal-blocking rather than an advisory robustness concern."
    artifacts:
      - path: "src/ui/src/views/workflow/useCompareInvestigation.ts"
        issue: "INPUT_CONTEXT_CHANGED is dispatched from a passive useEffect."
      - path: "src/ui/src/views/WorkflowView.tsx"
        issue: "Compare rendering is not gated on investigation.inputContextKey matching the current inputContext."
      - path: "src/ui/src/views/workflow/CompareView.tsx"
        issue: "The component accepts and renders the selected run without an input-context validity guard."
    missing:
      - "Gate compare rendering/evidence on matching input context, or invalidate before paint with an appropriate layout-phase mechanism."
decision_coverage:
  honored: 20
  total: 20
  not_honored: []
---

# Phase 26: Desktop Compare View and Investigation Loop Verification Report

**Phase Goal:** Desktop users can configure a comparison and move from a bounded visual discrepancy to source evidence, a recipe correction, and a fresh result.

**Verified:** 2026-12-18T11:12:00Z  
**Status:** gaps_found  
**Re-verification:** Yes — after gap closure plans 26-07 and 26-08

## Goal Achievement

### Observable Truths

| # | Truth | Status | Evidence |
|---|---|---|---|
| 1 | User can configure inputs, keys, field mappings, and tolerances without YAML. | ✓ VERIFIED | `CompareOptions` is integrated by `TransformView`; focused editor tests, build, and lossless save implementation pass. |
| 2 | User can view summary counts, filter findings by category/field/key, page backend results, and see highlighted differences. | ✓ VERIFIED | `CompareView` uses persisted summaries, exact filters, fixed page size 100, semantic cells, request ownership, and focused tests. |
| 3 | User can open a finding and see original source rows from both inputs. | ✓ VERIFIED | `handleGetSourceRows` resolves run provenance snapshots and `QuerySnapshotOrdinals` hides the reserved ordinal; source-row/snapshot tests pass. |
| 4 | User can edit a mapping or step, rerun, see the originating result, and retain earlier runs unchanged. | ✗ FAILED | The direct rerun, unmatched-run, historical selection, reducer transitions, and unrelated-rerun safeguards pass; however input changes can paint the prior compare result for one render before passive invalidation. D-20 requires stale evidence never render in the new context. |
| 5 | User can reach the workbench from required entry points with truthful empty/loading/error states. | ✓ VERIFIED | Step-stack, run-bar, runs-inspector, and bounded history entry points are wired and covered; unmatched and first-run states are explicit. |

**Score:** 22/23 must-haves verified. The remaining failed must-have is the input-context flash described in R4-WR-01.

### Prior Gaps Closed

The two gaps from the previous report are closed. The new terminal-run path now selects unmatched results and the primary CTA uses the guarded save-and-run lifecycle. The 26-08 reducer also closes the prior R3 direct-origin and historical-selection gaps: `originStatusApplies` requires the direct `previousRunId`, step changes clear origin, historical step navigation preserves the selected run, and input-context transitions clear selected evidence.

### Required Artifacts

| Artifact | Expected | Status | Details |
|---|---|---|---|
| `src/backend/server/handlers_findings.go`, `src/backend/duckdb/snapshot.go` | Bounded run-scoped source evidence | ✓ VERIFIED | Substantive, route-registered, provenance-scoped, reserved ordinal excluded, Go tests pass. |
| `src/ui/src/types/index.ts`, `src/ui/src/api/workflow.ts` | Typed findings/source-row contracts | ✓ VERIFIED | Encoded filters, fixed page size 100, bounded side-qualified IDs. |
| `src/ui/src/views/transform/CompareOptions.tsx` | Lossless compare editor | ✓ VERIFIED | Controls and unrendered-parameter preservation are tested. |
| `src/ui/src/views/workflow/CompareView.tsx`, `compareFindings.ts` | Findings workbench and rerun semantics | ✓ VERIFIED | API calls, exact-key status, bounded paging, detail alignment, and semantic states are wired and tested. |
| `src/ui/src/views/WorkflowView.tsx`, `compareInvestigation.ts`, `useCompareInvestigation.ts` | Reducer-owned selection and rerun lifecycle | ⚠️ PARTIAL | Direct-origin and historical transitions are verified; passive input invalidation leaves the transient R4-WR-01 gap. |
| Entry-point components and history | Reachable, eligible, bounded read-only history | ✓ VERIFIED | `Open findings` gating and 50-entry `Show older runs` behavior are present and tested. |
| `src/ui/e2e/compare.spec.ts` | End-to-end correction flow | ✓ VERIFIED | Real fixture passes, including `Cleared`, unrelated rerun, and historical-run selection assertions. |

### Key Link Verification

| From | To | Via | Status | Details |
|---|---|---|---|---|
| Source-row handler | Snapshot lookup | `handleGetSourceRows` → `QuerySnapshotOrdinals` | ✓ WIRED | Direct production call; focused Go tests pass. |
| UI workflow API | Backend compare endpoints | `workflowApi.findings/sourceRows` | ✓ WIRED | Run/step-scoped requests with encoded filters and bounded IDs. |
| `WorkflowView` | `CompareView` | reducer-derived selected run/step/origin props | ⚠️ PARTIAL | Normal, historical, rerun, and direct-origin paths are wired; input-context render gating is incomplete. |
| `CompareView` | `compareFindings` | exact-key helper/status functions | ✓ WIRED | Production calls `rerunFindingStatus` after persisted evidence. |
| `CompareView` | run lifecycle | `onRunComparison` → guarded `handleRunRef` | ✓ WIRED | CTA is disabled during active run/binding work; e2e passes. |
| `RunHistory` | `WorkflowView` | `onOpenFindings(selectedRun, stepId)` | ✓ WIRED | Exact historical `Run` object is retained read-only. |

### Data-Flow Trace (Level 4)

| Artifact | Data Variable | Source | Produces Real Data | Status |
|---|---|---|---|---|
| Findings summary/page | `run.compareSummaries` and findings API | Persisted run records/backend query | Yes | ✓ FLOWING |
| Source evidence | Finding row IDs → source-row API → run snapshots → DuckDB Parquet | Recorded run provenance | Yes | ✓ FLOWING |
| Compare editor | Original recipe params plus user controls | Workflow store and editor state | Yes | ✓ FLOWING |
| Compare history | Run-history API → selected `Run` | Persisted run history | Yes | ✓ FLOWING |

### Behavioral Spot-Checks

| Behavior | Command | Result | Status |
|---|---|---|---|
| Focused compare regressions | `npm run test --workspace=src/ui -- compareInvestigation CompareView CompareEntryPoints useWorkflowRun` | 4 files, 29 tests passed | ✓ PASS |
| Full workspace tests | `make test` | All Go packages; Vitest 47 files, 224 tests passed | ✓ PASS |
| Browser correction loop | `npm run e2e --workspace=src/ui -- compare` | 1 passed | ✓ PASS |
| UI lint/type checks | `npm run lint` | Passed with no warnings | ✓ PASS |
| Native application build | `make build` | Tauri release binary and Debian bundle built | ✓ PASS |

### Probe Execution

No phase-declared probe was found; not applicable.

### Requirements Coverage

| Requirement | Source Plan(s) | Description | Status | Evidence |
|---|---|---|---|---|
| VIEW-01 | 26-02 | Configure compare inputs, keys, mappings, and tolerances without YAML | ✓ SATISFIED | CompareOptions tests, build, and lossless save implementation. |
| VIEW-02 | 26-01, 26-03, 26-04, 26-05, 26-07, 26-08 | Summary, filters, paging, details, and stable async state | ✓ SATISFIED | Backend/API/UI tests, request-ownership tests, full suite. |
| VIEW-03 | 26-01, 26-03 | Side-by-side findings with highlighted differing cells and backend paging | ✓ SATISFIED | CompareView implementation/tests and passing compare e2e. |
| VIEW-04 | 26-01 | Original run-scoped source rows from both inputs | ✓ SATISFIED | Provenance-scoped endpoint, reserved-column filtering, Go tests. |
| VIEW-05 | 26-03, 26-04, 26-05, 26-06, 26-07, 26-08 | Edit, rerun, exact result status, immutable history | ✗ BLOCKED | The main loop is functional, but R4-WR-01 violates D-20's no-stale-evidence guarantee during input-context changes. |

All requirement IDs declared by the eight PLAN frontmatters are accounted for in `REQUIREMENTS.md`; every Phase 26 requirement ID VIEW-01 through VIEW-05 is represented, with no orphaned Phase 26 requirement IDs.

### Decision Coverage

`check.decision-coverage-verify`: 20/20 CONTEXT decisions honored.

### Test Quality Audit

| Test File | Linked Requirement | Active | Skipped | Circular | Assertion Level | Verdict |
|---|---|---:|---:|---:|---|---|
| `CompareOptions.test.tsx` | VIEW-01 | 4 | 0 | 0 | Behavioral/value | PASS |
| `compareFindings.test.ts` | VIEW-02 | 2 | 0 | 0 | Value | PASS |
| `CompareView.test.tsx` | VIEW-02/03/05 | active | 0 | 0 | Behavioral/value for helpers and rendered states | WARNING: no transient input-context regression |
| `CompareEntryPoints.test.tsx` | VIEW-02/05 | active | 0 | 0 | Behavioral/value | PASS |
| `compareInvestigation.test.ts` | VIEW-02/05 | 7 | 0 | 0 | Behavioral transition/value | PASS for reducer transitions |
| `useWorkflowRun.test.ts` | VIEW-05 | active | 0 | 0 | Behavioral lifecycle seam | PASS |
| `compare.spec.ts` | VIEW-02/03/05 | 1 | 0 | 0 | End-to-end behavioral | PASS for covered flow |
| `handlers_source_rows_test.go` | VIEW-04 | active | 0 | 0 | Value/integration | PASS |

Disabled tests: 0. Circular patterns: 0. Test-quality blockers: 0.

### Anti-Patterns Found

None. The scan found no unreferenced `TBD`, `FIXME`, or `XXX` markers, disabled requirement tests, placeholder implementations, or static-data UI stubs in the phase implementation. Input `placeholder` attributes are normal control affordances, not stubs.

### Advisory (New Scope, Unevidenced)

None. R4-WR-01 is not advisory: it is an observable violation of the locked D-20 must-have and is supported by the current effect/render ordering.

### Human Verification Required

1. **Packaged/native Tauri walkthrough**

   **Test:** Launch the packaged/native Tauri shell and perform the flagship legacy/replacement compare walkthrough: configure inputs, run, open the balance finding, edit the mapping, rerun, observe `Cleared`, and select the earlier run.

   **Expected:** The corrected result appears only after persisted findings exist, `Cleared` is shown for the originating finding, and the earlier run remains unchanged and readable.

   **Why human:** Playwright covers the web UI and sidecar, not the packaged Tauri shell.

### Gaps Summary

Automated backend, UI, browser, lint, and native build checks pass. The prior two verification gaps and the R3 direct-origin/history gaps are closed. One blocker remains: `INPUT_CONTEXT_CHANGED` is dispatched from a passive effect, so changing inputs while compare mode is visible can paint the old selected run for one render. This is goal-blocking because D-20 explicitly requires stale historical evidence never render in a new input context; it is not merely a robustness advisory. The missing fix is to gate compare rendering on a matching context key or invalidate before paint.

---

_Verified: 2026-12-18T11:12:00Z_  
_Verifier: Claude (gsd-verifier)_
