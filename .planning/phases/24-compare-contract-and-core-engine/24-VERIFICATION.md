---
phase: 24-compare-contract-and-core-engine
verified: 2026-12-16T20:52:00+10:00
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
  - "examples/sample-compare/README.md"
  - "examples/sample-compare/customers.recipe.yaml"
  - "examples/sample-compare/legacy-customers.csv"
  - "examples/sample-compare/replacement-customers.csv"
  - "src/backend/catalog/catalog.go"
  - "src/backend/catalog/compare_validate_test.go"
  - "src/backend/catalog/validate.go"
  - "src/backend/domain/dataset.go"
  - "src/backend/domain/run.go"
  - "src/backend/domain/step.go"
  - "src/backend/duckdb/combine.go"
  - "src/backend/duckdb/combine_test.go"
  - "src/backend/duckdb/compare.go"
  - "src/backend/duckdb/compare_test.go"
  - "src/backend/duckdb/preview.go"
  - "src/backend/duckdb/preview_test.go"
  - "src/backend/duckdb/shape.go"
  - "src/backend/duckdb/snapshot.go"
  - "src/backend/duckdb/snapshot_export.go"
  - "src/backend/duckdb/sqlstep.go"
  - "src/backend/duckdb/sqlstep_test.go"
  - "src/backend/duckdb/stage.go"
  - "src/backend/duckdb/transform.go"
  - "src/backend/duckdb/transform_test.go"
  - "src/backend/server/bounded_execution.go"
  - "src/backend/server/compare_parity_test.go"
  - "src/backend/server/compare_test.go"
  - "src/backend/server/datasets.go"
  - "src/backend/server/handlers_materialize.go"
  - "src/backend/server/handlers_runs.go"
  - "src/backend/server/run_binding.go"
  - "src/backend/server/run_binding_test.go"
  - "src/backend/transform/transform.go"
  - "src/backend/workflow/compare_plan_test.go"
  - "src/backend/workflow/plan.go"
  - "src/ui/src/types/index.ts"
  - "src/ui/src/views/TransformView.tsx"
  - "src/ui/src/views/transform/spec.ts"
  - "src/ui/src/views/workflow/stepText.ts"
covered_digest: "v4:sha256:00ac20e7fc0dae53e6e6021cba835229d29b2bb3bdd7d73ea8696f4263acce04"
behavior_unverified: 0
overrides_applied: 0
decision_coverage:
  honored: 17
  total: 17
  not_honored: []
---

# Phase 24: Compare Contract and Core Engine Verification Report

**Phase Goal:** Users can define and run a deterministic compare step that transforms, matches, classifies, and compares two differently structured datasets with explicit typed policies.

**Verified:** 2026-12-16T20:52:00+10:00
**Status:** passed
**Re-verification:** No — initial verification

## Goal Achievement

### Observable Truths

