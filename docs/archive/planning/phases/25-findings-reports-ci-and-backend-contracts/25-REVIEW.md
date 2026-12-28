---
phase: 25-findings-reports-ci-and-backend-contracts
reviewed: 2026-12-17T22:00:00Z
depth: standard
files_reviewed: 23
files_reviewed_list:
  - src/backend/backup/backup_test.go
  - src/backend/domain/run.go
  - src/backend/duckdb/compare.go
  - src/backend/duckdb/compare_test.go
  - src/backend/duckdb/findings_query.go
  - src/backend/duckdb/findings_query_edge_test.go
  - src/backend/duckdb/findings_query_test.go
  - src/backend/exporter/findings.go
  - src/backend/main.go
  - src/backend/main_test.go
  - src/backend/report/compare_test.go
  - src/backend/report/report.go
  - src/backend/server/compare_parity_test.go
  - src/backend/server/findings_export_test.go
  - src/backend/server/findings_gate_test.go
  - src/backend/server/findings_test.go
  - src/backend/server/handlers.go
  - src/backend/server/handlers_findings.go
  - src/backend/server/handlers_report.go
  - src/backend/server/handlers_runs.go
  - src/backend/server/headless.go
  - src/backend/server/maintenance.go
  - src/backend/server/retention_test.go
findings:
  critical: 1
  warning: 2
  info: 0
  total: 3
  necessity: 0
status: issues_found
---

# Phase 25: Code Review Report

**Reviewed:** 2026-12-17T22:00:00Z
**Depth:** standard
**Files Reviewed:** 23
**Status:** issues_found

## Summary

Reviewed all Go files changed by Phase 25 commits in `fe66111..HEAD`, excluding unrelated unstaged `src/backend/duckdb/sqlstep.go`. The backend tests pass (`go test ./src/backend/... -count=1`), but the report assembly has incorrect category accounting and omits additional compare steps. The export handler also discards streaming errors.

## Critical Issues

### CR-01: Compare report misstates duplicate-category totals

**File:** `src/backend/server/handlers_report.go:159`

**Issue:** The report derives the duplicate category total as `max(ExpectedDupes, ActualDupes)`. `CompareSummary` counts duplicate rows per side, while the findings relation emits one `duplicate_key` finding per duplicate key group and can emit findings for both sides. Consequently the HTML can label the category with a count unrelated to the saved artifact (for example, two duplicate groups on each side produce four duplicate rows in the summary but two saved findings, while the current total is two). The shown/omitted counts and the category's evidence are therefore incorrect.

**Fix:** Use the authoritative findings snapshot's `QueryFindingsPage` total for each category (or persist explicit category finding counts), and allocate/render samples from that same count. Do not infer duplicate finding counts from per-side duplicate-row statistics.

## Warnings

### WR-01: Reports silently omit all but the lexicographically first compare step

**File:** `src/backend/server/handlers_report.go:137-155`

**Issue:** `compareReportData` sorts all compare-step IDs but selects only `stepIDs[0]`. Runs with multiple compare steps retain each summary and findings reference for querying/export, yet the generated report shows only one step's policy, summary, fingerprints, and samples. This loses authoritative evidence from later compare steps and makes the report incomplete for a valid multi-step workflow.

**Fix:** Make the report compare data a deterministic slice/map of per-step sections and render every compare summary, or explicitly reject/report the unsupported multi-compare case instead of silently dropping steps.

### WR-02: Findings export discards streaming failures after returning a successful response

**File:** `src/backend/server/handlers_findings.go:98`

**Issue:** The handler ignores `exporter.StreamFindings`'s error. A scan, serialization, context-cancellation, or client-write failure can therefore yield a truncated CSV/JSON response with no server-side error handling or diagnostic, while the request has already been presented as a successful download. This violates the complete-export contract and makes operational failures indistinguishable from valid truncated output.

**Fix:** Handle the returned error consistently with the existing snapshot-export path: always close/check the rows, log/report the stream failure where an HTTP status can no longer be changed, and structure the response so pre-stream failures are returned before committing headers. Consider a trailer or explicit stream error mechanism if clients must distinguish truncation after headers.

---

_Reviewed: 2026-12-17T22:00:00Z_
_Reviewer: Claude (gsd-code-reviewer)_
_Depth: standard_
