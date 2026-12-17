---
phase: 25-findings-reports-ci-and-backend-contracts
verified: 2026-12-17T21:49:30Z
status: passed
score: 4/4 must-haves verified
covered_files:
  - .planning/phases/25-findings-reports-ci-and-backend-contracts/25-01-PLAN.md
  - .planning/phases/25-findings-reports-ci-and-backend-contracts/25-01-SUMMARY.md
  - .planning/phases/25-findings-reports-ci-and-backend-contracts/25-02-PLAN.md
  - .planning/phases/25-findings-reports-ci-and-backend-contracts/25-02-SUMMARY.md
  - .planning/phases/25-findings-reports-ci-and-backend-contracts/25-03-PLAN.md
  - .planning/phases/25-findings-reports-ci-and-backend-contracts/25-03-SUMMARY.md
  - src/backend/domain/run.go
  - src/backend/duckdb/compare.go
  - src/backend/duckdb/findings_query.go
  - src/backend/exporter/findings.go
  - src/backend/main.go
  - src/backend/report/report.go
  - src/backend/server/findings_gate_test.go
  - src/backend/server/handlers_findings.go
  - src/backend/server/handlers_report.go
  - src/backend/server/handlers_runs.go
  - src/backend/server/maintenance.go
  - src/backend/server/run_provenance.go
covered_digest: "v4:sha256:c8315bb650b1ce11ae2c448d585627a24500cd42fb8d2e4b19c11a8ba5af1bc2"
behavior_unverified: 0
overrides_applied: 0
re_verification:
  previous_status: human_needed
  previous_score: 3/4
  gaps_closed:
    - "User can replay and compare runs with findings retained and addressable without overwriting earlier evidence"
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

**Verified:** 2026-12-17T21:49:30Z
**Status:** passed
**Re-verification:** Yes — after replay gap closure in commit `0113838`.

## Goal Achievement

### Observable Truths

| # | Truth | Status | Evidence |
|---|---|---|---|
| 1 | Users can inspect authoritative discrepancy rows and complete run summaries through bounded run/compare-step queries. | ✓ VERIFIED | `src/backend/duckdb/compare.go`, `findings_query.go`, and `handlers_findings.go` persist and resolve normalized/raw keys, typed values, decimal delta/tolerance, source-row IDs, summary counts, ownership checks, complete-key filtering, canonical ordering, and bounded pagination. Focused findings/query tests and the full backend suite pass. |
| 2 | Identical authoritative findings can be exported as complete streamed CSV/JSON and a bounded self-contained HTML report with policy and fingerprints. | ✓ VERIFIED | `exporter/findings.go`, `handlers_findings.go`, `report/report.go`, and `handlers_report.go` use saved findings snapshots, fixed canonical projections, escaped bounded HTML, complete totals, policy, and fingerprints. Export/report focused tests and the full backend suite pass. |
| 3 | Configured finding categories cause exit 3 only after durable findings publication, while failed runs remain queryable and no report is implicit. | ✓ VERIFIED | `handlers_runs.go` publishes the findings reference and summary before returning `FindingGateError`; failed runs retain metadata, output is not written, `main.go` maps only the typed gate to exit 3, and public query remains available. `TestFindingsGatePersistsFailedRunAndAuthoritativeSnapshot`, gate policy, exit-code, and lifecycle tests pass. |
| 4 | History, replay, retention, backup/restore, and run comparison preserve each compare step's findings without cross-run overwrite. | ✓ VERIFIED | `maintenance.go` retains findings references, backup/restore and retention tests pass, and `TestFailedCompareReplayPublishesIndependentFindingsQueryAndExport` now drives a real failed default-gated compare through `POST /runs/{id}/replay`. It asserts the replay is `failed`, `ReplayedFrom` is correct, both runs have `GateFailed` findings summaries, dataset references differ, and both original and replay public query/export endpoints return the missing finding; exports are byte-identical. |

**Score:** 4/4 truths verified.

### Required Artifacts

