---
phase: 26-desktop-compare-view-and-investigation-loop
verified: 2026-12-18T10:05:00Z
status: gaps_found
score: 21/23 must-haves verified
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
  - .planning/phases/26-desktop-compare-view-and-investigation-loop/26-REVIEW-DISPOSITION.md
  - src/backend/duckdb/snapshot.go
  - src/backend/duckdb/snapshot_bounds_test.go
  - src/backend/duckdb/snapshot_test.go
  - src/backend/server/handlers.go
  - src/backend/server/handlers_findings.go
  - src/backend/server/handlers_source_rows_test.go
  - src/ui/e2e/compare.spec.ts
  - src/ui/e2e/fixtures.ts
  - src/ui/e2e/fixtures/compare-customers.recipe.yaml
  - src/ui/e2e/fixtures/legacy-customers.csv
  - src/ui/e2e/fixtures/replacement-customers.csv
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
  - src/ui/src/views/workflow/runInputs.ts
  - src/ui/src/views/workflow/useWorkflowRun.test.ts
  - src/ui/src/views/workflow/useWorkflowRun.ts
  - src/ui/src/views/workflow/workbenchModes.ts
covered_digest: "v4:sha256:c64ba4fc05e70dafddfca62acbe97ef8c06f865f8751ea2027327331e4038fac"
behavior_unverified: 0
overrides_applied: 0
re_verification:
  previous_status: gaps_found
  previous_score: 21/23
  gaps_closed:
    - "A new successful unmatched run now replaces the selected compare run and reaches the truthful unmatched state."
    - "The Run comparison CTA now uses the guarded save-and-run lifecycle and is disabled while work is active."
  gaps_remaining:
    - "Originating-finding status is not limited to the rerun of the originating finding."
    - "Historical compare selection is not invalidated on step navigation or input-context changes."
  regressions: []
gaps:
  - truth: "Originating-finding status is shown only for the rerun directly originating from that finding."
    status: failed
    reason: "CompareView checks that the current run has a previous run and persisted summary, but never requires run.previousRunId === originRunId. WorkflowView also retains origin state when the selected compare step changes within the same run. A later unrelated run or step can therefore receive the old finding key and display Cleared, Still present, or Changed incorrectly."
    artifacts:
      - path: "src/ui/src/views/workflow/CompareView.tsx"
        issue: "isPersistedRerun omits the originRunId relationship check."
      - path: "src/ui/src/views/WorkflowView.tsx"
        issue: "selectStep changes compare context without clearing originFinding/originRunId."
    missing:
      - "Require run.previousRunId === originRunId before querying/rendering originating status."
      - "Clear origin state when the selected step or input context changes; retain it only for the direct CTA-initiated rerun."
  - truth: "Selecting a historical run remains stable across step navigation and input-context changes, with unrelated historical evidence never rendered in the new context."
    status: failed
    reason: "WorkflowView.selectStep chooses run ?? lastRun instead of selectedCompareRun ?? run ?? lastRun. Changing steps while viewing an older run can silently switch to the latest run. inputContext changes reset only binding mode and leave selectedCompareRun, origin state, and compare mode active, allowing stale evidence to remain visible for different inputs."
    artifacts:
      - path: "src/ui/src/views/WorkflowView.tsx"
        issue: "selectStep ignores selectedCompareRun and the inputContext effect does not invalidate historical compare state."
    missing:
      - "Use selectedCompareRun as the preferred run when navigating steps."
      - "Invalidate selected historical run, origin state, and compare mode when input context changes."
advisory: []
decision_coverage:
  honored: 20
  total: 20
  not_honored: []
human_verification:
  - test: "Run the flagship compare investigation walkthrough in the packaged/native Tauri desktop shell."
    expected: "Configure legacy/replacement inputs, run, open the balance finding, edit the mapping, rerun, observe Cleared, and confirm the earlier run remains unchanged."
    why_human: "Playwright covers the web UI and sidecar, not the packaged Tauri shell."
---

# Phase 26: Desktop Compare View and Investigation Loop Verification Report

**Phase Goal:** Desktop users can configure a comparison and move from a bounded visual discrepancy to source evidence, a recipe correction, and a fresh result.

**Verified:** 2026-12-18T10:05:00Z  
**Status:** gaps_found  
**Re-verification:** Yes — after gap closure plan 26-07

## Goal Achievement

### Observable Truths

