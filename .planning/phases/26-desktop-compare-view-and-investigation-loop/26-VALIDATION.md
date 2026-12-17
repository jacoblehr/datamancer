---
phase: "26"
slug: "desktop-compare-view-and-investigation-loop"
# status lifecycle: draft (seeded by plan-phase) → validated (set by validate-phase §6)
# audit-milestone §5.5 distinguishes NOT-VALIDATED (draft) from PARTIAL (validated + nyquist_compliant: false) (#2117)
status: draft
nyquist_compliant: false
wave_0_complete: false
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

Filled by the planner per task. Requirement-level map from research:

| Task ID | Plan | Wave | Requirement | Threat Ref | Secure Behavior | Test Type | Automated Command | File Exists | Status |
|---------|------|------|-------------|------------|-----------------|-----------|-------------------|-------------|--------|
| TBD | TBD | TBD | VIEW-01 | — | Unrendered params (e.g. `reference_steps`) round-trip unchanged | UI unit + e2e | `npm run test --workspace=src/ui -- CompareOptions` | ❌ W0 | ⬜ pending |
| TBD | TBD | TBD | VIEW-02 | — | N/A | UI unit/API | `npm run test --workspace=src/ui -- compareFindings` | ❌ W0 | ⬜ pending |
| TBD | TBD | TBD | VIEW-03 | — | Page size bounded (100) | UI unit + e2e | `npm run test --workspace=src/ui -- CompareView` | ❌ W0 | ⬜ pending |
| TBD | TBD | TBD | VIEW-04 | source-rows access | Run+step scoped; ids validated and bounded; reserved ordinal column hidden; reads run snapshots only | Go handler/integration | `go test ./src/backend/server -run 'Test.*SourceRows' -count=1` | ❌ W0 | ⬜ pending |
| TBD | TBD | TBD | VIEW-05 | — | Earlier runs immutable and still queryable | Go integration + Playwright | `npm run e2e --workspace=src/ui -- compare` | ❌ W0 | ⬜ pending |

*Status: ⬜ pending · ✅ green · ❌ red · ⚠️ flaky*

---

## Wave 0 Requirements

- [ ] Backend source-row handler/query tests: run scoping, raw expected/reference snapshots, ordinal parsing, reserved-column filtering, unknown IDs, duplicate cap, historical immutability
- [ ] UI `CompareOptions` tests: exact params round-trip, automatic same-name fields, mapping/expression/tolerance editing, named-input save without preview
- [ ] UI `CompareView` tests: summary/filter/paging/detail states and rerun status matching (Cleared / Still present / Changed)
- [ ] Playwright compare fixture/spec: configure → run → open finding → edit mapping → rerun → cleared, prior run still available
- Existing Vitest/Playwright/Go infrastructure is sufficient; no new framework

---

## Manual-Only Verifications

| Behavior | Requirement | Why Manual | Test Instructions |
|----------|-------------|------------|-------------------|
| Native Tauri desktop walkthrough of the flagship fixture | VIEW-01..05 | Playwright drives the web UI against the sidecar, not the packaged Tauri shell | `npm run dev`; load legacy/replacement fixture; configure compare; run; open the balance finding; fix mapping; rerun; confirm Cleared and prior run unchanged |

---

## Validation Sign-Off

- [ ] All tasks have `<automated>` verify or Wave 0 dependencies
- [ ] Sampling continuity: no 3 consecutive tasks without automated verify
- [ ] Wave 0 covers all MISSING references
- [ ] No watch-mode flags
- [ ] Feedback latency < 120s
- [ ] `nyquist_compliant: true` set in frontmatter

**Approval:** pending