| Artifact | Expected | Status | Details |
|---|---|---|---|
| `src/backend/domain/run.go` | Per-step summary, findings, and gate metadata | ✓ VERIFIED | Exists, substantive, and used by lifecycle/query paths. |
| `src/backend/duckdb/compare.go` | Authoritative raw-key findings relation | ✓ VERIFIED | Exists, substantive, and feeds persisted findings snapshots. |
| `src/backend/duckdb/findings_query.go` | Bounded deterministic findings query | ✓ VERIFIED | Exists, substantive, and used by HTTP query/report paths. |
| `src/backend/server/handlers_findings.go` | Run/step-scoped query and exports | ✓ VERIFIED | Resolves through run metadata and streams saved artifacts. |
| `src/backend/exporter/findings.go` | Canonical CSV/JSON encoders | ✓ VERIFIED | Fixed projection and typed deterministic formatting. |
| `src/backend/report/report.go` | Escaped bounded HTML report | ✓ VERIFIED | Self-contained template with category allocation and omission labels. |
| `src/backend/server/handlers_report.go` | Report assembly from saved findings | ✓ VERIFIED | Uses authoritative per-step snapshots and totals. |
| `src/backend/server/handlers_runs.go` | Publish-before-gate lifecycle | ✓ VERIFIED | Persists compare metadata before gate failure and salts compare publication by run ID. |
| `src/backend/main.go` | Exit-3 mapping and concise gate output | ✓ VERIFIED | Typed finding gate is distinct from operational failures. |
| `src/backend/server/maintenance.go` | Findings retention roots | ✓ VERIFIED | Findings references are retained for successful and failed runs. |

### Key Link Verification

| From | To | Via | Status | Details |
|---|---|---|---|---|
| `bounded_execution.go` | `handlers_runs.go` | Compare output metadata is materialized and attached to the run before continuation/gating. | ✓ WIRED | `runWorkflow` consumes `compareSummary` from the compare result and persists the findings reference before gate evaluation. |
| `handlers_findings.go` | `domain/run.go` | Run ID plus compare step ID resolves the saved findings dataset. | ✓ WIRED | Handler loads the run, selects `CompareSummaries[stepID]`, and rejects missing/foreign artifacts. |
| `findings_query.go` | `compare.go` | Persisted findings columns and canonical tuple drive bounded queries. | ✓ WIRED | Query uses the persisted schema, allowlisted columns, bound values, and canonical ordering. |
| `handlers_report.go` | `report.go` | Prepared compare sections are rendered by the self-contained report writer. | ✓ WIRED | All compare steps are assembled deterministically before template rendering. |
| `handlers_findings.go` | `exporter/findings.go` | Saved findings snapshot rows are streamed through fixed encoders. | ✓ WIRED | CSV/JSON routes resolve the saved artifact and call `StreamFindings`; stream and close errors are handled. |
| `handlers_runs.go` | `main.go` | Typed finding gate maps to exit code 3. | ✓ WIRED | `runExitCode` recognizes `IsFindingGate` without conflating runtime errors. |
| `handlers_runs.go` | `maintenance.go` | Per-step findings references are GC roots. | ✓ WIRED | `retainedDatasets` includes non-empty `FindingsDataset` references, including failed runs. |
| `run_provenance.go` | replay lifecycle | Failed runs are accepted by replay preparation. | ✓ WIRED | `prepareReplay` accepts succeeded and failed completed runs; the focused replay test proves the route executes a failed compare replay. |

### Data-Flow Trace (Level 4)

| Artifact | Data variable | Source | Produces Real Data | Status |
|---|---|---|---|---|
| `CompareRelation` | finding rows | Expected/actual persisted snapshots | Yes | ✓ FLOWING |
| `CompareSummary` | run summary | Unfiltered authoritative compare result | Yes | ✓ FLOWING |
| `FindingsQueryPage` | bounded API page | Run-scoped saved findings Parquet | Yes | ✓ FLOWING |
| `StreamFindings` | CSV/JSONL bytes | Saved findings Parquet rows | Yes | ✓ FLOWING |
| `RunReport` | HTML totals/samples | Saved findings plus persisted policy/fingerprints | Yes | ✓ FLOWING |
| Finding gate | exit-3 triggers | Persisted per-step summary | Yes | ✓ FLOWING |

### Behavioral Spot-Checks

