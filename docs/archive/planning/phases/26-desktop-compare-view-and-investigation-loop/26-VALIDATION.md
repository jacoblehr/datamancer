---
phase: "26"
slug: "desktop-compare-view-and-investigation-loop"
# status lifecycle: draft (seeded by plan-phase) → validated (set by validate-phase §6)
# audit-milestone §5.5 distinguishes NOT-VALIDATED (draft) from PARTIAL (validated + nyquist_compliant: false) (#2117)
status: validated
nyquist_compliant: true
wave_0_complete: true
created: "2026-12-17"
---

# Phase 26 — Validation Strategy

> Per-phase validation contract for feedback sampling during execution.

---

## Test Infrastructure

| Property | Value |
|----------|-------|
| **Framework** | Go `testing` (backend); Vitest (UI unit/API); Playwright (e2e) |
| **Config file** | `src/ui/vite.config.ts`, `src/ui/playwright.config.ts` |
| **Quick run command** | `go test ./src/backend/server ./src/backend/duckdb -run 'Test(Findings\|Compare\|SourceRow)' -count=1` and `npm run test --workspace=src/ui` |
| **Full suite command** | `go test ./src/backend/... -count=1 && npm run lint && npm run test --workspace=src/ui && npm run e2e --workspace=src/ui` |
| **Estimated runtime** | ~180 seconds |

---

## Sampling Rate

- **After every task commit:** Run the focused Go package test or focused Vitest file for the task
- **After every plan wave:** Run `go test ./src/backend/server ./src/backend/duckdb -count=1 && npm run test --workspace=src/ui && npm run lint`
- **Before `/gsd:verify-work`:** Full suite must be green
- **Max feedback latency:** 120 seconds

---

## Per-Task Verification Map

Commands replaced 2026-12-18 with the executed plans' real tests (planning-time map was TBD). Each was run green.

| Requirement | Plans | Test Type | Automated Command | Tests | Status |
|-------------|-------|-----------|-------------------|------:|--------|
| VIEW-01 | 26-02 | UI unit | `npm run test --workspace=src/ui -- CompareOptions` | 5 | ✅ green |
| VIEW-02 | 26-01, 26-03, 26-07..09 | UI unit | `npm run test --workspace=src/ui -- compareFindings CompareView compareInvestigation useWorkflowRun` | 29 | ✅ green |
| VIEW-03 | 26-01, 26-03 | UI unit + e2e | `npm run test --workspace=src/ui -- CompareView` · `npm run e2e --workspace=src/ui -- compare` | 18 + 1 | ✅ green |
| VIEW-04 | 26-01 | Go handler/integration | `go test ./src/backend/server ./src/backend/duckdb -run 'Test.*(SourceRows\|Snapshot\|SourceRow)' -count=1` | 11 | ✅ green |
| VIEW-05 | 26-03..09 | UI unit + e2e | `npm run test --workspace=src/ui -- CompareView CompareEntryPoints compareInvestigation` · `npm run e2e --workspace=src/ui -- compare` | 30 + 1 | ✅ green |

*Status: ⬜ pending · ✅ green · ❌ red · ⚠️ flaky*


## Wave 0 Requirements

All Wave 0 items exist and run green: source-row handler tests (`handlers_source_rows_test.go`, `snapshot_test.go`, `snapshot_bounds_test.go`), `CompareOptions.test.tsx`, `CompareView.test.tsx`, `CompareEntryPoints.test.tsx`, `compareInvestigation.test.ts`, `useWorkflowRun.test.ts`, and the Playwright `compare.spec.ts` with its test-only fixture.

---

## Manual-Only Verifications

| Behavior | Requirement | Why Manual | Test Instructions |
|----------|-------------|------------|-------------------|
| Native Tauri desktop walkthrough of the flagship fixture | VIEW-01..05 | Playwright drives the web UI against the sidecar, not the packaged Tauri shell | `npm run dev`; load legacy/replacement fixture; configure compare; run; open the balance finding; fix mapping; rerun; confirm Cleared and prior run unchanged |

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
| Gaps found | 0 |
| Resolved | 0 |
| Escalated | 0 |
