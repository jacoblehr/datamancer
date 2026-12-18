---
phase: 26-desktop-compare-view-and-investigation-loop
verified: 2026-12-18T12:06:00Z
status: human_needed
score: 23/23 must-haves verified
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
covered_digest: "v4:sha256:21f20d41b13621b24b9d4b93ce04b714c9e9a57d133f2c7d966acc884a719941"
behavior_unverified: 0
overrides_applied: 0
re_verification:
  previous_status: gaps_found
  previous_score: 22/23
  gaps_closed:
    - "Changing input context synchronously withholds stale compare evidence before passive reducer normalization."
  gaps_remaining: []
  regressions: []
decision_coverage:
  honored: 20
  total: 20
  not_honored: []
human_verification:
  - test: "Launch the packaged/native Tauri shell and perform the flagship legacy/replacement compare walkthrough: configure inputs, run, open the balance finding, edit the mapping, rerun, observe Cleared, and select the earlier run."
    expected: "The corrected result appears only after persisted findings exist, Cleared is shown for the originating finding, and the earlier run remains unchanged and readable."
    why_human: "Playwright covers the web UI and sidecar, not the packaged native Tauri shell."
---

# Phase 26: Desktop Compare View and Investigation Loop Verification Report

**Phase Goal:** Desktop users can configure a comparison and move from a bounded visual discrepancy to source evidence, a recipe correction, and a fresh result.

**Verified:** 2026-12-18T12:06:00Z  
**Status:** human_needed  
**Re-verification:** Yes — after gap-closure plan 26-09

## Goal Achievement

### Observable Truths

| # | Truth | Status | Evidence |
|---|---|---|---|
| 1 | Users can configure inputs, keys, field mappings, normalization, expressions, and tolerances without YAML. | ✓ VERIFIED | `CompareOptions` is integrated into `TransformView`; focused editor tests and lint/build pass, including lossless preservation of unrendered params. |
| 2 | Users can view summary counts, filter findings by category/field/complete key, page at 100, and see highlighted side-by-side differences. | ✓ VERIFIED | `CompareView` consumes persisted summaries/findings, uses exact-key filtering and bounded paging, and has focused tests plus passing workspace tests. |
| 3 | Users can open a finding and see original expected/actual source rows from the selected run. | ✓ VERIFIED | The source-row handler resolves immutable run provenance snapshots, bounds duplicate groups, hides the reserved ordinal, and passes focused Go tests. |
| 4 | Users can edit a mapping/step, run a fresh comparison, see exact originating-finding status, and retain earlier runs unchanged. | ✓ VERIFIED | Reducer transitions, direct `previousRunId` gating, request/context ownership, save-and-run CTA, Cleared browser flow, unrelated-rerun regression, and historical read-only selection are implemented and tested. |
| 5 | Required entry points and truthful empty/loading/error states are available. | ✓ VERIFIED | Step-stack, run-bar, runs-inspector, and bounded history actions are wired with eligibility checks and accessible states. |

**Score:** 23/23 must-haves verified. No behavior-unverified truths remain.

## Prior Gap Closure

The prior blocker R4-WR-01 is closed. `investigationForContext` synchronously returns a safe default projection when the reducer context key differs from current inputs; `WorkflowView` gates compare mode, selected run, origin, step-stack, and inspector evidence before render. The passive `INPUT_CONTEXT_CHANGED` effect remains only for reducer normalization. The selector and intervening-render regression pass.

R5-WR-01 remains accepted as an advisory by the binding user decision and `26-REVIEW-DISPOSITION.md`: explicitly opening a retained run's own persisted findings is legitimate read-only history under D-20. It is not implicit stale evidence carry-over and is not a verification gap.

## Required Artifacts

| Artifact | Status | Details |
|---|---|---|
| Backend findings/source-row handlers and snapshot lookup | ✓ VERIFIED | Run/step scoped, provenance-backed, bounded, reserved-column filtered, and tested. |
| Typed workflow findings/source-row contracts | ✓ VERIFIED | Fixed page size, encoded exact filters, bounded side-qualified IDs, no dataset-ID escape hatch. |
| `CompareOptions` and `TransformView` integration | ✓ VERIFIED | Full compare editor, lossless save patching, accessible loading/error/recovery states. |
| `CompareView` and `compareFindings` | ✓ VERIFIED | Full-width findings workbench, exact filters, source detail, rerun status, fail-closed states. |
| Investigation reducer/hook and `WorkflowView` wiring | ✓ VERIFIED | Explicit terminal/history/step/context/rerun transitions and synchronous context gate. |
| Entry points/history | ✓ VERIFIED | Eligible findings actions, newest-first 50-entry history, Show older runs, read-only selection. |
| Browser fixture/spec | ✓ VERIFIED | Corrected balance mapping, persisted rerun, Cleared status, unrelated rerun, historical evidence. |

## Key Link Verification

