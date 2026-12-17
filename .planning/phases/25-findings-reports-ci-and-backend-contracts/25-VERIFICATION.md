---
phase: 25-findings-reports-ci-and-backend-contracts
verified: 2026-12-17T22:15:00Z
status: passed
score: 4/4 must-haves verified
covered_files:
  - .planning/phases/25-findings-reports-ci-and-backend-contracts/25-01-PLAN.md
  - .planning/phases/25-findings-reports-ci-and-backend-contracts/25-01-SUMMARY.md
  - .planning/phases/25-findings-reports-ci-and-backend-contracts/25-02-PLAN.md
  - .planning/phases/25-findings-reports-ci-and-backend-contracts/25-02-SUMMARY.md
  - .planning/phases/25-findings-reports-ci-and-backend-contracts/25-03-PLAN.md
  - .planning/phases/25-findings-reports-ci-and-backend-contracts/25-03-SUMMARY.md
  - .planning/phases/25-findings-reports-ci-and-backend-contracts/25-SECURITY.md
  - .planning/phases/25-findings-reports-ci-and-backend-contracts/25-VALIDATION.md
  - src/backend/domain/run.go
  - src/backend/duckdb/compare.go
  - src/backend/duckdb/findings_query.go
  - src/backend/duckdb/findings_query_edge_test.go
  - src/backend/duckdb/findings_query_test.go
  - src/backend/exporter/findings.go
  - src/backend/main.go
  - src/backend/main_test.go
  - src/backend/report/compare_test.go
  - src/backend/report/report.go
  - src/backend/server/bounded_execution.go
  - src/backend/server/findings_export_test.go
  - src/backend/server/findings_gate_test.go
  - src/backend/server/handlers_findings.go
  - src/backend/server/handlers_report.go
  - src/backend/server/handlers_runs.go
  - src/backend/server/maintenance.go
  - src/backend/server/run_provenance.go
covered_digest: "v4:sha256:e2c441e7183f23bcd41553effda31aaa083c5864c5fbc6e9cc743ba3e9c876ac"
behavior_unverified: 0
overrides_applied: 0
re_verification:
  previous_status: passed
  previous_score: 4/4
  gaps_closed: []
  gaps_remaining: []
  regressions: []
advisory: []
decision_coverage:
  honored: 7
  total: 7
  not_honored: []
---

# Phase 25: Findings, Reports, CI, and Backend Contracts Verification Report

**Phase Goal:** Users and automation can retain, inspect, export, and gate authoritative comparison findings without losing them on failed runs.

**Verified:** 2026-12-17T22:15:00Z
**Status:** passed
**Re-verification:** Yes — refreshed after test-only Nyquist additions.

## Goal Achievement

### Observable Truths

| # | Truth | Status | Evidence |
|---|---|---|---|
| 1 | Users can inspect authoritative discrepancy rows and complete run summaries through bounded run/compare-step queries. | ✓ VERIFIED | `findings_query.go` resolves persisted Parquet evidence with bounded, canonical filtering; `handlers_findings.go` scopes lookup through `run.CompareSummaries[stepID]`. New null-key, partial-key, pagination, decimal, empty-page, and value-budget tests passed, together with the backend suite. |
| 2 | Identical authoritative findings can be exported as complete streamed CSV/JSON and a bounded self-contained HTML report with policy and fingerprints. | ✓ VERIFIED | `exporter/findings.go` and the findings routes use saved snapshots and fixed projections; report assembly uses persisted summaries and bounded category samples. New zero-row/date export and report-total/escaping/determinism tests passed. |
| 3 | Configured finding categories cause exit 3 only after durable findings publication, while failed runs remain queryable and no report is implicit. | ✓ VERIFIED | `handlers_runs.go` persists compare metadata before the typed finding gate; `main.go` maps only that gate to exit 3. The new CLI redaction/no-report test and gate policy/attribution tests passed. |
| 4 | History, replay, retention, backup/restore, and run comparison preserve each compare step's findings without cross-run overwrite. | ✓ VERIFIED | Replay tests assert distinct findings references and independent query/export results; cleanup and backup/restore tests keep findings queryable. The new backup/restore and replay lifecycle tests passed. |

**Score:** 4/4 truths verified.

## Required Artifacts

