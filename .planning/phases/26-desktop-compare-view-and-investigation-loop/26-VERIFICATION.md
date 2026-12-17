---
phase: 26-desktop-compare-view-and-investigation-loop
verified: 2026-12-18T09:02:00Z
status: gaps_found
score: 20/23 must-haves verified
covered_files:
  - .planning/phases/26-desktop-compare-view-and-investigation-loop/26-01-PLAN.md
  - .planning/phases/26-desktop-compare-view-and-investigation-loop/26-01-SUMMARY.md
  - .planning/phases/26-desktop-compare-view-and-investigation-loop/26-02-PLAN.md
  - .planning/phases/26-desktop-compare-view-and-investigation-loop/26-02-SUMMARY.md
  - .planning/phases/26-desktop-compare-view-and-investigation-loop/26-03-PLAN.md
  - .planning/phases/26-desktop-compare-view-and-investigation-loop/26-03-SUMMARY.md
  - .planning/phases/26-desktop-compare-view-and-investigation-loop/26-04-PLAN.md
  - .planning/phases/26-desktop-compare-view-and-investigation-loop/26-04-SUMMARY.md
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
  - src/ui/src/views/workflow/workbenchModes.ts
covered_digest: "v4:sha256:b5e918f0c9bff6196acedc5c0194dcbbda933b5be4f005825ff8b1612354d8ad"
behavior_unverified: 0
overrides_applied: 0
gaps:
  - truth: "The rerun strip reports Cleared, Still present, or Changed for the originating finding matched by category, normalized key, and field."
    status: failed
    reason: "CompareView renders rerunSummaryStatus(previousSummary, summary), a whole-summary status. The implemented rerunFindingStatus helper is not used, and the originating finding is not carried into the rerun request/state."
    artifacts:
      - path: "src/ui/src/views/workflow/CompareView.tsx"
        issue: "Uses summary-vector status instead of the selected/originating finding identity."
      - path: "src/ui/src/views/workflow/compareFindings.ts"
        issue: "rerunFindingStatus exists but has no production caller."
    missing:
      - "Persist the originating finding identity through save-and-rerun."
      - "Fetch/filter the new run's exact-key findings and render status from that finding."
  - truth: "First or unmatched runs explain comparison unavailability and do not claim Cleared."
    status: partial
    reason: "First-run copy is present, but the unavailable CompareView state only says a successful compare run is required; it does not implement the UI-SPEC unmatched-step message for a run lacking persisted findings."
    artifacts:
      - path: "src/ui/src/views/workflow/CompareView.tsx"
        issue: "No explicit unmatched-step/missing-persisted-findings message or link to the run error."
    missing:
      - "Render the specified unmatched-step message when the selected rerun lacks compare findings."
  - truth: "The run picker preserves the selected historical run and compare step while switching into the compare workbench."
    status: failed
    reason: "WorkflowView.openFindings receives a historical Run but only changes active step/cursor/mode. CompareView is rendered from run ?? lastRun, so selecting an older run does not make that run the workbench data source."
    artifacts:
      - path: "src/ui/src/views/WorkflowView.tsx"
        issue: "No selected-run state is stored; openFindings ignores selectedRun after eligibility checking."
      - path: "src/ui/src/components/RunHistory.tsx"
        issue: "The picker can invoke onOpenFindings, but the receiving view cannot retain that historical run."
    missing:
      - "Store the selected compare run in WorkflowView and pass it to CompareView."
      - "Clear or update selected-run state when a new terminal run is persisted."
human_verification:
  - test: "Run the flagship compare investigation walkthrough in the packaged/native Tauri desktop shell."
    expected: "Configure legacy/replacement inputs, run, open the balance finding, edit the mapping, rerun, observe Cleared, and confirm the earlier run remains unchanged."
    why_human: "The automated Playwright check drives the web UI and sidecar, not the packaged Tauri shell."
---

# Phase 26: Desktop Compare View and Investigation Loop Verification Report

**Phase Goal:** Desktop users can configure a comparison and move from a bounded visual discrepancy to source evidence, a recipe correction, and a fresh result.

**Verified:** 2026-12-18
**Status:** gaps_found
**Re-verification:** No — initial verification

## Goal Achievement

### Observable Truths

