---
phase: 26-desktop-compare-view-and-investigation-loop
reviewed: 2026-02-12T08:48:00Z
depth: standard
files_reviewed: 30
files_reviewed_list:
  - src/backend/duckdb/snapshot.go
  - src/backend/duckdb/snapshot_test.go
  - src/backend/duckdb/snapshot_bounds_test.go
  - src/backend/server/handlers_findings.go
  - src/backend/server/handlers.go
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
  - src/ui/src/views/transform/CompareOptions.tsx
  - src/ui/src/views/transform/CompareOptions.test.tsx
  - src/ui/src/views/TransformView.tsx
  - src/ui/src/views/workflow/CompareEntryPoints.test.tsx
  - src/ui/src/views/workflow/compareFindings.ts
  - src/ui/src/views/workflow/CompareView.tsx
  - src/ui/src/views/workflow/CompareView.test.tsx
  - src/ui/src/views/workflow/RunBar.tsx
  - src/ui/src/views/workflow/runInputs.ts
  - src/ui/src/views/workflow/RunsPanel.tsx
  - src/ui/src/views/WorkflowView.tsx
  - src/ui/src/views/workflow/workbenchModes.ts
  - src/ui/src/views/workflow/WorkflowInspector.tsx
findings:
  critical: 1
  warning: 2
  info: 0
  total: 3
  necessity: 0
status: issues_found
---

# Phase 26: Code Review Report

**Reviewed:** 2026-02-12T08:48:00Z
**Depth:** standard
**Files Reviewed:** 30
**Status:** issues_found

## Summary

The source-row query uses parameterized DuckDB predicates and removes the reserved ordinal before returning rows, and the backend/UI tests pass. However, the new investigation path has a production scoping failure for bound inputs, compare editing can retain values the user cleared, and rerun status is based on only one finding category.

## Critical Issues

### CR-01: Source-row lookup does not resolve the run's actual expected snapshot and can select the wrong reference

**File:** `src/backend/server/handlers_findings.go:176-211`

**Issue:** `run.InputDatasetID` is assigned to the canonical bound dataset in `runWorkflow`, while `run.Provenance.Snapshots` stores the raw captured input dataset. The expected-side loop only matches the canonical ID against the raw snapshot map, so normal runs with binding/mapping leave `paths["expected"]` empty and return `expected source snapshot not found`. Independently, the actual-side loop iterates all `ReferenceInputs` and chooses the first reference with a dataset, rather than resolving the reference input used by the compare step. With multiple references, a caller can receive rows from a different run input under `actual:*` IDs.

**Fix:** Resolve the expected path directly from the primary contract key in `run.Provenance.Snapshots` (or `run.InputFiles`), and resolve the compare step's `params.input` to that exact reference contract before loading its provenance snapshot. Do not choose an arbitrary reference by map iteration order; reject the request if the compare step input cannot be resolved.

## Warnings

### WR-01: Clearing compare key/field options does not remove the persisted value

**File:** `src/ui/src/views/transform/CompareOptions.tsx:23-63`

**Issue:** `compareParamsPatch` spreads each original row into `preserved`, then `normalizationPatch`/`fieldPatch` only writes non-empty edited values. If a user clears an existing `cast`, `normalization`, tolerance, or expression field, the empty UI value contributes no replacement and the old property remains in the saved params. The editor therefore reports a successful save while silently retaining configuration the user removed.

**Fix:** Build each edited row from the current UI state and explicitly delete cleared optional properties, or copy only unknown properties and overwrite/delete every known editable property. Add tests for clearing each existing optional value.

### WR-02: Rerun status says “Cleared” when discrepancy findings disappear but other findings remain

**File:** `src/ui/src/views/workflow/CompareView.tsx:45-48`

**Issue:** The `Cleared` branch checks only `summary.discrepant === 0`. A rerun can have zero value discrepancies while still having missing, unexpected, duplicate-key, or tolerated findings; the UI then claims the comparison was cleared despite remaining findings. The status also does not compare the selected finding or all summary categories.

**Fix:** Define cleared from the complete finding state (all relevant categories are zero, or the selected finding is absent from a fetched rerun result). Otherwise report `Changed`/`Still present` based on the full category vector or exact finding identity. Add a regression test for a rerun with `discrepant: 0` and `missing > 0`.

---

_Reviewed: 2026-02-12T08:48:00Z_
_Reviewer: Claude (gsd-code-reviewer)_
_Depth: standard_
