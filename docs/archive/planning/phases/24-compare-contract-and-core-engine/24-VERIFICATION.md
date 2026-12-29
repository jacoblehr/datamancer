---
phase: 24-compare-contract-and-core-engine
verified: 2026-12-18T03:47:51Z
status: passed
score: 20/20 must-haves verified
covered_files:
  - ".planning/phases/24-compare-contract-and-core-engine/24-01-PLAN.md"
  - ".planning/phases/24-compare-contract-and-core-engine/24-01-SUMMARY.md"
  - ".planning/phases/24-compare-contract-and-core-engine/24-02-PLAN.md"
  - ".planning/phases/24-compare-contract-and-core-engine/24-02-SUMMARY.md"
  - ".planning/phases/24-compare-contract-and-core-engine/24-03-PLAN.md"
  - ".planning/phases/24-compare-contract-and-core-engine/24-03-SUMMARY.md"
  - ".planning/phases/24-compare-contract-and-core-engine/24-04-PLAN.md"
  - ".planning/phases/24-compare-contract-and-core-engine/24-04-SUMMARY.md"
  - "docs/architecture/overview.md"
  - "docs/guides/headless.md"
  - "src/backend/catalog/compare_validate_test.go"
  - "src/backend/catalog/validate.go"
  - "src/backend/domain/dataset.go"
  - "src/backend/domain/run.go"
  - "src/backend/duckdb/compare.go"
  - "src/backend/duckdb/compare_test.go"
  - "src/backend/duckdb/snapshot.go"
  - "src/backend/duckdb/stage.go"
  - "src/backend/duckdb/stage_test.go"
  - "src/backend/server/bounded_execution.go"
  - "src/backend/server/compare_parity_test.go"
  - "src/backend/server/compare_test.go"
  - "src/backend/server/handlers_materialize.go"
  - "src/backend/server/handlers_runs.go"
  - "src/backend/server/run_binding.go"
  - "src/backend/workflow/compare_plan_test.go"
  - "src/backend/workflow/plan.go"
  - "src/ui/src/api/__tests__/compareFindings.test.ts"
  - "src/ui/src/api/workflow.ts"
  - "src/ui/src/types/index.ts"
  - "src/ui/src/views/TransformView.tsx"
  - "src/ui/src/views/workflow/CompareView.test.tsx"
  - "src/ui/src/views/workflow/CompareView.tsx"
  - "src/ui/src/views/workflow/compareFindings.ts"
covered_digest: "v4:sha256:34291e1afca0a7af804931720efbc94c8b9146048838854c56013f9458426227"
behavior_unverified: 0
overrides_applied: 0
re_verification:
  previous_status: passed
  previous_score: 20/20
  gaps_closed: []
  gaps_remaining: []
  regressions: []
decision_coverage:
  honored: 17
  total: 17
  not_honored: []
---

# Phase 24: Compare Contract and Core Engine Verification Report

**Phase Goal:** Users can define and run a deterministic compare step that transforms, matches, classifies, and compares two differently structured datasets with explicit typed policies.

**Verified:** 2026-12-18T03:47:51Z
**Status:** passed
**Re-verification:** Yes — prior report was stale because Phase 25/26 changed covered compare sources and validate-phase added CMP-08 tests.

## Re-verification Scope

The previous report was stale, not failed. This pass rechecked the Phase 24 contract after later changes to compare execution, snapshots, run metadata, parity handling, and the desktop findings path. It also included the four new CMP-08 tests added by validate-phase and confirmed the previously reviewed UI snake_case/camelCase defect is fixed by workflow-boundary normalization (`ddfa039`, `2214259`).

## Goal Achievement

### Observable Truths

