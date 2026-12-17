---
phase: 26-desktop-compare-view-and-investigation-loop
verified: 2026-12-18T09:34:00Z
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
  - src/ui/src/views/workflow/useWorkflowRun.ts
  - src/ui/src/views/workflow/workbenchModes.ts
covered_digest: "v4:sha256:4c99d804f198ceecaf8cfe08418d2d8820b8cef7260df8c835df6a49f0f1dd7b"
behavior_unverified: 0
overrides_applied: 0
re_verification:
  previous_status: gaps_found
  previous_score: 20/23
  gaps_closed:
    - "Originating-finding rerun status now uses exact-key persisted findings and rerunFindingStatus."
    - "First/unmatched runs now have the approved unavailable copy and run-details action."
    - "Historical run selection now remains the CompareView data source."
  gaps_remaining:
    - "A new successful unmatched run can leave an older historical run selected."
    - "The primary Run comparison CTA is not wired to execute a run."
  regressions: []
gaps:
  - truth: "A new terminal run replaces the selected compare run with its persisted result, including when the compare step has no persisted findings."
    status: failed
    reason: "WorkflowView only updates selectedCompareRun when hasPersistedCompareEvidence is true; an older historical run remains rendered after a successful unmatched run."
    artifacts:
      - path: "src/ui/src/views/WorkflowView.tsx"
        issue: "onSucceeded conditionally retains the historical selectedCompareRun."
      - path: "src/ui/src/views/workflow/CompareView.tsx"
        issue: "The unmatched branch exists but is unreachable for this transition."
    missing:
      - "Select every new terminal run, including unmatched runs, and clear stale origin state."
  - truth: "The primary Run comparison action executes the existing save-and-run lifecycle."
    status: failed
    reason: "The visible button has no onClick, disabled state, or callback and is a no-op."
    artifacts:
      - path: "src/ui/src/views/workflow/CompareView.tsx"
        issue: "Run comparison is rendered without a handler or run callback."
    missing:
      - "Wire the CTA through WorkflowView's existing unsaved-change/save/poll lifecycle, or remove it until functional."
advisory:
  - finding: "Stale findings/detail responses can overwrite newer run, filter, page, or drawer state."
    category: other
    reason: "CompareView has no request-generation or cancellation guard. No named failing test or reproducible command was supplied; this is a robustness concern outside the normal success path."
    evidence_status: "none provided"
  - finding: "An obsolete run completion can clear the busy state for a newer input context."
    category: other
    reason: "useWorkflowRun unconditionally clears running in finally despite input-context guards elsewhere. No named failing test or reproducible command was supplied."
    evidence_status: "none provided"
human_verification:
  - test: "Run the flagship compare investigation walkthrough in the packaged/native Tauri desktop shell."
    expected: "Configure legacy/replacement inputs, run, open the balance finding, edit the mapping, rerun, observe Cleared, and confirm the earlier run remains unchanged."
    why_human: "Playwright covers the web UI and sidecar, not the packaged Tauri shell."
---

# Phase 26: Desktop Compare View and Investigation Loop Verification Report

**Phase Goal:** Desktop users can configure a comparison and move from a bounded visual discrepancy to source evidence, a recipe correction, and a fresh result.

**Verified:** 2026-12-18T09:34:00Z  
**Status:** gaps_found  
**Re-verification:** Yes — after gap closure plans 26-05 and 26-06

## Goal Achievement

| # | Observable truth | Status | Evidence |
|---|---|---|---|
| 1 | Configure inputs, keys, field mappings, and tolerances without YAML. | ✓ VERIFIED | `CompareOptions` integration and focused tests. |
| 2 | View summary counts, filter findings, page backend results, and see highlighted side-by-side differences. | ✓ VERIFIED | `CompareView` implementation and focused tests. |
| 3 | Open a finding and see original source rows from both inputs. | ✓ VERIFIED | Provenance-scoped source-row endpoint, bounded DuckDB lookup, and Go tests. |
| 4 | Edit, rerun, see the originating result, and retain earlier runs unchanged. | ✗ FAILED | Origin-aware status and historical selection are fixed, but the primary CTA is a no-op and unmatched terminal runs can remain stale. |
| 5 | Reach the workbench from required entry points with truthful states. | ⚠️ PARTIAL | Entry points and exact unmatched copy exist, but the unmatched state is not reached after a new unmatched run replaces no historical selection. |

**Score:** 21/23 must-haves verified.

### Prior gaps closed

Plans 26-05 and 26-06 closed all three prior gaps: production now calls `rerunFindingStatus` with an exact-key next-run query; selected historical runs are stored and rendered directly; and the approved unmatched message plus run-details action is implemented.

## Required Artifacts

