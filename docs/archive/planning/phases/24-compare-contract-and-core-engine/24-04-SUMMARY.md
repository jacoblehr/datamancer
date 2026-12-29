---
phase: 24-compare-contract-and-core-engine
plan: 04
subsystem: compare-engine
tags: [go, duckdb, parity, headless, desktop, documentation]
requires:
  - phase: 24-compare-contract-and-core-engine
    provides: shared compare runner, findings contract, provenance, and summary metadata
provides:
  - desktop/headless compare parity oracle with deterministic repeated-run coverage
  - documented workflow.v1 compare execution and Phase 24 boundary
affects: [phase-25, phase-26, compare]
actuals:
  tokens: 5200
  tasks: 2
  commits: 2
commits: 2
plan_head_before: ef9df49
plan_head_after: 1cb6161
tech-stack:
  added: []
  patterns:
    - shared desktop HTTP and headless runner parity assertions
    - stable side-qualified source ordinals independent of runtime dataset IDs
key-files:
  created:
    - src/backend/server/compare_parity_test.go
  modified:
    - src/backend/duckdb/compare.go
    - src/backend/server/compare_test.go
    - docs/guides/headless.md
    - docs/architecture/overview.md
key-decisions:
  - "Compare source IDs use side plus persisted source ordinal, not runtime snapshot IDs, so identical imports and replays produce identical findings."
  - "Documentation describes only the shipped findings and CompareSummary contract; persistence/query APIs, reports, fail_on, and compare-specific exit policy remain outside Phase 24."
requirements-completed: [CMP-09]
coverage:
  - id: D1
    description: "The flagship renamed-key, composite-key, transform, tolerance, missing/unexpected, duplicate/null fixture produces identical ordered findings through desktop HTTP and headless execution, including repeated runs."
    requirement: CMP-09
    verification:
      - kind: integration
        ref: "src/backend/server/compare_parity_test.go#TestCompareDesktopHeadlessParity"
        status: pass
      - kind: other
        ref: "go test ./src/backend/server -run TestCompareDesktopHeadlessParity -count=1"
        status: pass
    human_judgment: false
  - id: D2
    description: "The compare contract and shared runner boundary are documented for operators without claiming later-phase reporting or failure-policy features."
    verification:
      - kind: other
        ref: "docs/guides/headless.md and docs/architecture/overview.md review"
        status: pass
    human_judgment: false
  - id: D3
    description: "Compare summary metadata remains attached to the compare step while later pipeline output consumes findings."
    verification:
      - kind: unit
        ref: "src/backend/server/compare_test.go#TestCompareFollowingStepsRetainSummaryStepID"
        status: pass
      - kind: integration
        ref: "src/backend/duckdb/compare_test.go#TestCompareSummaryIsIndependentOfMatchRows"
        status: pass
    human_judgment: false
metrics:
  duration: 6min
  completed: 2026-12-16
status: complete
---

# Phase 24 Plan 04: Compare Contract and Core Engine Summary

**Deterministic desktop/headless parity for the complete compare findings and summary contract**

## Performance

- **Duration:** 6 min
- **Started:** 2026-12-16T19:20:00Z
- **Completed:** 2026-12-16T19:26:00Z
- **Tasks:** 2
- **Files modified:** 5

## Accomplishments

- Added a non-vacuous parity fixture covering renamed composite keys, reference preparation, per-side expressions, tolerance, missing/unexpected rows, duplicate/null keys, source IDs, ordered findings, summaries, and repeated identical outputs through desktop HTTP and `RunHeadlessInputs`.
- Made source row IDs stable across replayed imports by using side-qualified persisted source ordinals instead of runtime dataset IDs.
- Documented expected/reference direction, bounded `reference_steps`, typed expressions and tolerance, findings composability, shared desktop/CLI execution, and the Phase 24 boundary.

## Task Commits

1. **Task 1: End-to-end desktop/headless compare parity** - `6f41377` (test/fix)
2. **Task 2: Document and gate the complete compare contract** - `1cb6161` (docs/test)

## Files Created/Modified

- `src/backend/server/compare_parity_test.go` - full desktop/headless parity and repeated-output oracle.
- `src/backend/duckdb/compare.go` - stable side-qualified source ID generation.
- `src/backend/server/compare_test.go` - findings composability and summary linkage regression coverage.
- `docs/guides/headless.md` - CLI compare contract and invocation semantics.
- `docs/architecture/overview.md` - shared runner compare boundary.

## Decisions Made

- Source IDs are derived from the immutable source ordinal and side, not a generated dataset identity, so parity does not drift between data directories.
- Documentation intentionally stops before Phase 25 reporting, persistence/query, `fail_on`, or compare-specific exit behavior.

## Deviations from Plan

### Auto-fixed Issues

**1. [Rule 1 - Bug] Removed runtime dataset IDs from compare source row IDs**
- **Found during:** Task 1 (desktop/headless compare parity)
- **Issue:** Repeated identical imports generated different dataset UUID prefixes, making otherwise identical findings and exported output differ across runs.
- **Fix:** Use the persisted source ordinal with a side-qualified prefix as the stable source row ID.
- **Files modified:** `src/backend/duckdb/compare.go`
- **Verification:** Desktop/headless parity, repeated output, full Go test suite, vet, lint, UI tests, and staticcheck pass.
- **Committed in:** `6f41377`

**Total deviations:** 1 auto-fixed (Rule 1: 1).
**Impact on plan:** Required to satisfy CMP-09 determinism; no new public feature surface was introduced.

## Issues Encountered

None.

## User Setup Required

None - no external service configuration required.

## Next Phase Readiness

CMP-09 is covered by a repeatable parity gate. The compare engine is ready for Phase 25 work on persisted findings/report and failure-policy features without changing desktop/CLI execution semantics.

## Verification

- `go test ./src/backend/server ./src/backend/catalog ./src/backend/workflow ./src/backend/duckdb -run 'TestCompare' -count=1` — PASS
- `go build ./...` — PASS
- `go vet ./...` — PASS
- `go test ./...` — PASS
- `npm run lint` — PASS
- `npm test` — PASS (188 tests)
- `go run honnef.co/go/tools/cmd/staticcheck@v0.8.2 ./...` — PASS

## Self-Check: PASSED

- `src/backend/server/compare_parity_test.go` exists.
- Task commits `6f41377` and `1cb6161` are ancestors of `HEAD`.
- The plan ledger measures 2 commits from `ef9df49` to `1cb6161`.

---
*Phase: 24-compare-contract-and-core-engine*
*Completed: 2026-12-16*
