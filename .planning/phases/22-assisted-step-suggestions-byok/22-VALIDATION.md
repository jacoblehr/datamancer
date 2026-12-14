---
phase: "22"
slug: "assisted-step-suggestions-byok"
status: draft
nyquist_compliant: false
wave_0_complete: false
created: "2026-12-14"
---

# Phase 22 — Validation Strategy

> Per-phase validation contract. Align the task rows to the final plans before checker review.

## Test Infrastructure

| Property | Value |
|---|---|
| Framework | Go `testing`, Playwright, and repository test infrastructure |
| Config | Root `Makefile`; `src/ui/playwright.config.ts` |
| Quick run command | `go test ./src/backend/assist ./src/backend/catalog ./src/backend/generate ./src/backend/server -run 'Test(Assist|Generate|Catalog|Preview|Materialize|AddStep|GeneratedDrafts)' -count=1` |
| Full suite command | `make test` |
| Browser acceptance | `npm run e2e --workspace=src/ui -- assist.spec.ts` (local stand-in) |

## Sampling Rate

- After each task: run its focused offline check.
- After each wave: run `make test`; run focused browser acceptance if UI behavior changed.
- Before phase verification: full offline suite green; record manual gate evidence separately.

## Per-Task Verification Map

| Task / behavior | Plan | Wave | Requirement | Threat ref | Test type | Automated command | Exists | Status |
|---|---|---|---|---|---|---|---|---|
| Existing refinement validation and no-sample prompt | TBD | TBD | Roadmap Steps 2–3 | TBD | Go unit/integration | `go test ./src/backend/assist ./src/backend/server -run 'Test(Refine|AssistPrompt)' -count=1` | Yes | Pending |
| Accepted/rejected workflow history | TBD | TBD | Roadmap Step 3 | TBD | Browser | `npm run e2e --workspace=src/ui -- assist.spec.ts` | Partial | Pending |
| Protected unreadable-count row and scan-only comparison | TBD | TBD | Roadmap Step 4 | TBD | Offline regression | Pin in plan after evaluator surface is selected | No | Pending |

## Wave 0 Requirements

- Existing Go and Playwright infrastructure; no provider key or external network required for checks.
- Name the new fixture and regression test paths in the plan before any dependent checks run.

## Manual-Only Verifications

| Behavior | Requirement | Why manual | Instructions |
|---|---|---|---|
| Review threshold, provider consent and terms, and real model quality | Roadmap Steps 0 and 4 | A stub cannot verify quality, terms, or authorize spending | Agree threshold before the authorized runs; use synthetic fixtures and separately approve each external provider run. |

## Validation Sign-Off

- [ ] Every task has an offline automated check or an explicit manual checkpoint with supporting checks
- [ ] Map tasks, waves, and threat refs to the finalized plans
- [ ] No watch mode or external provider in default CI
- [ ] Verify test sampling cadence and record feedback latency

**Approval:** pending