| # | Truth | Status | Evidence |
|---|---|---|---|
| 1 | User can configure inputs, keys, field mappings, and tolerances in the desktop compare editor without editing YAML. | ✓ VERIFIED | `CompareOptions` is integrated through `TransformView`; focused compare-editor tests pass and the component exposes named input, key normalization/cast, mappings, expressions, tolerances, `include_matches`, `fail_on`, and read-only `reference_steps`. |
| 2 | User can view summary counts, filter findings by category, field, and key, and page through a side-by-side diff with differing cells highlighted. | ✓ VERIFIED | `CompareView` renders all summary categories, exact complete-key filters, fixed page size 100, semantic row states, and aligned source detail; focused UI tests pass. |
| 3 | User can open a finding and see the original source rows from both inputs linked to that discrepancy. | ✓ VERIFIED | `handleGetSourceRows` resolves run-recorded expected/reference snapshots, `QuerySnapshotOrdinals` is bounded and omits the reserved ordinal, and source-row integration tests plus focused Go tests pass. |
| 4 | User can edit the relevant mapping or step from a finding, rerun the comparison, and see whether it cleared while earlier runs remain unchanged. | ✗ FAILED | Edit actions and rerun summary/status infrastructure exist, but originating-finding status is not used and historical run selection is not wired into the rendered CompareView. See gaps. |
| 5 | Users can reach the workbench from required entry points with truthful empty/loading/error states. | ⚠️ PARTIAL | Step-stack, run-bar, runs-inspector, and bounded history actions exist and focused tests/e2e pass; unmatched-step copy and historical selected-run retention are incomplete. |

**Score:** 20/23 plan/roadmap must-haves verified.

## Required Artifacts

| Artifact | Expected | Status | Details |
|---|---|---|---|
| `src/backend/server/handlers_findings.go` | Findings and run-scoped source-row handlers | ✓ VERIFIED | Substantive; route registered and exercised by Go tests. |
| `src/backend/duckdb/snapshot.go` | Bounded ordinal lookup over immutable snapshots | ✓ VERIFIED | Substantive parameterized lookup with per-side cap, totals, byte bound, and reserved-column filtering. |
| `src/ui/src/types/index.ts` | Typed compare/findings/source-row contracts | ✓ VERIFIED | Contracts include bounded source rows and no public findings dataset ID. |
| `src/ui/src/api/workflow.ts` | Findings/source-row API wrappers | ✓ VERIFIED | Encoded filters, complete keys, side-qualified IDs, fixed limit 100. |
| `src/ui/src/views/transform/CompareOptions.tsx` | Lossless compare editor | ✓ VERIFIED | Integrated and covered by focused tests, including clearing optional values. |
| `src/ui/src/views/TransformView.tsx` | Compare editor dispatch/save lifecycle | ✓ VERIFIED | `op === compare` routes to the dedicated editor. |
| `src/ui/src/views/workflow/CompareView.tsx` | Full compare workbench and investigation loop | ⚠️ PARTIAL | Summary/findings/source evidence work; originating-finding rerun status and unmatched state are incomplete. |
| `src/ui/src/views/workflow/compareFindings.ts` | Identity and rerun helpers | ⚠️ PARTIAL | Identity helper exists; `rerunFindingStatus` is unused in production. |
| `src/ui/src/components/StepStack.tsx` | Findings badge | ✓ VERIFIED | `Open findings` callback is present and eligibility-gated. |
| `src/ui/src/views/workflow/RunBar.tsx` | Eligible-run findings action | ✓ VERIFIED | Only succeeded runs with persisted compare summaries expose the action. |
| `src/ui/src/components/RunHistory.tsx` | Bounded newest-first picker | ⚠️ PARTIAL | Initial history bound/expansion is present, but selected run is not retained by `WorkflowView`. |

## Key Link Verification

| From | To | Via | Status | Details |
|---|---|---|---|---|
| `handlers_findings.go` | `snapshot.go` | `handleGetSourceRows` → `QuerySnapshotOrdinals` | ✓ WIRED | Direct production call; Go source-row tests pass. |
| `workflow.ts` | `handlers_findings.go` | `workflowApi.findings/sourceRows` → `/runs/{id}/compare/{stepId}` | ✓ WIRED | API wrappers use findings and source-rows endpoints; e2e exercises the path. |
| `WorkflowView.tsx` | `CompareView.tsx` | selected compare step/run renders compare mode | ⚠️ PARTIAL | Step mode is wired, but historical `selectedRun` is not passed through. |
| `CompareView.tsx` | `compareFindings.ts` | summary status helper | ⚠️ PARTIAL | `rerunSummaryStatus` is called; originating `rerunFindingStatus` is not. |
| `CompareView.tsx` | `useWorkflowRun.ts` | save-then-run lifecycle | ⚠️ PARTIAL | Existing lifecycle is used by WorkflowView, but CompareView's run action is currently non-functional and does not invoke it. |
| `StepStack/RunBar/RunHistory` | `WorkflowView.tsx` | `onOpenFindings` callback | ⚠️ PARTIAL | Callbacks reach `openFindings`, but selected historical run is discarded. |

## Data-Flow Trace (Level 4)

