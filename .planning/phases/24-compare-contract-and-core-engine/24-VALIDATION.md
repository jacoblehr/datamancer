---
phase: "24"
slug: "compare-contract-and-core-engine"
# status lifecycle: draft (seeded by plan-phase) → validated (set by validate-phase §6)
# audit-milestone §5.5 distinguishes NOT-VALIDATED (draft) from PARTIAL (validated + nyquist_compliant: false) (#2117)
status: draft
nyquist_compliant: false
wave_0_complete: false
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

Task IDs are filled in by the planner; each requirement maps to at least one automated test.

| Task ID | Plan | Wave | Requirement | Threat Ref | Secure Behavior | Test Type | Automated Command | File Exists | Status |
|---------|------|------|-------------|------------|-----------------|-----------|-------------------|-------------|--------|
| TBD | TBD | TBD | CMP-01 | — | N/A | integration | `go test ./src/backend/server -run TestCompareNamedReference -count=1` | ❌ W0 | ⬜ pending |
| TBD | TBD | TBD | CMP-02 | — | Reference steps cannot read the primary or another input | unit/integration | `go test ./src/backend/server ./src/backend/workflow -run TestCompareReferenceSteps -count=1` | ❌ W0 | ⬜ pending |
| TBD | TBD | TBD | CMP-03 | — | N/A | DuckDB integration | `go test ./src/backend/duckdb -run TestCompareCompositeKeys -count=1` | ❌ W0 | ⬜ pending |
| TBD | TBD | TBD | CMP-04 | — | N/A | unit/property | `go test ./src/backend/duckdb -run TestCompareKeyNormalization -count=1` | ❌ W0 | ⬜ pending |
| TBD | TBD | TBD | CMP-05 | — | Field expressions stay inside the sandboxed expression compiler | unit/integration | `go test ./src/backend/duckdb -run TestCompareFieldMappings -count=1` | ❌ W0 | ⬜ pending |
| TBD | TBD | TBD | CMP-06 | — | N/A | property/golden | `go test ./src/backend/duckdb -run TestCompareTolerance -count=1` | ❌ W0 | ⬜ pending |
| TBD | TBD | TBD | CMP-07 | — | Duplicate keys never multiply rows | property/integration | `go test ./src/backend/duckdb -run TestCompareClassification -count=1` | ❌ W0 | ⬜ pending |
| TBD | TBD | TBD | CMP-08 | — | N/A | unit/validation | `go test ./src/backend/catalog ./src/backend/duckdb -run 'TestCompare(Type\|Temporal\|Value)' -count=1` | ❌ W0 | ⬜ pending |
| TBD | TBD | TBD | CMP-09 | — | N/A | parity/golden | `go test ./src/backend/server -run TestCompareDesktopHeadlessParity -count=1` | ❌ W0 | ⬜ pending |

*Status: ⬜ pending · ✅ green · ❌ red · ⚠️ flaky*

---

## Wave 0 Requirements

- [ ] `src/backend/duckdb/compare_test.go` — SQL shape, typed values, duplicate/null profiles, tolerance boundaries,
  deterministic ordering.
- [ ] `src/backend/catalog/compare_validate_test.go` — structural contract and error messages.
- [ ] `src/backend/workflow/compare_plan_test.go` — reference-input classification and bounded inline-step rejection.
- [ ] `src/backend/server/compare_test.go` — named-input execution, summary attachment, findings output.
- [ ] `src/backend/server/compare_parity_test.go` — desktop/headless result parity.
- [ ] Stable row-ID fixture and test across CSV and streamed imports.
- [ ] Property tests: category disjointness, no duplicate-key multiplication, deterministic repeated output (following
  `src/backend/duckdb/parity_properties_test.go` and `combine_properties_test.go`).
- [ ] Acceptance fixture: legacy/replacement customer example from CONTEXT.md (1 match, 1 discrepancy, 1 missing,
  1 unexpected).

Adversarial fixtures: null/null and null/empty values; leading-zero IDs; exact decimal boundaries; integer to decimal
widening; text against decimal rejection; date against timestamp; naive timestamp with and without a declared
timezone; duplicate groups on either side; null composite key components; missing and unexpected rows; three differing
fields on one key; repeated identical input snapshots.

---

## Manual-Only Verifications

All phase behaviors have automated verification. The desktop compare editor is Phase 26; Phase 24 parity is checked
through the shared server path.

---

## Validation Sign-Off

- [ ] All tasks have `<automated>` verify or Wave 0 dependencies
- [ ] Sampling continuity: no 3 consecutive tasks without automated verify
- [ ] Wave 0 covers all MISSING references
- [ ] No watch-mode flags
- [ ] Feedback latency < 120s
- [ ] `nyquist_compliant: true` set in frontmatter

**Approval:** pending