| # | Truth | Status | Evidence |
|---|---|---|---|
| 1 | User can configure inputs, keys, field mappings, and tolerances without YAML. | ✓ VERIFIED | `CompareOptions` is integrated by `TransformView`; focused editor tests and UI build pass. |
| 2 | User can view summary counts, filter findings by category/field/key, page backend results, and see highlighted differences. | ✓ VERIFIED | `CompareView` uses persisted summaries, exact filters, fixed page size 100, semantic cells, and focused tests. |
| 3 | User can open a finding and see original source rows from both inputs. | ✓ VERIFIED | Run/step-scoped source-row handler resolves immutable provenance snapshots; Go source-row/snapshot tests pass. |
| 4 | User can edit a mapping or step, rerun, see the originating result, and retain earlier runs unchanged. | ✗ FAILED | The CTA, terminal-run replacement, exact-key rerun status, and history flow pass automated checks, but R3-WR-01 and R3-WR-02 leave origin status and historical context incorrect in later step/input transitions. |
| 5 | User can reach the workbench from required entry points with truthful empty/loading/error states. | ✓ VERIFIED | Step-stack, run-bar, runs-inspector, and bounded history entry points are wired and covered by focused/e2e tests; unmatched and first-run states are explicit. |

**Score:** 21/23 truths verified.

### Prior Gaps Closed

The previous two blocking gaps are closed by 26-07: successful unmatched terminal runs become the selected compare run, and `Run comparison` invokes the existing guarded save-and-run lifecycle. The earlier three gap-closure items from 26-05/26-06 also remain verified: exact-key origin status, historical run rendering, and truthful unmatched-step messaging.

### Required Artifacts

| Artifact | Expected | Status | Details |
|---|---|---|---|
| `src/backend/server/handlers_findings.go`, `src/backend/duckdb/snapshot.go` | Bounded run-scoped source evidence | ✓ VERIFIED | Substantive, wired, provenance-scoped, reserved ordinal excluded, Go tests pass. |
| `src/ui/src/types/index.ts`, `src/ui/src/api/workflow.ts` | Typed findings/source-row contracts | ✓ VERIFIED | Encoded filters, fixed page size 100, bounded side-qualified IDs. |
| `src/ui/src/views/transform/CompareOptions.tsx` | Lossless compare editor | ✓ VERIFIED | Controls and unrendered-parameter preservation are tested. |
| `src/ui/src/views/workflow/CompareView.tsx`, `compareFindings.ts` | Full investigation workbench and rerun semantics | ⚠️ PARTIAL | Wired and substantive; R3-WR-01 leaves origin scope incomplete. |
| `src/ui/src/views/WorkflowView.tsx` | Selection, editor navigation, and rerun lifecycle | ⚠️ PARTIAL | CTA and terminal selection are wired; R3-WR-02 leaves historical context invalidation incomplete. |
| `src/ui/src/components/StepStack.tsx`, `RunBar.tsx`, `RunsPanel.tsx`, `RunHistory.tsx` | Eligible compare entry points and bounded history | ✓ VERIFIED | Eligibility, newest-first 50-entry paging, expansion, and read-only callbacks verified. |
| `src/ui/src/e2e/compare.spec.ts` | End-to-end correction flow | ✓ VERIFIED | Real fixture passes and checks Cleared plus earlier-run evidence. |

### Key Link Verification

| From | To | Via | Status | Details |
|---|---|---|---|---|
| Source-row handler | Snapshot lookup | `handleGetSourceRows` → `QuerySnapshotOrdinals` | ✓ WIRED | Direct production call and Go tests. |
| UI workflow API | Backend compare endpoints | `workflowApi.findings/sourceRows` | ✓ WIRED | Run/step scoped requests with encoded filters and bounded IDs. |
| `WorkflowView` | `CompareView` | selected run/step/origin props | ⚠️ PARTIAL | Normal CTA and history path are wired; step/input context invalidation is incomplete. |
| `CompareView` | `compareFindings` | `rerunFindingStatus` | ✓ WIRED | Production exact-key lookup calls the helper after persisted results. |
| `CompareView` | run lifecycle | `onRunComparison` → guarded `handleRunRef` | ✓ WIRED | CTA is disabled during active run/binding work; e2e passes. |
| `RunHistory` | `WorkflowView` | `onOpenFindings(selectedRun, stepId)` | ✓ WIRED | Exact historical `Run` object is retained and rendered read-only. |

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
| Focused compare regressions | `npm run test --workspace=src/ui -- CompareView CompareEntryPoints useWorkflowRun` | 3 files, 21 tests passed | ✓ PASS |
| Full workspace tests | `make test` | All Go packages; Vitest 46 files, 216 tests passed | ✓ PASS |
| Browser correction loop | `npm run e2e --workspace=src/ui -- compare` | 1 passed | ✓ PASS |
| UI lint/type checks | `npm run lint` | Passed with no warnings | ✓ PASS |
| UI production build | `npm run build --workspace=src/ui` | Passed | ✓ PASS |
| Native application build | `make build` | Tauri release binary and Debian bundle built | ✓ PASS |