| # | Truth | Status | Evidence |
|---|---|---|---|
| 1 | A workflow.v1 recipe can name one declared reference input and run compare through the shared runner. | ✓ VERIFIED | `OpCompare`, catalog validation, planner binding, and server compare execution; focused Go tests pass. |
| 2 | Ordered inline `reference_steps` prepare only the bound reference without a second workflow/DAG. | ✓ VERIFIED | Structural validation and runtime rejection tests for input/dataset, nested, multi-input, and nondeterministic steps. |
| 3 | Compare replaces the pipeline dataset with a deterministic findings relation while preserving expected/reference direction. | ✓ VERIFIED | `applyCompare` publishes findings via `sqlDataset`; production parity fixture passes. |
| 4 | The flagship migration fixture produces match, discrepancy, missing, and unexpected outcomes through the production runner. | ✓ VERIFIED | `TestCompareDesktopHeadlessParity` exercises non-vacuous findings and summaries. |
| 5 | Matches are suppressed by default, tolerated rows are included, and `include_matches` adds matches without changing direction. | ✓ VERIFIED | `TestCompareIncludeMatchesIsAnOutputOnlyOption` and summary invariance tests pass. |
| 6 | Composite keys map positionally and only declared trim/case/cast policies normalize keys. | ✓ VERIFIED | Compare SQL/compiler and normalization tests pass. |
| 7 | Renamed fields and per-side expressions compare typed values without lossy universal text conversion. | ✓ VERIFIED | Typed field mapping, tagged display values, expression validation, and type tests pass. |
| 8 | Absolute/relative tolerance uses the declared formula and boundary classifications are tolerated vs different. | ✓ VERIFIED | `TestCompareRelativeToleranceBoundary` passes. |
| 9 | Every source row is classified once; duplicate/null groups are preclassified and never multiply through matching. | ✓ VERIFIED | Duplicate/null profile CTEs, single-group finding tests, and classification tests pass. |
| 10 | Finding output has a total deterministic order independent of scan/map order. | ✓ VERIFIED | Explicit category/key/field/source-ID ordering plus repeated-run parity assertions pass. |
| 11 | Duplicate findings carry complete group row counts and source-ID sets; non-group rows carry null row counts. | ✓ VERIFIED | Duplicate-group integration tests and finding schema in `compare.go`. |
| 12 | Null/decimal/ID/date semantics are typed as specified. | ✓ VERIFIED | `TestCompareRejectsIncompatibleAndNaiveTemporalTypes` and typed comparison tests pass. |
| 13 | Incompatible same-name types are rejected with field and both types; integer-to-decimal widening is accepted. | ✓ VERIFIED | Post-binding type validation and focused tests pass. |
| 14 | Naive timestamps require an explicit timezone policy before SQL execution. | ✓ VERIFIED | Temporal provenance validation and rejection/acceptance tests pass. |
| 15 | Default output and `include_matches` behavior are asserted while summary counts remain invariant. | ✓ VERIFIED | `CompareSummary` forces match visibility for metadata and tests compare both modes. |
| 16 | CompareSummary is attached by step while findings remain the composable pipeline dataset. | ✓ VERIFIED | Run/materialize metadata wiring and following-step retention test pass. |
| 17 | Preview and execution use the same bound snapshot/compiler path and do not publish temporary reference outputs. | ✓ VERIFIED | Materialize path invokes compare binding/compiler; preview/integration tests pass. |
| 18 | Desktop HTTP and headless execution produce identical ordered findings, IDs, and summaries. | ✓ VERIFIED | `TestCompareDesktopHeadlessParity` passes, including repeated identical runs. |
| 19 | The parity oracle is non-vacuous and covers renamed keys, transforms, tolerance, missing/unexpected, duplicates/nulls, and repeated snapshots. | ✓ VERIFIED | Fixture assertions require all relevant summary categories and compare repeated outputs. |
| 20 | Documentation describes compare as a shared normal workflow step and excludes Phase 25 features. | ✓ VERIFIED | `docs/guides/headless.md` and `docs/architecture/overview.md` state the Phase 24 boundary. |

**Score:** 20/20 truths verified

## Required Artifacts

All declared artifacts passed existence/substantiveness checks via `verify.artifacts`, and manual wiring review confirmed use in the production path.

| Artifact group | Status | Details |
|---|---|---|
| Contract/catalog/planner artifacts | ✓ VERIFIED | `step.go`, `catalog.go`, `validate.go`, `plan.go` implement and wire compare. |
| DuckDB compare/staging artifacts | ✓ VERIFIED | `compare.go`, `dataset.go`, `stage.go`, and tests provide typed SQL, lineage, and deterministic findings. |
| Run/binding/preview artifacts | ✓ VERIFIED | `run.go`, `run_binding.go`, `bounded_execution.go`, and `handlers_materialize.go` carry summaries and shared execution. |
| Parity/docs artifacts | ✓ VERIFIED | parity test and both docs exist and are substantive. |

## Key Link Verification

| From | To | Via | Status | Details |
|---|---|---|---|---|
| catalog/validate.go | workflow/plan.go | compare validation and named-reference planning | ✓ WIRED | Catalog validates `compare`; planner classifies/binds named reference. |
| server/bounded_execution.go | duckdb/compare.go | shared snapshot transform path | ✓ WIRED | `applyCompare` calls `CompareRelation` and `CompareSummary`, then publishes snapshot. |
| compare tests | compare.go | production acceptance fixtures | ✓ WIRED | Server and DuckDB tests invoke the compiler/runner paths. |
| compare.go | sqlexpr.go | expression validation/compiler seam | ✓ WIRED | `CheckSQLExpression` validates per-side expressions; transform seam is used by reference steps. |
| compare.go | domain/dataset.go | source identity projections | ✓ WIRED | Compare requires verified `sourceOrdinal` metadata and projects side-qualified IDs. |
| run_binding.go | bounded_execution.go | bound IDs and scoped preparation | ✓ WIRED | Binding resolves declared dataset IDs consumed by `applyCompare`. |
| bounded_execution.go | domain/run.go | summary attachment | ✓ WIRED | Serialized `compareSummary` is attached to run metadata by step ID. |
| handlers_materialize.go | compare.go | preview/run shared compiler | ✓ WIRED | Materialization preview invokes the same compare execution path and returns summary. |
| stage.go | validate/compare | temporal provenance | ✓ WIRED | Staging emits temporal metadata consumed by compare type validation. |
| compare_parity_test.go | recipe parity harness/run.go | lifecycle and summary equality | ✓ WIRED | Uses lifecycle HTTP helpers, `RunHeadlessInputs`, ordered rows, and `CompareSummaries`. |