| Artifact | Status | Evidence |
|---|---|---|
| Backend findings/source-row handlers and snapshot lookup | ✓ VERIFIED | Substantive, wired, bounded, provenance-scoped, tested. |
| Typed findings/source-row API contracts | ✓ VERIFIED | Fixed page size, encoded exact filters, bounded side-qualified IDs. |
| `CompareOptions` and `TransformView` integration | ✓ VERIFIED | Lossless editor, save lifecycle, focused tests. |
| `CompareView` and `compareFindings` | ⚠️ PARTIAL | Origin status and history work; primary rerun CTA is unwired. |
| Entry-point and history components | ✓ VERIFIED | Eligibility gating, 50-entry newest-first history, expansion, selection wiring. |
| `useWorkflowRun` lifecycle | ⚠️ PARTIAL | Obsolete completion can unconditionally clear `running`. |

## Key Link Verification

| From | To | Status | Details |
|---|---|---|---|
| Source-row handler | Snapshot lookup | ✓ WIRED | `handleGetSourceRows` calls `QuerySnapshotOrdinals`. |
| UI workflow API | Backend compare endpoints | ✓ WIRED | Findings/source-row wrappers use run/step scope. |
| `WorkflowView` | `CompareView` | ⚠️ PARTIAL | Historical selection is wired; unmatched terminal replacement is not. |
| `CompareView` | `compareFindings` | ✓ WIRED | Production calls `rerunFindingStatus`. |
| `CompareView` | run lifecycle | ✗ NOT_WIRED | Primary `Run comparison` button has no callback. |
| `RunHistory` | `WorkflowView` | ✓ WIRED | Selected historical `Run` is retained read-only. |

## Data-Flow Trace (Level 4)

| Artifact | Source | Status |
|---|---|---|
| Findings summary/page | Persisted run summary plus findings API | ✓ FLOWING |
| Source evidence | Findings IDs → source-row API → run snapshots → DuckDB Parquet | ✓ FLOWING |
| Compare editor | Existing recipe params plus user controls | ✓ FLOWING |
| Run history | `useRunHistory` → backend history | ✓ FLOWING |

## Behavioral Spot-Checks

| Behavior | Command | Result |
|---|---|---|
| Source rows | `go test ./src/backend/server ./src/backend/duckdb -run 'Test.*(SourceRows|Snapshot)' -count=1` | PASS |
| Focused UI | `npm run test --workspace=src/ui -- CompareView CompareEntryPoints CompareOptions compareFindings` | 4 files, 25 tests passed |
| Browser flow | `npm run e2e --workspace=src/ui -- compare` | 1 passed |
| Full workspace | `make test` | All Go packages and UI 45 files/213 tests passed |

## Probe Execution

No phase-declared probe was found; not applicable.

## Requirements Coverage

| Requirement | Status | Evidence |
|---|---|---|
| VIEW-01 | ✓ SATISFIED | Compare editor implementation/tests. |
| VIEW-02 | ✓ SATISFIED | Summary, filters, paging, entry points, tests/e2e. |
| VIEW-03 | ✓ SATISFIED | Side-by-side diff and highlighting tests. |
| VIEW-04 | ✓ SATISFIED | Immutable provenance source-row endpoint/tests. |
| VIEW-05 | ✗ BLOCKED | Two rerun-loop gaps remain; all plan IDs are accounted for in REQUIREMENTS.md. |

No orphaned Phase 26 requirement IDs were found.

## Decision Coverage

`check.decision-coverage-verify`: 20/20 CONTEXT decisions honored.

## Test Quality Audit

| Test File | Linked requirement | Verdict |
|---|---|---|
| `CompareOptions.test.tsx` | VIEW-01 | PASS; 4 active tests, none skipped. |
| `CompareView.test.tsx` | VIEW-02/03/05 | WARNING; no coverage for the no-op CTA or async race warnings. |
| `CompareEntryPoints.test.tsx` | VIEW-02/05 | WARNING; no new-unmatched-after-history test. |
| `compare.spec.ts` | VIEW-02/03/05 | PASS for the covered flow; does not use the primary CTA. |
| `handlers_source_rows_test.go` | VIEW-04 | PASS. |

Disabled tests: 0. Circular tests: 0. Test-quality blockers: 0.

## Anti-Patterns Found

None. No unreferenced `TBD`, `FIXME`, or `XXX` markers, disabled requirement tests, placeholder implementations, or static-data UI stubs were found.

## Advisory (New Scope, Unevidenced)

R2-WR-01 stale async response ownership and R2-WR-03 obsolete-run busy-state cleanup are recorded as non-blocking advisories because no named failing test or reproducible command demonstrates them; they should still be fixed before relying on rapid context switching or overlapping runs.

## Human Verification Required

1. Launch the packaged/native Tauri shell and perform the flagship legacy/replacement compare walkthrough: configure inputs, run, open the balance finding, edit the mapping, rerun, observe `Cleared`, and verify the earlier run remains unchanged.

## Gaps Summary

The previous three gaps are closed and all automated checks pass. The phase remains blocked by two concrete round-2 findings: a successful unmatched run does not replace a selected historical run, and the visible primary `Run comparison` action is a no-op. R2-WR-01 and R2-WR-03 remain advisory robustness concerns.

---

_Verified: 2026-12-18T09:34:00Z_  
_Verifier: Claude (gsd-verifier)_