| Behavior | Command | Result | Status |
|---|---|---|---|
| Failed compare replay isolation | `go test ./src/backend/server -run '^TestFailedCompareReplayPublishesIndependentFindingsQueryAndExport$' -count=1 -v` | PASS; named test completed in 0.242s | ✓ PASS |
| Failed compare gate persistence | `go test ./src/backend/server -run '^(TestFindingsGatePersistsFailedRunAndAuthoritativeSnapshot|TestFailedCompareReplayPublishesIndependentFindingsQueryAndExport|TestCompareFailOnPolicyAllowsExplicitEmptyOverride)$' -count=1 -v` | 3 tests passed | ✓ PASS |
| Lifecycle/gate/replay/restore focus | `go test ./src/backend/server ./src/backend/backup ./src/backend -run 'Test(FindingsGate|RunCommand|RunExitCode|Replay|Retention|Findings|Backup|Restore|RunComparison)' -count=1` | All selected packages passed | ✓ PASS |
| Backend regression suite | `go test ./src/backend/... -count=1` | All backend packages passed | ✓ PASS |
| Formatting/diff hygiene | `git diff --check 079714a..HEAD` | Exit 0 | ✓ PASS |

### Probe Execution

No phase-declared or conventional `probe-*.sh` probe was found. Not applicable.

### Requirements Coverage

| Requirement | Source Plan | Description | Status | Evidence |
|---|---|---|---|---|
| FND-01 | 25-01/25-02 | Complete discrepancy findings evidence | ✓ SATISFIED | Persisted findings, query, export, and focused tests. |
| FND-02 | 25-01/25-03 | Complete authoritative run summary counts | ✓ SATISFIED | Summary persistence, report totals, and gate tests. |
| FND-03 | 25-02 | Complete deterministic streamed CSV/JSON | ✓ SATISFIED | Public export seam test and exporter tests. |
| FND-04 | 25-02 | Bounded self-contained HTML report | ✓ SATISFIED | Escaping, deterministic allocation, fingerprints, and report tests. |
| FND-05 | 25-03 | Configurable fail-on and exit 3 | ✓ SATISFIED | Gate policy, failed-run persistence, and exit-code tests. |
| FND-06 | 25-03 | Findings retained across history/replay/restore | ✓ SATISFIED | Focused failed replay test plus retention and backup/restore tests. |

### Test Quality Audit

| Test File | Linked Req | Active | Skipped | Circular | Assertion Level | Verdict |
|---|---|---:|---:|---:|---|---|
| `src/backend/server/findings_gate_test.go` | FND-05/FND-06 | yes | 0 | 0 | Behavioral/value | PASS |
| `src/backend/duckdb/findings_query_test.go` | FND-01/FND-02 | yes | 0 | 0 | Behavioral/value | PASS |
| `src/backend/server/findings_export_test.go` | FND-03/FND-04 | yes | 0 | 0 | Behavioral/value | PASS |
| `src/backend/report/compare_test.go` | FND-04 | yes | 0 | 0 | Behavioral/value | PASS |
| `src/backend/backup/backup_test.go` | FND-06 | yes | 0 | 0 | Behavioral/value | PASS |

Disabled tests on requirements: 0. Circular patterns detected: 0. Insufficient assertions: 0 for the phase truths.

### Anti-Patterns Found

None in the phase implementation or verification files. No unreferenced `TBD`, `FIXME`, or `XXX` markers were found.

### Advisory (New Scope, Unevidenced)

None.

### Decision Coverage

The decision gate reported **7/7 CONTEXT.md decisions honored**, with no unhonored decisions.

### Human Verification Required

N/A — infrastructure/backend phase with no user-facing elements. The former replay non-aliasing item is now behaviorally exercised by the named focused test above.

### Gaps Summary

No concrete remaining gaps found. Commit `0113838` closes the prior evidence gap: it permits replay of completed failed runs and adds a real public-lifecycle test that executes a default-gated failed compare, replays it, verifies distinct findings dataset references, and independently queries/exports both runs. The focused test and the backend regression suite pass.

---

_Verified: 2026-12-17T21:49:30Z_
_Verifier: Claude (gsd-verifier)_