| # | Truth | Status | Evidence |
|---|---|---|---|
| 1 | A workflow.v1 recipe can name one declared reference input and run compare through the shared runner. | ✓ VERIFIED | `OpCompare`, catalog validation, planner reference classification, and bounded server dispatch are wired; targeted CMP-01 tests pass. |
| 2 | Ordered inline `reference_steps` prepare only the bound reference without a second workflow/DAG. | ✓ VERIFIED | Structural validation rejects nested/multi-input/unsafe shapes; lineage-boundary and reference-provenance tests pass. |
| 3 | Compare replaces the pipeline dataset with a deterministic findings relation while preserving expected/reference direction. | ✓ VERIFIED | `applyCompare` calls `CompareRelation`, materializes findings, and the SQL direction/parity tests pass. |
| 4 | The flagship migration fixture produces match, discrepancy, missing, and unexpected outcomes through the production runner. | ✓ VERIFIED | `TestCompareDesktopHeadlessParity` is non-vacuous and asserts the relevant summary categories. |
| 5 | Matches are suppressed by default, tolerated rows are included, and `include_matches` adds matches without changing direction. | ✓ VERIFIED | `TestCompareIncludeMatchesIsAnOutputOnlyOption` and summary-invariance tests pass. |
| 6 | Composite keys map positionally and only declared trim/case/cast policies normalize keys. | ✓ VERIFIED | Composite normalization, unsafe cast, catalog, and SQL tests pass. |
| 7 | Renamed fields and per-side expressions compare typed values without lossy universal text conversion. | ✓ VERIFIED | Field mappings use checked expressions; tagged values retain type metadata and typed tests pass. |
| 8 | Absolute/relative tolerance uses the declared formula and boundary classifications are tolerated vs different. | ✓ VERIFIED | `TestCompareRelativeToleranceBoundary` passes for exact boundary and outside values. |
| 9 | Every source row is classified once; duplicate/null groups are preclassified and never multiply through matching. | ✓ VERIFIED | Duplicate/null profile CTEs, valid-key join, single-group findings, and classification tests pass. |
| 10 | Finding output has a total deterministic order independent of scan/map order. | ✓ VERIFIED | Explicit category/key/field/source-ID ordering plus repeated parity output passes. |
| 11 | Duplicate findings carry complete group row counts and source-ID sets; non-group rows carry null row counts. | ✓ VERIFIED | Duplicate-group integration test and finding schema assertions pass. |
| 12 | Null/decimal/ID/date semantics are typed as specified. | ✓ VERIFIED | `TestCompareTypedNullAndEmptyString`, `TestCompareExactDecimals`, `TestCompareIDsStayText`, and `TestCompareCalendarDates` all pass. |
| 13 | Incompatible same-name types are rejected with field and both types; integer-to-decimal widening is accepted. | ✓ VERIFIED | Post-binding type validation and `TestCompareRejectsIncompatibleAndNaiveTemporalTypes` pass. |
| 14 | Naive timestamps require an explicit timezone policy before SQL execution. | ✓ VERIFIED | Temporal provenance validation rejects undeclared naive timestamps and accepts declared timezone policy. |
| 15 | Default output and `include_matches` behavior are asserted while summary counts remain invariant. | ✓ VERIFIED | `CompareSummary` compiles with matches enabled independently of findings output; invariance tests pass. |
| 16 | CompareSummary is attached by step while findings remain the composable pipeline dataset. | ✓ VERIFIED | Run metadata attachment and following-step summary-retention tests pass. |
| 17 | Preview and execution use the same bound snapshot/compiler path and do not publish temporary reference outputs. | ✓ VERIFIED | Materialize and run paths consume the same compare preparation/compiler and preview integration tests pass. |
| 18 | Desktop HTTP and headless execution produce identical ordered findings, IDs, and summaries. | ✓ VERIFIED | `TestCompareDesktopHeadlessParity` passes. |
| 19 | The parity oracle is non-vacuous and covers renamed keys, transforms, tolerance, missing/unexpected, duplicates/nulls, and repeated snapshots. | ✓ VERIFIED | The fixture asserts all listed categories, stable IDs, repeated findings, and byte-identical repeated exports. |
| 20 | Documentation describes compare as a shared normal workflow step and excludes Phase 25 features. | ✓ VERIFIED | Headless and architecture docs preserve the Phase 24 boundary. |

**Score:** 20/20 truths verified

## Required Artifacts

| Artifact Group | Status | Details |
|---|---|---|
| Contract/catalog/planner | ✓ VERIFIED | `step.go`, `catalog.go`, `validate.go`, and `plan.go` are substantive and wired through targeted tests. |
| DuckDB compare/staging | ✓ VERIFIED | `compare.go`, `dataset.go`, `stage.go`, and tests implement typed duplicate-safe comparison and stable lineage. |
| Run/binding/preview | ✓ VERIFIED | `run.go`, `run_binding.go`, `bounded_execution.go`, and `handlers_materialize.go` carry shared execution and summaries. |
| Parity/docs/UI boundary | ✓ VERIFIED | Parity fixture, docs, and findings normalization are substantive and covered by tests. |

