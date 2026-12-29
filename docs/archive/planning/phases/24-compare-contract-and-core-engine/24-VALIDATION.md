---
phase: "24"
slug: "compare-contract-and-core-engine"
# status lifecycle: draft (seeded by plan-phase) → validated (set by validate-phase §6)
# audit-milestone §5.5 distinguishes NOT-VALIDATED (draft) from PARTIAL (validated + nyquist_compliant: false) (#2117)
status: validated
nyquist_compliant: true
wave_0_complete: true
created: "2026-12-16"
---

# Phase 24 — Validation Strategy

> Per-phase validation contract for feedback sampling during execution.

---

## Test Infrastructure

| Property | Value |
|----------|-------|
| **Framework** | Go `testing` with existing property/parity tests; Vitest for UI |
| **Config file** | Go module defaults; `src/ui` workspace config |
| **Quick run command** | `go test ./src/backend/catalog ./src/backend/workflow ./src/backend/duckdb ./src/backend/server -run 'Compare\|Catalog\|Plan\|Parity' -count=1` |
| **Full suite command** | `go build ./... && go vet ./... && go test ./... && npm run lint && npm test` |
| **Estimated runtime** | ~120 seconds (quick run ~30 seconds) |

---

## Sampling Rate

- **After every task commit:** Run the quick run command (or the task's package-scoped `go test`).
- **After every plan wave:** Run the full suite command.
- **Before `/gsd:verify-work`:** Full suite must be green.
- **Max feedback latency:** 120 seconds

---

## Per-Task Verification Map

Commands replaced 2026-12-18: the planning-time placeholders matched no test (0 tests ran). Each command below was run and executes the listed count of real tests.

| Requirement | Plans | Test Type | Automated Command | Tests | Status |
|-------------|-------|-----------|-------------------|------:|--------|
| CMP-01 | 24-01 | integration | `go test ./src/backend/workflow ./src/backend/server -run 'TestComparePlanUsesOneDeclaredReference\|TestCompareReferenceProvenanceUsesDeclaredInput\|TestRunWithReferenceInput' -count=1` | 3 | ✅ green |
| CMP-02 | 24-01 | unit/integration/parity | `go test ./src/backend/catalog ./src/backend/server -run 'TestCompareValidationRejectsUnsafeShapes\|TestCompareDesktopHeadlessParity\|TestCompareTracerCacheKeyIncludesReferencePreparation\|TestCompareCacheIdentityIncludesReferencePolicy' -count=1` | 4 | ✅ green |
| CMP-03, CMP-04 | 24-02 | DuckDB integration | `go test ./src/backend/duckdb -run 'TestCompareCompositeKeyNormalization\|TestCompareRejectsUnsafeKeyCast\|TestCompareSQLQuotesIdentifiersAndKeepsDirection' -count=1` | 3 | ✅ green |
| CMP-05 | 24-02 | integration/parity | `go test ./src/backend/duckdb ./src/backend/server -run 'TestCompareDesktopHeadlessParity\|TestCompareRejectsDuplicateActualFieldsAndInvalidTolerance' -count=1` | 2 | ✅ green |
| CMP-06 | 24-02 | integration/boundary | `go test ./src/backend/duckdb -run 'TestCompareCompositeKeyNormalization\|TestCompareRelativeToleranceBoundary' -count=1` | 2 | ✅ green |
| CMP-07 | 24-02 | integration | `go test ./src/backend/duckdb -run 'TestCompareDuplicateGroupsAreSingleFindings\|TestCompareWithNullCompositeKeyPublishesMeaningfulRawEvidence\|TestCompareIncludeMatchesIsAnOutputOnlyOption' -count=1` | 3 | ✅ green |
| CMP-08 | 24-03 | unit/integration | `go test ./src/backend/catalog ./src/backend/duckdb -run 'TestCompare(TypedNullAndEmptyString\|ExactDecimals\|IDsStayText\|CalendarDates\|RejectsIncompatibleAndNaiveTemporalTypes\|TypeValidationStructural)' -count=1` | 6 | ✅ green (4 added by validate-phase, 8977874) |
| CMP-09 | 24-04 | parity | `go test ./src/backend/server -run TestCompareDesktopHeadlessParity -count=1` | 1 | ✅ green |

*Status: ⬜ pending · ✅ green · ❌ red · ⚠️ flaky*


## Wave 0 Requirements

All Wave 0 test files exist and run green (`compare_test.go`, `compare_validate_test.go`, `compare_plan_test.go`, server `compare_test.go`, `compare_parity_test.go`). Typed-semantics gaps for CMP-08 (null vs empty string, exact decimals, text IDs, calendar dates) were filled by validate-phase on 2026-12-18.

---

## Manual-Only Verifications

All phase behaviors have automated verification. The desktop compare editor is Phase 26; Phase 24 parity is checked
through the shared server path.

---

## Validation Sign-Off

- [x] All tasks have `<automated>` verify or Wave 0 dependencies
- [x] Sampling continuity: no 3 consecutive tasks without automated verify
- [x] Wave 0 covers all MISSING references
- [x] No watch-mode flags
- [x] Feedback latency < 120s
- [x] `nyquist_compliant: true` set in frontmatter

**Approval:** approved 2026-12-18 (/gsd:validate-phase)

## Validation Audit 2026-12-18

| Metric | Count |
|---|---|
| Gaps found | 1 |
| Resolved | 1 |
| Escalated | 0 |