## Data-Flow Trace (Level 4)

| Artifact | Data variable | Source | Produces real data | Status |
|---|---|---|---|---|
| `compare.go` | expected/actual rows | immutable snapshot paths bound from workflow inputs | Yes | ✓ FLOWING |
| `compare.go` | findings relation | DuckDB CTE/profile/join/unpivot pipeline | Yes | ✓ FLOWING |
| `bounded_execution.go` | findings dataset | published DuckDB snapshot from compare relation | Yes | ✓ FLOWING |
| `run.go` | CompareSummary | unfiltered compare relation and key/field metadata | Yes | ✓ FLOWING |
| `compare_parity_test.go` | parity rows/summary | desktop HTTP and headless production runs | Yes | ✓ FLOWING |

## Behavioral Spot-Checks

| Behavior | Command | Result | Status |
|---|---|---|---|
| Focused compare contract/engine/server tests | `go test ./src/backend/catalog ./src/backend/workflow ./src/backend/duckdb ./src/backend/server -run 'TestCompare' -count=1` | All packages passed | ✓ PASS |
| Build and static Go checks | `go build ./...` and `go vet ./...` | Both exited 0 | ✓ PASS |
| Full Go regression suite | `go test ./...` | All tests passed | ✓ PASS |
| UI lint and tests | `npm run lint && npm test` | 41 files / 188 tests passed | ✓ PASS |

## Probe Execution

No phase-declared or conventional `scripts/*/tests/probe-*.sh` probes were found; not applicable.

## Requirements Coverage

| Requirement | Source plan | Description | Status | Evidence |
|---|---|---|---|---|
| CMP-01 | 24-01 | Named reference compare step in workflow.v1 | ✓ SATISFIED | Contract, planner, runner, and tests. |
| CMP-02 | 24-01 | Ordered inline reference preparation | ✓ SATISFIED | Validation/runtime bounded reference-step tests. |
| CMP-03 | 24-02 | Positional composite key mapping | ✓ SATISFIED | Compare normalization/integration tests. |
| CMP-04 | 24-02 | Explicit key normalization only | ✓ SATISFIED | Normalization and SQL tests. |
| CMP-05 | 24-02 | Renamed fields and transforms | ✓ SATISFIED | Field mapping/expression tests. |
| CMP-06 | 24-02 | Absolute/relative tolerance | ✓ SATISFIED | Boundary and classification tests. |
| CMP-07 | 24-02 | Exactly-once classification, duplicate/null safety | ✓ SATISFIED | Duplicate-group and classification tests. |
| CMP-08 | 24-03 | Typed and temporal semantics | ✓ SATISFIED | Type, null/date/decimal/ID/timezone tests. |
| CMP-09 | 24-04 | Desktop/headless parity | ✓ SATISFIED | Non-vacuous repeated parity test. |

No phase-mapped requirement is orphaned from the plans; all nine CMP IDs are accounted for.

## Decision Coverage

The decision coverage gate reported **17/17 decisions honored**, with no unhonored decisions.

## Test Quality Audit

| Test scope | Active | Skipped | Circular | Assertion level | Verdict |
|---|---:|---:|---:|---|---|
| Compare catalog/workflow/DuckDB/server tests | Yes | 0 found | 0 found | Value/behavioral | ✓ PASS |
| Desktop/headless parity fixture | Yes | 0 found | 0 found | Behavioral equality and value-level summary assertions | ✓ PASS |

No disabled requirement-linked tests or circular expected-value generators were found.

## Anti-Patterns Found

No blocker anti-patterns, unreferenced `TBD`/`FIXME`/`XXX` markers, or implementation stubs were found in the covered implementation files. The planned raw-key columns were intentionally removed by user decision and are deferred to Phase 25/FND-01, outside this phase's success criteria.

## Human Verification Required

N/A — infrastructure/foundation phase with no user-facing elements. All acceptance criteria are verifiable programmatically.

## Gaps Summary

None. Phase 24's four roadmap success criteria and CMP-01 through CMP-09 are implemented, wired through the shared runner, and supported by passing focused and repository-wide checks. Raw-key finding columns are explicitly a Phase 25 responsibility per the post-completion amendment and do not block Phase 24.

---

_Verified: 2026-12-16T20:52:00+10:00_
_Verifier: Claude (gsd-verifier)_
