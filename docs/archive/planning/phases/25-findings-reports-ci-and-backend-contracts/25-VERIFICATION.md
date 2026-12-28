---
phase: 25-findings-reports-ci-and-backend-contracts
verified: 2026-12-18T13:52:00Z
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
  - src/backend/backup/backup_test.go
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
  - src/backend/server/compare_parity_test.go
  - src/backend/server/findings_export_test.go
  - src/backend/server/findings_gate_test.go
  - src/backend/server/findings_test.go
  - src/backend/server/handlers_findings.go
  - src/backend/server/handlers_report.go
  - src/backend/server/handlers_runs.go
  - src/backend/server/maintenance.go
  - src/backend/server/retention_test.go
  - src/backend/server/run_provenance.go
covered_digest: "v4:sha256:aa46ac253c3737c39531ea37aa8e6f2343c683974f76d59d3f88510e55a51473"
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

**Verified:** 2026-12-18T13:52:00Z
**Status:** passed
**Re-verification:** Yes — previous report was stale because `src/backend/server/handlers_findings.go` changed in Phase 26 and `25-VALIDATION.md` gained a validation audit entry.

## Goal Achievement

### Observable Truths

| # | Truth | Status | Evidence |
|---|---|---|---|
| 1 | Users can inspect authoritative discrepancy rows and complete run summaries through bounded run/compare-step queries. | ✓ VERIFIED | `handlers_findings.go` resolves findings only from `run.CompareSummaries[stepID]`; `findings_query.go` validates allowlisted columns, binds filters, rejects partial composite keys, caps pages, applies byte bounds, and preserves canonical ordering. Focused findings/query tests and `make test` passed. |
| 2 | Identical authoritative findings can be exported as complete streamed CSV/JSON and a bounded self-contained HTML report with policy and fingerprints. | ✓ VERIFIED | `exporter/findings.go` streams the persisted snapshot with fixed snake_case projection and deterministic typed values; report assembly renders every compare step with authoritative totals, policy, fingerprints, bounded samples, and escaped HTML. Export/report tests and `make test` passed. |
| 3 | Configured finding categories cause exit 3 only after durable findings publication, while failed runs remain queryable and no report is implicit. | ✓ VERIFIED | `handlers_runs.go` attaches the persisted compare summary before returning `FindingGateError`; `main.go` maps only finding/check/drift outcomes to exit 3, and report writing remains explicitly gated by `--report`. Gate, CLI redaction, persistence, and no-report tests passed. |
| 4 | History, replay, retention, backup/restore, and run comparison preserve each compare step's findings without cross-run overwrite. | ✓ VERIFIED | Replay salts compare publication by run ID, retention roots findings datasets, and backup/restore preserves run metadata and snapshots. Replay, retention, backup/restore tests and the full `make test` passed. |

**Score:** 4/4 truths verified.

## Re-verification Changes Since Previous Report

- Phase 26 commit `5f61a49` changed only the source-row path in `handlers_findings.go`: it resolves the compare step's recorded workflow/reference snapshots before serving source rows. The Phase 25 findings query, export, gate, report, and retention paths are unchanged.
- The findings endpoint remains registered as `/runs/{id}/compare/{stepId}/findings`; persisted response row keys remain the backend's snake_case column names (`field_result`, `expected_raw_key`, `actual_raw_key`, `expected_row_ids`, `actual_row_ids`, etc.). Phase 26 normalizes these on the UI side rather than changing the backend wire contract.
- `25-VALIDATION.md` gained an audit entry reporting zero gaps, zero resolved items, and zero escalations. This is planning evidence only and does not alter implementation behavior.

## Required Artifacts

| Artifact | Expected | Status | Details |
|---|---|---|---|
| `src/backend/domain/run.go` | Per-step findings summary and gate metadata | ✓ VERIFIED | Exists, substantive, and used by run lifecycle and query paths. |
| `src/backend/duckdb/compare.go` | Authoritative typed/raw-key findings relation | ✓ VERIFIED | Produces persisted canonical findings and unfiltered summary counts. |
| `src/backend/duckdb/findings_query.go` | Bounded deterministic findings query | ✓ VERIFIED | Used by the run/step findings endpoint and report assembly. |
| `src/backend/server/handlers_findings.go` | Run/step findings query and export handlers | ✓ VERIFIED | Resolves artifacts through run metadata; also contains the separate Phase 26 source-row handler without changing findings shape. |
| `src/backend/exporter/findings.go` | Canonical CSV/JSON encoders | ✓ VERIFIED | Fixed projection, exact decimal/date/null/raw-key/source-ID formatting. |
| `src/backend/report/report.go` | Escaped bounded HTML report | ✓ VERIFIED | Self-contained template and bounded category sampling. |
| `src/backend/server/handlers_report.go` | Report assembly from saved findings | ✓ VERIFIED | Builds deterministic sections for every compare step and uses persisted category totals. |
| `src/backend/server/handlers_runs.go` | Publish-before-gate lifecycle | ✓ VERIFIED | Saves authoritative compare metadata before finding-gate failure and isolates replay snapshots. |
| `src/backend/main.go` | Exit-3 mapping and concise CLI behavior | ✓ VERIFIED | Finding gate is distinct from operational errors; reports are opt-in. |
| `src/backend/server/maintenance.go` | Findings retention roots | ✓ VERIFIED | Retains authoritative findings references for failed and successful runs. |

## Key Link Verification