| Artifact | Expected | Status | Details |
|---|---|---|---|
| `src/backend/domain/run.go` | Per-step summary, findings, and gate metadata | ✓ VERIFIED | Exists, substantive, and used by lifecycle/query paths. |
| `src/backend/duckdb/compare.go` | Authoritative raw-key findings relation | ✓ VERIFIED | Exists, substantive, and feeds persisted findings snapshots. |
| `src/backend/duckdb/findings_query.go` | Bounded deterministic findings query | ✓ VERIFIED | Exists, substantive, and used by HTTP query/report paths. |
| `src/backend/server/handlers_findings.go` | Run/step-scoped query and exports | ✓ VERIFIED | Exists, substantive, and resolves artifacts through run metadata. |
| `src/backend/exporter/findings.go` | Canonical CSV/JSON encoders | ✓ VERIFIED | Fixed projection and typed deterministic formatting. |
| `src/backend/report/report.go` | Escaped bounded HTML report | ✓ VERIFIED | Self-contained template with category allocation and omission labels. |
| `src/backend/server/handlers_report.go` | Report assembly from saved findings | ✓ VERIFIED | Uses authoritative per-step snapshots and totals. |
| `src/backend/server/handlers_runs.go` | Publish-before-gate lifecycle | ✓ VERIFIED | Persists compare metadata before gate failure and salts replay publication by run ID. |
| `src/backend/main.go` | Exit-3 mapping and concise gate output | ✓ VERIFIED | Typed finding gate is distinct from operational failures. |
| `src/backend/server/maintenance.go` | Findings retention roots | ✓ VERIFIED | Findings references are retained for successful and failed runs. |

## Key Link Verification

| From | To | Via | Status | Details |
|---|---|---|---|---|
| `bounded_execution.go` | `handlers_runs.go` | Compare output metadata is materialized and attached to the run before continuation/gating. | ✓ WIRED | `runWorkflow` consumes compare metadata from the compare result and persists the findings reference before gate evaluation. |
| `handlers_findings.go` | `domain/run.go` | Run ID plus compare step ID resolves the saved findings dataset. | ✓ WIRED | Handler loads the run and selects `CompareSummaries[stepID]`; it does not accept an arbitrary dataset ID. |
| `findings_query.go` | `compare.go` | Persisted findings columns and canonical tuple drive bounded queries. | ✓ WIRED | Query validates persisted schema columns, binds values, and orders by the canonical compare tuple used by the compare relation. |
| `handlers_report.go` | `report.go` | Prepared compare sections are rendered by the self-contained report writer. | ✓ WIRED | Compare sections are assembled deterministically before template rendering. |
| `handlers_findings.go` | `exporter/findings.go` | Saved findings snapshot rows are streamed through fixed encoders. | ✓ WIRED | CSV/JSON routes resolve the saved artifact and call `StreamFindings`. |
| `handlers_runs.go` | `main.go` | Typed finding gate maps to exit code 3. | ✓ WIRED | `runExitCode` recognizes `IsFindingGate` without conflating runtime errors. |
| `handlers_runs.go` | `maintenance.go` | Per-step findings references are GC roots. | ✓ WIRED | Retention includes non-empty `FindingsDataset` references, including failed runs. |
| `run_provenance.go` | replay lifecycle | Failed runs are accepted by replay preparation. | ✓ WIRED | Replay lifecycle tests execute failed compare replay and verify independent findings. |

## Data-Flow Trace (Level 4)

| Artifact | Data variable | Source | Produces Real Data | Status |
|---|---|---|---|---|
| `CompareRelation` | finding rows | Expected/actual persisted snapshots | Yes | ✓ FLOWING |
| `CompareSummary` | run summary | Unfiltered authoritative compare result | Yes | ✓ FLOWING |
| `FindingsQueryPage` | bounded API page | Run-scoped saved findings Parquet | Yes | ✓ FLOWING |
| `StreamFindings` | CSV/JSONL bytes | Saved findings Parquet rows | Yes | ✓ FLOWING |
| `RunReport` | HTML totals/samples | Saved findings plus persisted policy/fingerprints | Yes | ✓ FLOWING |
| Finding gate | exit-3 triggers | Persisted per-step summary | Yes | ✓ FLOWING |

## Behavioral Spot-Checks

