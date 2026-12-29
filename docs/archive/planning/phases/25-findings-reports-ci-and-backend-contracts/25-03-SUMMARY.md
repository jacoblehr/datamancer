---
phase: 25-findings-reports-ci-and-backend-contracts
plan: 03
subsystem: api
tags: [go, compare, ci-gate, retention, backup, replay]
requires:
  - phase: 25-findings-reports-ci-and-backend-contracts
    provides: immutable per-step findings snapshots, summaries, and exports
provides:
  - authoritative fail_on compare gate with durable failed-run evidence
  - concise exit-3 gate attribution and report opt-in preservation
  - findings retention, backup/restore, and replay snapshot isolation
affects: [phase-26-desktop-investigation]
actuals:
  tokens: 4434
  tasks: 3
  commits: 4
commits: 4
plan_head_before: 9205759
plan_head_after: 6c39238
tech-stack:
  added: []
  patterns:
    - bounded compare gate triggers persisted beside RunCheckFailure
    - run-identity-salted compare publication for immutable replay evidence
    - authoritative findings datasets included in retention roots
key-files:
  created:
    - src/backend/server/findings_gate_test.go
  modified:
    - src/backend/domain/run.go
    - src/backend/server/handlers_runs.go
    - src/backend/server/headless.go
    - src/backend/main.go
    - src/backend/server/maintenance.go
    - src/backend/server/compare_parity_test.go
    - src/backend/server/retention_test.go
    - src/backend/backup/backup_test.go
    - src/backend/main_test.go
key-decisions:
  - "The default fail_on policy rejects value discrepancies, missing, unexpected, and duplicate-key findings while excluding match and tolerated categories."
  - "Finding gate failures persist ordered step/category/count triggers without expected or actual cell values and map to exit code 3."
  - "Compare publication is salted by run identity so replay cannot alias an earlier findings snapshot."
requirements-completed: [FND-02, FND-05, FND-06]
coverage:
  - id: D1
    description: "Authoritative compare findings are evaluated after publication, and failed runs retain summaries, snapshot references, and bounded trigger attribution."
    requirement: FND-05
    verification:
      - kind: integration
        ref: "src/backend/server/findings_gate_test.go#TestFindingsGatePersistsFailedRunAndAuthoritativeSnapshot"
        status: pass
      - kind: other
        ref: "go test ./src/backend/server ./src/backend -run 'Test(FindingsGate|RunCommand.*Compare|RunExitCode)' -count=1"
        status: pass
    human_judgment: false
  - id: D2
    description: "Default and explicit fail_on policies are allowlisted and deterministic, with concise exit-code mapping."
    requirement: FND-05
    verification:
      - kind: unit
        ref: "src/backend/server/findings_gate_test.go#TestCompareFailOnPolicyAllowsExplicitEmptyOverride"
        status: pass
      - kind: unit
        ref: "src/backend/main_test.go#TestRunExitCodeFindingGate"
        status: pass
    human_judgment: false
  - id: D3
    description: "Failed and successful run findings references remain rooted through retention and survive backup/restore without replay aliasing."
    requirement: FND-06
    verification:
      - kind: unit
        ref: "src/backend/server/retention_test.go#TestRetainedDatasets"
        status: pass
      - kind: integration
        ref: "src/backend/backup/backup_test.go#TestRestoreRoundTripPreservesFindingsRunMetadata"
        status: pass
      - kind: other
        ref: "go test ./src/backend/server ./src/backend/backup -run 'Test(Replay|Retention|Findings|Backup|Restore|RunComparison)' -count=1"
        status: pass
    human_judgment: false

# Phase 25 Plan 03: Authoritative compare CI gates and durable lifecycle evidence

**Configured compare findings now reject runs with bounded exit-3 attribution while preserving queryable evidence across retention, backup/restore, and replay.**

## Performance

- **Duration:** approximately 35 min
- **Started:** 2026-12-17T10:56:00Z
- **Completed:** 2026-12-17T11:31:53Z
- **Tasks:** 3
- **Files modified:** 10 (including 1 created)

## Accomplishments

- Added default and explicit `fail_on` policy resolution with category allowlisting, per-step authoritative evaluation, persisted gate outcome, and ordered bounded triggers.
- Added typed finding-gate errors and CLI exit-code mapping so exit 3 reports only run ID plus step/category/count attribution; reports remain opt-in.
- Rooted findings snapshots for cleanup and verified failed-run metadata and snapshots survive backup/restore.
- Prevented replay from reusing an earlier compare findings cache entry by salting compare publication with the current run ID.

## Task Commits

1. **Task 1: Gate one authoritative compare run and persist its failed evidence** - `56f8b75` (feat)
2. **Task 2: Expand fail_on semantics and multi-step CLI evidence** - `9b83cad` (fix)
3. **Task 3: Retain failed findings across history, replay, cleanup, and backup restore** - `d74039c` (test)
4. **Task 3 replay isolation hardening** - `6c39238` (fix)

## Verification Evidence

- `go test ./src/backend/server ./src/backend -run 'Test(FindingsGate|RunCommand.*Compare|RunExitCode)' -count=1` — PASS.
- `go test ./src/backend/server ./src/backend/backup -run 'Test(Replay|Retention|Findings|Backup|Restore|RunComparison)' -count=1` — PASS.
- `go test ./src/backend/... -count=1` — PASS.
- `git diff --check 9205759..HEAD` — PASS.

## Deviations from Plan

### Auto-fixed Issues

**1. [Rule 1 - Bug] Updated the compare parity fixture for the new default gate**
- **Found during:** Task 1 verification
- **Issue:** The existing non-vacuous parity fixture intentionally contains discrepancies and therefore failed under the newly required default policy.
- **Fix:** Declared an explicit empty `fail_on` override in that parity-only fixture and excluded policy slice shape from the pre-existing parity comparison.
- **Files modified:** `src/backend/server/compare_parity_test.go`
- **Verification:** Full backend test suite passed.
- **Committed in:** `56f8b75`

**2. [Rule 2 - Missing Critical] Prevented replay findings aliasing**
- **Found during:** Task 3 lifecycle review
- **Issue:** The existing step cache could return the original compare snapshot for a replay with identical inputs and recipe.
- **Fix:** Added a run-identity cache salt for compare publication, preserving immutable per-run findings references.
- **Files modified:** `src/backend/server/handlers_runs.go`
- **Verification:** Replay/retention focused suite and full backend suite passed.
- **Committed in:** `6c39238`

**Total deviations:** 2 auto-fixed (Rule 1: 1, Rule 2: 1)
**Impact on plan:** Both changes were required to preserve existing parity coverage and the locked immutable replay contract; no architectural scope change.

## Issues Encountered

- Existing unrelated working-tree changes in `.planning/STATE.md`, `src/backend/duckdb/sqlstep.go`, and untracked `.planning` runtime files were preserved and not staged.

## User Setup Required

None - no external service configuration required.

## Next Phase Readiness

FND-02, FND-05, and FND-06 lifecycle contracts are implemented and backend-tested. The failed run remains queryable through its saved compare summary and findings reference, while retention and restore preserve that evidence.

---
*Phase: 25-findings-reports-ci-and-backend-contracts*
*Completed: 2026-12-17*

## Self-Check: PASSED

- Summary file created.
- Task commits `56f8b75`, `9b83cad`, `d74039c`, and `6c39238` are ancestors of HEAD.
- Unrelated modified and untracked files remain untouched.
