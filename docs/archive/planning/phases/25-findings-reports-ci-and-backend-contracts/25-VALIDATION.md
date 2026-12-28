---
phase: "25"
slug: "findings-reports-ci-and-backend-contracts"
status: validated
nyquist_compliant: true
wave_0_complete: true
created: "2026-12-17"
---

# Phase 25 — Validation Strategy

## Test Infrastructure and Sampling

- Framework: Go `testing` (`go.mod`). Run from the repository root.
- Task feedback: run the focused command in the table. Audit baseline focused checks took about 3.7–4.3 seconds.
- Wave/regression gate: `go test ./src/backend/... -count=1` (passed after adding the audit tests).
- Full project gate: `go build ./... && go vet ./... && go test ./... && npm run lint && npm test`.

## Per-Task Verification Map

| Task | Wave | Requirements | Automated command | Result |
|---|---:|---|---|---|
| 25-01 Task 1 — authoritative snapshot and summary | 1 | FND-01, FND-02, FND-06 | `go test ./src/backend/duckdb ./src/backend/server -run 'Test(CompareRawKeyAndFindingsQueryPersisted\|FindingsQueryOwnershipScopesRunAndStepAndReturnsSummary\|CompareSummaryIsIndependentOfMatchRows)' -count=1` | Pass |
| 25-01 Task 2 — query edges | 1 | FND-01, FND-02, FND-06 | `go test ./src/backend/duckdb -run 'Test(FindingsQuery\|CompareWithNullCompositeKey)' -count=1` | Pass |
| 25-02 Task 1 — deterministic complete exports | 2 | FND-03 | `go test ./src/backend/server -run '^TestFindingsExport' -count=1` | Pass |
| 25-02 Task 2 — bounded HTML and full totals | 2 | FND-02, FND-04 | `go test ./src/backend/report ./src/backend/server -run '^TestCompareReport' -count=1` | Pass |
| 25-03 Task 1 — durable failure and CLI output | 2 | FND-05 | `go test ./src/backend ./src/backend/server -run 'Test(FindingsGatePersistsFailedRunAndAuthoritativeSnapshot\|RunExitCodeFindingGate\|RunCommandCompareGateRedactsFindingsAndDoesNotCreateReport)' -count=1` | Pass |
| 25-03 Task 2 — gate policy and step attribution | 2 | FND-05 | `go test ./src/backend/server -run '^TestCompare(FailOnPolicy\|GatePolicyAndAttribution)' -count=1` | Pass |
| 25-03 Task 3 — replay, retention and backup | 2 | FND-06 | `go test ./src/backend/server -run 'Test(FailedCompareReplayPublishesIndependentFindingsQueryAndExport\|FindingsParquetBackupRestoreRemainsQueryable\|RetainedDatasets)' -count=1` | Pass |

The focused commands use implemented tests rather than historical plan selectors that no longer match. A nonzero exit or no matching tests is not a pass.

## Wave 0 Coverage

- [x] Persist authoritative evidence even when downstream output is empty.
- [x] Cover composite and null keys, exact decimals, dates, empty exports, and report escaping.
- [x] Cover durable exit `3`, gate policy defaults and overrides, step/category attribution, and CLI output without an implicit report.
- [x] Cover scoped lookup, exact filters, page boundaries, oversized limits and value budget.
- [x] Cover distinct replay findings, referenced snapshots, restored Parquet queries and bounded multi-step HTML samples.

## Manual-Only Verifications

None required for the Phase 25 task sampling contract. Some assertions use focused helpers for gate policy and retention; public-route coverage exercises failed-run history, replay, export and restore separately.

## Validation Sign-Off

- [x] All seven tasks have automated verification; no gap in sampling continuity.
- [x] Missing and stale test references replaced with runnable selectors.
- [x] No watch-mode flags.
- [x] Feedback latency sampled.
- [x] `nyquist_compliant: true` set after verification.

**Approval:** validated 2026-12-17

## Validation Audit 2026-12-18

| Metric | Count |
|---|---|
| Gaps found | 0 |
| Resolved | 0 |
| Escalated | 0 |