| From | To | Via | Status | Details |
|---|---|---|---|---|
| `bounded_execution.go` | `handlers_runs.go` | Compare publication and metadata attachment before continuation/gating | ✓ WIRED | Compare execution produces the persisted snapshot/summary consumed by `runWorkflow` before downstream continuation. |
| `handlers_findings.go` | `domain/run.go` | Run ID plus compare step ID resolves saved findings | ✓ WIRED | `handleGetFindings` and `findingsSnapshot` select `run.CompareSummaries[stepID]`; clients cannot supply an arbitrary dataset ID. |
| `findings_query.go` | `compare.go` | Persisted canonical columns/order | ✓ WIRED | Query derives key columns from the persisted findings schema and orders the saved compare relation deterministically. |
| `handlers_report.go` | `report.go` | Prepared compare sections rendered by HTML writer | ✓ WIRED | `RunReport` passes compare sections to `report.Write`, which uses the self-contained escaped template. |
| `handlers_findings.go` | `exporter/findings.go` | Saved snapshot streamed through fixed encoders | ✓ WIRED | CSV/JSON handlers resolve the saved snapshot and call `StreamFindings`; stream and close errors are surfaced via logging/trailer. |
| `handlers_runs.go` | `main.go` | Typed finding gate maps to exit code 3 | ✓ WIRED | `runExitCode` recognizes `server.IsFindingGate` separately from generic failures. |
| `handlers_runs.go` | `maintenance.go` | Findings references are cleanup roots | ✓ WIRED | Retention walks `CompareSummaries` and roots non-empty findings datasets. |
| `handlers_runs.go` | replay lifecycle | New replay gets an independent findings reference | ✓ WIRED | Run-identity cache salt and replay tests prevent snapshot aliasing. |

## Data-Flow Trace (Level 4)

| Artifact | Data variable | Source | Produces Real Data | Status |
|---|---|---|---|---|
| `CompareRelation` | finding rows | Expected/actual persisted snapshots | Yes | ✓ FLOWING |
| `CompareSummary` | run summary | Unfiltered authoritative compare relation | Yes | ✓ FLOWING |
| `FindingsQueryPage` | bounded API page | Run-scoped saved Parquet snapshot | Yes | ✓ FLOWING |
| `StreamFindings` | CSV/JSONL bytes | Saved findings Parquet rows | Yes | ✓ FLOWING |
| `RunReport` | HTML totals/samples | Saved findings plus persisted policy/fingerprints | Yes | ✓ FLOWING |
| Finding gate | exit-3 triggers | Authoritative per-step summary | Yes | ✓ FLOWING |

## Behavioral Spot-Checks

| Behavior | Command | Result | Status |
|---|---|---|---|
| Findings/query contracts | `go test ./src/backend/duckdb ./src/backend/server -run 'Test(Compare|Findings)(RawKey|Persist|Query|Tracer|Summary|Empty|Duplicate|Null|Decimal|Deterministic|Page|Filter|Ownership|IncludeMatches)' -count=1` | DuckDB and server packages passed | ✓ PASS |
| Export/report contracts | `go test ./src/backend/exporter ./src/backend/report ./src/backend/server -run 'Test(FindingsExport|CompareReport|RunReport)' -count=1` | Exporter had no matching tests; report and server packages passed; public server tests exercise the exporter seam | ✓ PASS |
| Gate, CLI, replay, backup/restore | `go test ./src/backend/server ./src/backend -run 'Test(FindingsGate|RunCommand.*Compare|RunExitCode|CompareGatePolicy|FindingsParquetBackupRestore)' -count=1` | Both packages passed | ✓ PASS |
| Full project regression | `make test` | All Go packages and 230 UI tests passed | ✓ PASS |

## Probe Execution

No phase-declared or conventional `probe-*.sh` probe was found. Not applicable.

## Requirements Coverage

| Requirement | Source Plan | Description | Status | Evidence |
|---|---|---|---|---|
| FND-01 | 25-01, 25-02 | Complete discrepancy findings evidence | ✓ SATISFIED | Persisted normalized/raw keys, typed values, exact delta/tolerance, source IDs, query, and export tests. |
| FND-02 | 25-01, 25-02, 25-03 | Complete authoritative run summary counts | ✓ SATISFIED | Unfiltered summary computation, persisted per-step summaries, report totals, and gate tests. |
| FND-03 | 25-02 | Complete deterministic streamed CSV/JSON | ✓ SATISFIED | Public export seam, fixed projection, and deterministic-byte tests. |
| FND-04 | 25-02 | Bounded self-contained HTML report | ✓ SATISFIED | Escaping, policy/fingerprints, complete totals, category allocation, and multi-step report tests. |
| FND-05 | 25-03 | Configurable fail-on and exit 3 | ✓ SATISFIED | Default/override policy, durable failed run, redacted CLI, and exit-code tests. |
| FND-06 | 25-01, 25-03 | Findings retained across history/replay/restore | ✓ SATISFIED | Replay isolation, retention roots, backup/restore, and full regression tests. |

No orphaned Phase 25 requirements were found in `REQUIREMENTS.md`.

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

## Anti-Patterns Found

None in the phase implementation, tests, validation, or security evidence. No unreferenced `TBD`, `FIXME`, or `XXX` markers were found. Empty-slice returns found by the generic scan are legitimate defaults/test helpers and do not flow as user-visible stubs.

## Decision Coverage

The decision coverage gate reported **7/7 CONTEXT.md decisions honored**, with no unhonored decisions.

## Human Verification Required

N/A — infrastructure/backend phase with no user-facing elements. All acceptance criteria are programmatically verified; no behavior-unverified truths remain.

## Advisory (New Scope, Unevidenced)

None.

## Gaps Summary

No concrete remaining gaps found. The stale prior report was refreshed against current HEAD, including the Phase 26 source-row scoping change and the validation audit update. Phase 25 findings query/export/gate/report/retention contracts remain intact, and the backend findings endpoint continues to publish its snake_case wire shape.

---

_Verified: 2026-12-18T13:52:00Z_
_Verifier: Claude (gsd-verifier)_