| Artifact | Data Variable | Source | Produces Real Data | Status |
|---|---|---|---|---|
| `CompareView.tsx` | `summary/page` | `Run.compareSummaries` plus `workflowApi.findings` | Yes | ✓ FLOWING |
| `CompareView.tsx` | `detail.source` | `workflowApi.sourceRows` → run provenance snapshots → DuckDB Parquet | Yes | ✓ FLOWING |
| `CompareOptions.tsx` | editor values | Existing workflow step params and user controls | Yes | ✓ FLOWING |
| `RunHistory.tsx` | `runs` | `useRunHistory` → backend run history | Yes | ✓ FLOWING |

## Behavioral Spot-Checks

| Behavior | Command | Result | Status |
|---|---|---|---|
| Backend source-row and snapshot behavior | `go test ./src/backend/server ./src/backend/duckdb -count=1` | Both packages passed. | ✓ PASS |
| Compare UI focused behavior | `npm run test --workspace=src/ui -- CompareOptions CompareView CompareEntryPoints compareFindings` | 4 files, 20 tests passed. | ✓ PASS |
| Browser investigation walkthrough | `npm run e2e --workspace=src/ui -- compare` | 1 test passed. | ✓ PASS |

## Probe Execution

No phase-declared `probe-*.sh` was found; not applicable.

## Requirements Coverage

| Requirement | Source Plan | Description | Status | Evidence |
|---|---|---|---|---|
| VIEW-01 | 26-02-PLAN.md | Configure compare inputs, keys, field mappings, and tolerances without YAML. | ✓ SATISFIED | CompareOptions focused tests and implementation. |
| VIEW-02 | 26-01/26-03/26-04-PLAN.md | Summary counts, category/field/key filters, bounded findings paging, and entry points. | ✓ SATISFIED | Backend/UI tests and compare e2e; entry-point actions are implemented. |
| VIEW-03 | 26-03-PLAN.md | Side-by-side findings with differing cells highlighted and backend paging. | ✓ SATISFIED | CompareView focused tests and e2e. |
| VIEW-04 | 26-01-PLAN.md | Open findings to original source rows from both inputs. | ✓ SATISFIED | Provenance-scoped handler and Go tests. |
| VIEW-05 | 26-03/26-04-PLAN.md | Edit mapping/step, rerun, report originating finding status, preserve prior runs. | ✗ BLOCKED | Rerun identity and historical run selection gaps remain. |

All five PLAN requirement IDs are accounted for against `.planning/REQUIREMENTS.md`; no orphaned Phase 26 requirement IDs were found.

## Decision Coverage

All trackable CONTEXT.md decisions are honored by shipped artifacts according to the decision coverage gate: 20/20 honored. This does not override the concrete VIEW-05 wiring gaps identified above.

## Test Quality Audit

| Test File | Linked Req | Active | Skipped | Circular | Assertion Level | Verdict |
|---|---|---:|---:|---:|---|---|
| `CompareOptions.test.tsx` | VIEW-01 | 4 | 0 | 0 | Behavioral/value | PASS |
| `CompareView.test.tsx` | VIEW-02/03/05 | 8 | 0 | 0 | Behavioral/value | WARNING: does not prove production use of originating-finding helper |
| `CompareEntryPoints.test.tsx` | VIEW-02/05 | 3 | 0 | 0 | Behavioral/value | PASS |
| `compare.spec.ts` | VIEW-02/03/05 | 1 | 0 | 0 | Behavioral | PASS |
| `handlers_source_rows_test.go` | VIEW-04 | active focused tests | 0 | 0 | Behavioral/value | PASS |

**Disabled tests on requirements:** 0. **Circular patterns detected:** 0. **Insufficient assertions:** 1 warning.

## Anti-Patterns Found

| File | Line | Pattern | Severity | Impact |
|---|---:|---|---|---|
| None | — | No unreferenced debt markers, placeholder implementations, or disabled requirement tests found. | Info | No blocker beyond the substantive wiring gaps above. |

## Human Verification Required

1. **Native Tauri walkthrough** — launch the desktop shell and configure the flagship legacy/replacement compare; run it, open the balance finding, edit the mapping, rerun, confirm `Cleared`, and verify the prior run remains unchanged. Playwright covers the web UI/sidecar path but not the packaged Tauri shell.

## Gaps Summary

The backend evidence contract, lossless editor, bounded findings workbench, entry-point surfaces, and automated browser walkthrough are present and tested. The phase is not fully achieved because the production rerun strip compares summary vectors rather than the originating finding identity required by D-19, and historical runs selected from the run picker are discarded before CompareView renders. The unmatched-step UI state also lacks the specified explanatory message. These are concrete VIEW-05/D-19 gaps, not merely untested behavior.

---

_Verified: 2026-12-18T09:02:00Z_
_Verifier: Claude (gsd-verifier)_