`verify.artifacts` reported all declared artifacts present and substantive: 20/20 across the four plans.

## Key Link Verification

| From | To | Via | Status | Details |
|---|---|---|---|---|
| `catalog/validate.go` | `workflow/plan.go` | compare validation and named-reference planning | ✓ WIRED | `compare` validation and `OpCompare` reference classification are present and exercised. |
| `server/bounded_execution.go` | `duckdb/compare.go` | shared snapshot transform path | ✓ WIRED | `applyCompare` invokes `CompareRelation` and `CompareSummary`, then publishes findings. |
| `compare tests` | `duckdb/compare.go` | production acceptance fixtures | ✓ WIRED | DuckDB/server tests execute the compiler and production runner paths. |
| `compare.go` | `sqlexpr.go` | expression validation/compiler seam | ✓ WIRED | `CheckSQLExpression` is called for both per-side expressions. |
| `compare.go` | `domain/dataset.go` | source identity projections | ✓ WIRED | Compare requires verified persisted source ordinals and projects side-qualified IDs. |
| `run_binding.go` | `bounded_execution.go` | bound IDs and scoped preparation | ✓ WIRED | Declared bindings resolve the datasets consumed by `applyCompare`. |
| `bounded_execution.go` | `domain/run.go` | summary attachment | ✓ WIRED | Serialized summary metadata is attached to the outer compare step. |
| `handlers_materialize.go` | `compare.go` | preview/run shared compiler | ✓ WIRED | Preview reads the same compare metadata produced by execution. |
| `stage.go` | compare validation | temporal provenance | ✓ WIRED | Staging metadata is consumed by naive-timestamp validation. |
| `compare_parity_test.go` | lifecycle/headless harness and `domain/run.go` | ordered findings and summary equality | ✓ WIRED | The parity fixture uses both caller surfaces and compares findings plus summaries. |

The generic key-link query was not authoritative for these cross-file links (it returned false because it searched target path text rather than symbols); manual source tracing and passing integration tests establish the links above.

## Data-Flow Trace (Level 4)

| Artifact | Data Variable | Source | Produces Real Data | Status |
|---|---|---|---|---|
| `compare.go` | expected/actual rows | bound immutable snapshots | Yes | ✓ FLOWING |
| `compare.go` | findings relation | DuckDB duplicate-profile, join, and field-classification CTEs | Yes | ✓ FLOWING |
| `bounded_execution.go` | findings dataset | materialized DuckDB compare relation | Yes | ✓ FLOWING |
| `run.go` | CompareSummary | unfiltered compare relation and bound column metadata | Yes | ✓ FLOWING |
| `workflowApi` / `CompareView` | finding metadata and source IDs | findings endpoint response normalized at API boundary | Yes | ✓ FLOWING |

## Behavioral Spot-Checks

| Behavior | Command | Result | Status |
|---|---|---|---|
| CMP-01 targeted tests | `go test ./src/backend/workflow ./src/backend/server -run 'TestComparePlanUsesOneDeclaredReference|TestCompareReferenceProvenanceUsesDeclaredInput|TestRunWithReferenceInput' -count=1` | Go packages passed | ✓ PASS |
| CMP-02 targeted tests | `go test ./src/backend/catalog ./src/backend/server -run 'TestCompareValidationRejectsUnsafeShapes|TestCompareDesktopHeadlessParity|TestCompareTracerCacheKeyIncludesReferencePreparation|TestCompareCacheIdentityIncludesReferencePolicy' -count=1` | Go packages passed | ✓ PASS |
| CMP-03/CMP-04 targeted tests | `go test ./src/backend/duckdb -run 'TestCompareCompositeKeyNormalization|TestCompareRejectsUnsafeKeyCast|TestCompareSQLQuotesIdentifiersAndKeepsDirection' -count=1` | Package passed | ✓ PASS |
| CMP-05/CMP-06/CMP-07 targeted tests | Validation command groups from `24-VALIDATION.md` | All groups passed | ✓ PASS |
| CMP-08 typed semantics | `go test ./src/backend/catalog ./src/backend/duckdb -run 'TestCompareTypedNullAndEmptyString|TestCompareExactDecimals|TestCompareIDsStayText|TestCompareCalendarDates|TestCompareRejectsIncompatibleAndNaiveTemporalTypes|TestCompareTypeValidationStructural' -count=1` | 6 tests passed | ✓ PASS |
| CMP-09 parity | `go test ./src/backend/server -run TestCompareDesktopHeadlessParity -count=1` | Package passed | ✓ PASS |
| Full backend regression | `make test` | `go test ./...` passed | ✓ PASS |
| Build/static checks | `go build ./... && go vet ./...` | Both exited 0 | ✓ PASS |
| UI regression | `npm run lint && npm test` | 47 files / 230 tests passed | ✓ PASS |