### Probe Execution

No phase-declared probe was found; not applicable.

### Requirements Coverage

| Requirement | Source Plan(s) | Description | Status | Evidence |
|---|---|---|---|---|
| VIEW-01 | 26-02 | Configure compare inputs, keys, mappings, and tolerances without YAML | ✓ SATISFIED | CompareOptions tests, build, and lossless save implementation. |
| VIEW-02 | 26-01, 26-03, 26-04, 26-05, 26-07 | Summary, filters, paging, details, and stable async state | ✓ SATISFIED | Backend/API/UI tests, request-ownership tests, full suite. |
| VIEW-03 | 26-03 | Side-by-side findings with highlighted differing cells and backend paging | ✓ SATISFIED | CompareView implementation/tests and passing compare e2e. |
| VIEW-04 | 26-01 | Original run-scoped source rows from both inputs | ✓ SATISFIED | Provenance-scoped endpoint, reserved-column filtering, Go tests. |
| VIEW-05 | 26-03, 26-04, 26-05, 26-06, 26-07 | Edit, rerun, exact result status, immutable history | ✗ BLOCKED | Main loop works in the flagship flow, but R3-WR-01 and R3-WR-02 violate locked D-19/D-20 context semantics. |

All requirement IDs declared by the seven PLAN frontmatters are accounted for in `REQUIREMENTS.md`; no orphaned Phase 26 requirement IDs were found.

### Decision Coverage

`check.decision-coverage-verify`: 20/20 CONTEXT decisions honored.

### Test Quality Audit

| Test File | Linked Requirement | Active | Skipped | Circular | Assertion Level | Verdict |
|---|---|---:|---:|---:|---|---|
| `CompareOptions.test.tsx` | VIEW-01 | 4 | 0 | 0 | Behavioral/value | PASS |
| `CompareView.test.tsx` | VIEW-02/03/05 | 15 | 0 | 0 | Behavioral/value for helpers and rendered states; no R3 transition coverage | WARNING |
| `CompareEntryPoints.test.tsx` | VIEW-02/05 | 4 | 0 | 0 | Behavioral/value for eligibility/history helpers; no step/input invalidation coverage | WARNING |
| `useWorkflowRun.test.ts` | VIEW-05 | 1 | 0 | 0 | Behavioral helper seam; full lifecycle covered by e2e/full suite | PASS |
| `compare.spec.ts` | VIEW-02/03/05 | 1 | 0 | 0 | End-to-end behavioral | PASS for covered flow |
| `handlers_source_rows_test.go` | VIEW-04 | active | 0 | 0 | Value/integration | PASS |

Disabled tests: 0. Circular patterns: 0. Test-quality blockers: 0.

### Anti-Patterns Found

None. No unreferenced `TBD`, `FIXME`, or `XXX` markers, disabled requirement tests, placeholder implementations, or static-data UI stubs were found in the phase implementation files. Existing `placeholder` strings are input affordances, not stubs.

### Advisory (New Scope, Unevidenced)

None. The round-3 findings are not advisory: they are directly observable state-semantics defects tied to locked D-19/D-20 decisions and the VIEW-05 goal.

### Human Verification Required

1. **Packaged/native Tauri walkthrough**

   **Test:** Launch the packaged/native Tauri shell and perform the flagship legacy/replacement compare walkthrough: configure inputs, run, open the balance finding, edit the mapping, rerun, observe `Cleared`, and select the earlier run.

   **Expected:** The corrected result is shown only after persisted findings exist, `Cleared` is shown for the originating finding, and the earlier run remains unchanged and readable.

   **Why human:** Browser e2e exercises the web UI and sidecar, not the packaged Tauri shell.

### Gaps Summary

Automated verification passes for the backend, UI, browser workflow, build, and packaged application build. The two prior gap-closure blockers are closed. Two round-3 state-semantics gaps remain: origin status is not scoped to the direct originating rerun, and historical compare context is not invalidated or preferred across step/input context changes. These are blocking because they can present a wrong discrepancy result or unrelated historical evidence while violating locked D-19/D-20 behavior.

---

_Verified: 2026-12-18T10:05:00Z_  
_Verifier: Claude (gsd-verifier)_
