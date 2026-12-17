---
phase: "25"
slug: "findings-reports-ci-and-backend-contracts"
status: draft
nyquist_compliant: false
wave_0_complete: false
created: "2026-12-17"
---

# Phase 25 — Validation Strategy

> Per-phase validation contract for feedback sampling during execution.

## Test Infrastructure

| Property | Value |
|---|---|
| Framework | Go `testing` / `go test` |
| Config file | `go.mod` (standard Go test tooling) |
| Quick run command | `go test ./src/backend/duckdb ./src/backend/server ./src/backend -run 'Test(Compare\|Findings\|RunCommand\|Retention\|Replay)' -count=1` |
| Full suite command | `go build ./... && go vet ./... && go test ./... && npm run lint && npm test` |
| Estimated runtime | Measure on the first execution wave |

## Sampling Rate

- **After every task commit:** Run the task's focused automated command.
- **After every plan wave:** Run `go test ./src/backend/...` plus any plan-specific checks.
- **Before `/gsd:verify-work`:** Run the full suite above.
- **Feedback latency:** Record the first-wave runtime and use focused package checks for task-level feedback.

## Per-Task Verification Map

Draft requirement-level map; reconcile test IDs, plan/wave numbers, and threat refs with the finalized plans before execution.

| Requirement | Expected behavior | Automated test target | Status |
|---|---|---|---|
| FND-01 | Persisted raw/normalized keys and typed evidence use canonical order. | DuckDB and server `Test(Compare\|Findings)` | Pending |
| FND-02 | Summaries remain complete without match rows or after pipeline filtering. | DuckDB and server `Test(CompareSummary\|FindingsSummary)` | Pending |
| FND-03 | Complete public-seam streaming CSV and newline-delimited JSON repeat byte-identically. | Server/exporter `TestFindingsExport` | Pending |
| FND-04 | Bounded standalone HTML includes policy, fingerprints, and per-category counts. | Report and server `Test(CompareReport\|RunReport)` | Pending |
| FND-05 | CLI persists findings before exit `3` and identifies the failing run, steps, and categories. | Backend CLI `TestRunCommand.*Compare` | Pending |
| FND-06 | Run history, replay, existing run-comparison continuity, and retention preserve immutable findings; scoped filters and pagination remain stable and bounded. | Server `Test(Replay\|Retention\|FindingsQuery\|RunComparison)` | Pending |

## Wave 0 Requirements

- [ ] Cover per-step artifact persistence after a downstream filter removes all pipeline rows.
- [ ] Add raw-key and canonical export fixtures with composite keys, nulls, exact decimals, dates, and HTML-sensitive text.
- [ ] Cover exit `3`, durable failed findings, no implicit report generation in the CLI, and preservation of existing run-comparison continuity.
- [ ] Cover run/step scoping, exact filters, stable pagination, and oversized-page rejection.
- [ ] Extend retention and replay checks for saved findings and add the bounded HTML sample checks.

## Manual-Only Verifications

No manual-only behaviors identified; CLI, HTTP, report and persistence behaviors should all have automated verification.

## Validation Sign-Off

- [ ] All tasks have automated verification or Wave 0 dependencies.
- [ ] No three consecutive tasks lack automated verification.
- [ ] Wave 0 covers missing test references.
- [ ] No watch-mode flags.
- [ ] Feedback latency measured.
- [ ] `nyquist_compliant: true` set after verification.

**Approval:** pending