| Behavior | Command | Result | Status |
|---|---|---|---|
| Findings/query edge contracts | `go test ./src/backend/duckdb ./src/backend/server -run 'Test(Compare|Findings)(RawKey|Persist|Query|Tracer|Summary|Empty|Duplicate|Null|Decimal|Deterministic|Page|Filter|Ownership|IncludeMatches)' -count=1` | Both packages passed | ✓ PASS |
| Gate, CLI, replay, backup/restore | `go test ./src/backend/server ./src/backend -run 'Test(FindingsGate|RunCommand.*Compare|RunExitCode|CompareGatePolicy|FindingsParquetBackupRestore)' -count=1` | Both packages passed | ✓ PASS |
| Export/report coverage | `go test ./src/backend/exporter ./src/backend/report ./src/backend/server -run 'Test(FindingsExport|CompareReport|RunReport)' -count=1` | Exporter had no matching tests; report/server tests passed | ✓ PASS |
| Backend regression suite | `go test ./src/backend/... -count=1` | All backend packages passed | ✓ PASS |
| Diff hygiene excluding unrelated `sqlstep.go` | `git diff --check -- . ':(exclude)src/backend/duckdb/sqlstep.go'` | Exit 0 | ✓ PASS |

## Probe Execution

No phase-declared or conventional `probe-*.sh` probe was found. Not applicable.

## Requirements Coverage

| Requirement | Source Plan | Description | Status | Evidence |
|---|---|---|---|---|
| FND-01 | 25-01/25-02 | Complete discrepancy findings evidence | ✓ SATISFIED | Persisted raw-key findings, bounded query, export, and focused tests. |
| FND-02 | 25-01/25-03 | Complete authoritative run summary counts | ✓ SATISFIED | Summary persistence, report totals, and gate tests. |
| FND-03 | 25-02 | Complete deterministic streamed CSV/JSON | ✓ SATISFIED | Public export seam and zero-row/date tests. |
| FND-04 | 25-02 | Bounded self-contained HTML report | ✓ SATISFIED | Escaping, deterministic allocation, fingerprints, totals, and report tests. |
| FND-05 | 25-03 | Configurable fail-on and exit 3 | ✓ SATISFIED | Gate policy, failed-run persistence, redaction, and exit-code tests. |
| FND-06 | 25-03 | Findings retained across history/replay/restore | ✓ SATISFIED | Replay isolation, retention, backup/restore, and backend suite. |

## Test Quality Audit

| Test File | Linked Req | Active | Skipped | Circular | Assertion Level | Verdict |
|---|---|---:|---:|---:|---|---|
| `src/backend/duckdb/findings_query_edge_test.go` | FND-01/FND-02 | yes | 0 | 0 | Behavioral/value | PASS |
| `src/backend/duckdb/findings_query_test.go` | FND-01/FND-02 | yes | 0 | 0 | Behavioral/value | PASS |
| `src/backend/server/findings_export_test.go` | FND-03/FND-04 | yes | 0 | 0 | Behavioral/value | PASS |
| `src/backend/report/compare_test.go` | FND-04 | yes | 0 | 0 | Behavioral/value | PASS |
| `src/backend/server/findings_gate_test.go` | FND-05/FND-06 | yes | 0 | 0 | Behavioral/value | PASS |
| `src/backend/main_test.go` | FND-05 | yes | 0 | 0 | Behavioral/value | PASS |

Disabled tests on requirements: 0. Circular patterns detected: 0. Insufficient assertions: 0.

The new tests are active and exercise the documented Nyquist additions: null/composite evidence, page/value bounds, zero-row/date exports, HTML totals, CLI redaction/no implicit report, gate policy attribution, replay isolation, cleanup retention, and backup/restore queryability. The direct exporter package selector had no matching tests, but the public server export tests cover the exporter through its HTTP seam.

## Anti-Patterns Found

None in the phase implementation, test additions, validation, or security report. The only grep match was a legitimate empty-slice return in an existing test helper, not user-visible production output. No unreferenced `TBD`, `FIXME`, or `XXX` markers were found.

## Advisory (New Scope, Unevidenced)

None.

## Decision Coverage

The decision gate reported **7/7 CONTEXT.md decisions honored**, with no unhonored decisions.

## Human Verification Required

N/A — infrastructure/backend phase with no user-facing elements. All acceptance criteria are programmatically verified; no behavior-unverified truths remain.

## Gaps Summary

No concrete remaining gaps found. The Nyquist additions are test-only; production behavior is unchanged. The scoped diff was checked with unrelated `src/backend/duckdb/sqlstep.go` excluded, and the backend regression suite passed.

---

_Verified: 2026-12-17T22:15:00Z_
_Verifier: Claude (gsd-verifier)_