| From | To | Status | Details |
|---|---|---|---|
| Source-row handler | Snapshot lookup | ✓ WIRED | Production handler calls bounded ordinal lookup using run provenance. |
| Workflow API | Backend compare endpoints | ✓ WIRED | Findings and source rows use run/step-scoped encoded requests. |
| `WorkflowView` | `CompareView` | ✓ WIRED | Context-valid reducer projection supplies selected run, step, and origin. |
| `CompareView` | `compareFindings` | ✓ WIRED | Exact-key and rerun status helpers are used in production. |
| Compare CTA | Save/run lifecycle | ✓ WIRED | CTA enters the existing guarded save-and-run path. |
| Run history | `WorkflowView` | ✓ WIRED | Exact selected historical `Run` is retained read-only. |

## Data-Flow Trace (Level 4)

| Artifact | Source | Status |
|---|---|---|
| Findings summary/page | Persisted run records and backend findings query | ✓ FLOWING |
| Source evidence | Finding IDs → source-row API → recorded run snapshots → DuckDB | ✓ FLOWING |
| Compare editor | Workflow recipe params plus user controls | ✓ FLOWING |
| Compare history | Run-history API → selected `Run` | ✓ FLOWING |

## Behavioral Spot-Checks

| Behavior | Command | Result | Status |
|---|---|---|---|
| Focused compare regressions | `npm run test --workspace=src/ui -- compareInvestigation CompareView CompareEntryPoints useWorkflowRun` | 4 files, 31 tests passed | ✓ PASS |
| Full workspace tests | `make test` | All Go packages; Vitest 47 files, 226 tests passed | ✓ PASS |
| Browser correction loop | `npm run e2e --workspace=src/ui -- compare` | 1 passed | ✓ PASS |
| UI lint/type checks | `npm run lint` | Passed | ✓ PASS |
| Native application build | `make build` | Tauri release binary and Debian bundle built | ✓ PASS |

## Probe Execution

No phase-declared probe was found; not applicable.

## Requirements Coverage

| Requirement | Source plans | Status | Evidence |
|---|---|---|---|
| VIEW-01 | 26-02 | ✓ SATISFIED | Compare editor tests, build, and lossless save implementation. |
| VIEW-02 | 26-01, 26-03, 26-04, 26-05, 26-07, 26-08, 26-09 | ✓ SATISFIED | Backend/API/UI tests, request ownership, context gate, full suite. |
| VIEW-03 | 26-01, 26-03 | ✓ SATISFIED | Side-by-side CompareView rendering, highlighting, paging, focused tests, e2e. |
| VIEW-04 | 26-01 | ✓ SATISFIED | Provenance-scoped source rows, reserved-column filtering, focused Go tests. |
| VIEW-05 | 26-03 through 26-09 | ✓ SATISFIED | Edit/rerun loop, exact status, immutable history, unmatched/failed states, context invalidation, e2e. |

All requirement IDs declared by PLAN frontmatter are accounted for in `REQUIREMENTS.md`; VIEW-01 through VIEW-05 are all covered, with no orphaned Phase 26 IDs.

## Decision Coverage

`check.decision-coverage-verify`: 20/20 CONTEXT decisions honored.

## Test Quality Audit

| Test area | Active | Skipped | Circular | Assertion level | Verdict |
|---|---:|---:|---:|---|---|
| Compare editor | 4 | 0 | 0 | Behavioral/value | PASS |
| Compare workbench/helpers | active | 0 | 0 | Behavioral/value | PASS |
| Entry points/history | active | 0 | 0 | Behavioral/value | PASS |
| Investigation reducer/lifecycle | active | 0 | 0 | Behavioral transition/value | PASS |
| Browser scenario | 1 | 0 | 0 | End-to-end behavioral | PASS |
| Backend source rows | active | 0 | 0 | Integration/value | PASS |

Disabled requirement tests: 0. Circular test patterns: 0. Test-quality blockers: 0.

## Anti-Patterns Found

None. Debt-marker scan found no unreferenced `TBD`, `FIXME`, or `XXX` markers in phase implementation files. Placeholder attributes are normal form affordances, not stubs; no static-data or empty implementation stub was found.

## Human Verification Required

### 1. Packaged/native Tauri walkthrough

**Test:** Launch the packaged/native Tauri shell and perform the flagship legacy/replacement compare walkthrough: configure inputs, run, open the balance finding, edit the mapping, rerun, observe `Cleared`, and select the earlier run.

**Expected:** The corrected result appears only after persisted findings exist, `Cleared` is shown for the originating finding, and the earlier run remains unchanged and readable.

**Why human:** Playwright covers the web UI and sidecar, not the packaged native Tauri shell.

## Gaps Summary

No automated gaps remain. The phase goal is achieved in code and automated checks; completion awaits the packaged/native Tauri walkthrough.

---

_Verified: 2026-12-18T12:06:00Z_  
_Verifier: Claude (gsd-verifier)_
