---
phase: 25-findings-reports-ci-and-backend-contracts
plan: 02
subsystem: api
tags: [go, findings, csv, jsonl, html, reporting]
requires:
  - phase: 25-findings-reports-ci-and-backend-contracts
    provides: immutable run/compare-step findings snapshots and bounded findings queries from plan 25-01
provides:
  - deterministic complete findings CSV and newline-delimited JSON exports
  - bounded self-contained compare report sections with policy, fingerprints, counts, and samples
affects: [phase-25-ci-gates, phase-26-desktop-investigation]
actuals:
  tokens: 5718
  tasks: 2
  commits: 2
commits: 2
plan_head_before: 67e5f9e
plan_head_after: 99b10739d6278387b720748efc2a42eb79731914
tech-stack:
  added: []
  patterns:
    - fixed findings export projection with canonical typed-value formatting
    - run/compare-step artifact resolution before streaming exports
    - deterministic category-aware bounded HTML sampling through html/template
key-files:
  created:
    - src/backend/exporter/findings.go
    - src/backend/server/findings_export_test.go
    - src/backend/report/compare_test.go
  modified:
    - src/backend/server/handlers.go
    - src/backend/server/handlers_findings.go
    - src/backend/report/report.go
    - src/backend/server/handlers_report.go
key-decisions:
  - "Exports resolve findings only through the requested run and compare step, never through a caller-supplied dataset ID."
  - "CSV and JSONL use a fixed public projection, deterministic composite-key JSON, exact decimal text, canonical dates, nulls, and sorted source IDs."
  - "Reports allocate a fixed sample budget across sorted nonempty categories while retaining complete summary counts and omission labels."
requirements-completed: [FND-01, FND-02, FND-03, FND-04]
status: complete
coverage:
  - id: D1
    description: "The public findings export seam streams complete canonical CSV and JSONL bytes from the saved compare artifact."
    requirement: FND-03
    verification:
      - kind: integration
        ref: "src/backend/server/findings_export_test.go#TestFindingsExportPublicSeamIsCompleteAndDeterministic"
        status: pass
      - kind: other
        ref: "go test ./src/backend/exporter ./src/backend/report ./src/backend/server -count=1"
        status: pass
    human_judgment: false
  - id: D2
    description: "The self-contained compare report is escaped, deterministic, bounded, and exposes policy, fingerprints, summary evidence, and shown/omitted samples."
    requirement: FND-04
    verification:
      - kind: unit
        ref: "src/backend/report/compare_test.go#TestCompareReportIsBoundedEscapedAndDeterministic"
        status: pass
      - kind: other
        ref: "go test ./src/backend/report ./src/backend/server -run 'Test(CompareReport|RunReport)' -count=1"
        status: pass
    human_judgment: false

# Phase 25 Plan 02: Deterministic findings exports and bounded compare reports

**Saved compare artifacts now produce complete canonical machine exports and a safe bounded HTML evidence report.**

## Performance

- **Duration:** approximately 27 min
- **Started:** 2026-12-17T10:57:26Z
- **Completed:** 2026-12-17T11:24:31Z
- **Tasks:** 2
- **Files modified:** 7

## Accomplishments

- Added run/compare-step scoped CSV and JSONL routes that stream every saved findings row, excluding volatile run metadata.
- Added fixed FND-01 projection formatting for composite keys, raw keys, nulls, exact decimals, dates, typed values, and sorted source-ID arrays.
- Extended the self-contained HTML report with complete comparison counts, policy, input and recipe fingerprints, deterministic category ordering, bounded samples, and shown/omitted labels.
- Added public-seam and report tests covering repeatable bytes, hostile-looking text escaping, source-ID ordering, and bounded report output.

## Task Commits

1. **Task 1: Stream one saved findings artifact as canonical CSV and JSON** - `9cca3c6` (feat)
2. **Task 2: Render bounded deterministic compare HTML with policy and fingerprints** - `99b1073` (feat)

## Verification Evidence

- `go test ./src/backend/exporter ./src/backend/report ./src/backend/server -count=1` — PASS.
- `go vet ./src/backend/...` — PASS.
- `go test ./src/backend/... -count=1` — PASS.
- `git diff --check` — PASS.

## Deviations from Plan

### Auto-fixed Issues

**1. [Rule 2 - Missing Critical] Added complete compare-summary evidence to HTML**
- **Found during:** Task 2 review
- **Issue:** The existing implementation omitted unique-key, duplicate-key, null-key, and one-sided-column counts required for a complete summary.
- **Fix:** Added those summary rows and deterministic duplicate-category allocation to the report.
- **Files modified:** `src/backend/report/report.go`, `src/backend/server/handlers_report.go`
- **Verification:** Compare report tests and full backend test suite passed.
- **Committed in:** `99b1073`

**Total deviations:** 1 auto-fixed (Rule 2: 1)
**Impact on plan:** Required completeness hardening; no architectural scope change.

## Issues Encountered

- The checkout contained pre-existing unrelated modifications in `src/backend/duckdb/sqlstep.go` and `.planning/STATE.md`, plus untracked planning runtime files. They were preserved and not staged.
- Per the explicit user instruction, this plan was committed on `main`; no branch or worktree was created.

## User Setup Required

None - no external service configuration required.

## Next Phase Readiness

Plan 25-02 reporting/export contracts are implemented and verified. Plan 25-03 can build CI gate behavior on the persisted per-step summary and findings artifacts.

## Self-Check: PASSED

- `src/backend/exporter/findings.go` exists.
- `src/backend/server/findings_export_test.go` exists.
- `src/backend/report/compare_test.go` exists.
- Task commits `9cca3c6` and `99b1073` are ancestors of HEAD.
- The pre-existing `src/backend/duckdb/sqlstep.go`, `.planning/STATE.md`, and unrelated untracked planning files remain unstaged.

## Follow-up corrective evidence (CR-01, WR-01, WR-02)

The Phase 25 review findings were confirmed and corrected within the approved plan scope:

- **CR-01:** Report category totals now come from `QueryFindingsPage.Total` on the authoritative findings snapshot. Duplicate-group regression coverage proves two saved duplicate findings are reported as `2 total`, even when per-side duplicate-row summary counts are `4`.
- **WR-01:** Compare report data is now a deterministically sorted section for every compare step; regression coverage verifies multiple steps render rather than silently selecting the first.
- **WR-02:** Findings CSV/JSON streaming now checks both stream and row-close errors, logs failures after headers, and declares an `X-Datamancer-Stream-Error` trailer so truncation is not silently indistinguishable from success.

Follow-up verification:

- `go test ./src/backend/exporter ./src/backend/report ./src/backend/server -count=1` — PASS.
- `go vet ./src/backend/exporter ./src/backend/report ./src/backend/server` — PASS.
- `git diff --check` — PASS.

Follow-up commit: `079714a` (`fix(25-02): correct compare report totals and export failures`). Pre-existing `src/backend/duckdb/sqlstep.go`, `.planning/STATE.md`, and unrelated planning files remain untouched and unstaged.

---
*Phase: 25-findings-reports-ci-and-backend-contracts*
*Plan: 02*
*Completed: 2026-12-17*