## Probe Execution

No phase-declared or conventional `scripts/*/tests/probe-*.sh` probes were found; not applicable.

## Requirements Coverage

| Requirement | Source Plan | Description | Status | Evidence |
|---|---|---|---|---|
| CMP-01 | 24-01 | Named reference compare step in workflow.v1 | ✓ SATISFIED | Planner, binding, runner, and tests. |
| CMP-02 | 24-01 | Ordered inline reference preparation | ✓ SATISFIED | Structural/runtime rejection and provenance tests. |
| CMP-03 | 24-02 | Positional composite key mapping | ✓ SATISFIED | Normalization and integration tests. |
| CMP-04 | 24-02 | Explicit key normalization only | ✓ SATISFIED | Catalog, SQL, and normalization tests. |
| CMP-05 | 24-02 | Renamed fields and transforms | ✓ SATISFIED | Checked per-side expressions and parity fixture. |
| CMP-06 | 24-02 | Absolute/relative tolerance | ✓ SATISFIED | Boundary classification test. |
| CMP-07 | 24-02 | Exactly-once classification and duplicate/null safety | ✓ SATISFIED | Duplicate-group and classification tests. |
| CMP-08 | 24-03 | Typed and temporal semantics | ✓ SATISFIED | Four validate-phase typed tests plus incompatible/temporal tests. |
| CMP-09 | 24-04 | Desktop/headless parity | ✓ SATISFIED | Non-vacuous repeated parity test. |

All nine phase requirements are declared by the plans and mapped in `REQUIREMENTS.md`; none are orphaned.

## Decision Coverage

The decision coverage gate reported **17/17 decisions honored**, with no unhonored decisions.

## Test Quality Audit

| Test Scope | Active | Skipped | Circular | Assertion Level | Verdict |
|---|---:|---:|---:|---|---|
| Compare catalog/workflow/DuckDB/server tests | Yes | 0 found | 0 found | Value and behavioral | ✓ PASS |
| CMP-08 validation tests | Yes | 0 found | 0 found | Value-level typed classification/rejection | ✓ PASS |
| Desktop/headless parity fixture | Yes | 0 found | 0 found | Behavioral equality and summary/value assertions | ✓ PASS |
| UI findings normalization and CompareView tests | Yes | 0 found | 0 found | Wire-shape, source-ID, and rendering behavior | ✓ PASS |

No disabled requirement-linked tests or circular expected-value generators were found.

## Anti-Patterns Found

No blocker anti-patterns, unreferenced `TBD`/`FIXME`/`XXX` markers, or implementation stubs were found in the covered implementation files. `placeholder` strings in `TransformView.tsx` are ordinary input hints, not placeholder implementations.

## Advisory (New Scope, Unevidenced)

None. Re-verification introduced no unevidenced blocker findings.

## Human Verification Required

N/A — infrastructure/foundation phase with no user-facing elements. All Phase 24 acceptance criteria are verified programmatically; the later UI changes were covered by automated wire-shape and component tests.

## Gaps Summary

None. Phase 24 remains achieved after later Phase 25/26 changes and validate-phase additions. The prior UI snake_case/camelCase mismatch is resolved by normalizing backend wire-format finding metadata at `src/ui/src/api/workflow.ts`, with tests confirming field-result rendering and source-row requests.

---

_Verified: 2026-12-18T03:47:51Z_
_Verifier: Claude (gsd-verifier)_
