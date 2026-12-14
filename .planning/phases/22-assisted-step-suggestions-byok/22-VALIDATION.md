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
| Refined proposal review → preview → explicit accept → ordinary recipe version | 22-01 | 1 | Roadmap Steps 2–3 / Done-when | T-22-01, T-22-02, T-22-03 | Playwright + backend lifecycle | `npm run e2e --workspace=src/ui -- assist.spec.ts` | Partial | Planned |
| Invalid final refinement and explicit rejection do not mutate workflow/version/output | 22-01 | 1 | Roadmap Step 3 / no-mutation safety | T-22-01, T-22-02 | Go integration + Playwright | `go test ./src/backend/server ./src/backend/assist -run 'Test(Assist|Refine|Version|Workflow)' -count=1` | Partial | Planned |
| Pre-registered threshold and reviewer rubric approved before evaluation | 22-02 | 1 | Roadmap Step 4 | T-22-04, T-22-05, T-22-06 | Manual decision checkpoint | Manual checkpoint; no provider/network call | No | Pending |
| Fixed scan-only versus refined offline evaluation with reviewer effort and variance | 22-03 | 2 | Roadmap Step 4 | T-22-07, T-22-08, T-22-09 | Python evaluator + CLI integration | `python3 scripts/step4-eval.py --cases examples/phase22-eval/cases --offline` | No | Planned |
| Protected unreadable-count row retention through real preview | 22-03 | 2 | Roadmap Step 4 | T-22-08 | Go regression | `go test ./src/backend -run 'Test(Preview|GeneratedDrafts|Step4|Protected)' -count=1` | No | Planned |
| Provider-specific terms/isolation and repeated-run consent | 22-04 | 3 | Roadmap Steps 0 and 4 | T-22-10, T-22-11, T-22-12 | Manual checkpoint | Manual checkpoint; no live call during planning/default verification | No | Pending |

## Wave 0 Requirements

- Existing Go, Python 3, and Playwright infrastructure; no provider key or external network required for offline checks.
- New evaluator paths are `scripts/step4-eval.py` and `examples/phase22-eval/cases/`; protected-row regression is in `src/backend/agent_cmds_test.go`.
- Plan 22-02 must record the threshold before 22-03 executes; plan 22-04 is a separate consent gate and is never part of default CI.
- No formal requirement IDs exist for this phase; roadmap criteria are used without inventing IDs.

## Manual-Only Verifications

| Behavior | Requirement | Why manual | Instructions |
|---|---|---|---|
| Pre-register threshold, expected outputs, reviewer effort, repeats, and variance | Roadmap Step 4 | Product quality bar cannot be inferred from parser/preview success | Complete 22-02 before running the evaluator; require protected-row retention and scan-only comparison. |
| Provider consent, current terms, isolation, and live-model quality | Roadmap Steps 0 and 4 | A stub cannot verify terms, isolation, or authorize spending | Complete 22-03 offline first; then separately approve or reject each synthetic external-provider run in 22-04. |

## Plan / threat synchronization

| Plan | Wave | Depends on | Threat refs | Files |
|---|---:|---|---|---|
| 22-01 | 1 | — | T-22-01..03, T-22-SC | `src/backend/server/handlers_assist_ai_test.go`, `src/backend/server/versions_test.go`, `src/ui/e2e/assist.spec.ts` |
| 22-02 | 1 | — | T-22-04..06, T-22-SC | `22-VALIDATION.md` |
| 22-03 | 2 | 22-01, 22-02 | T-22-07..09, T-22-SC | `scripts/step4-eval.py`, `examples/phase22-eval/cases/`, `src/backend/agent_cmds_test.go` |
| 22-04 | 3 | 22-03 | T-22-10..12, T-22-SC | `22-VALIDATION.md` |

## Validation Sign-Off

- [ ] Every task has an offline automated check or an explicit manual checkpoint with supporting checks
- [ ] Map tasks, waves, and threat refs to the finalized plans
- [ ] No watch mode or external provider in default CI
- [ ] Verify test sampling cadence and record feedback latency
- [ ] Threshold and provider consent decisions remain pending until their checkpoints are completed

**Approval:** pending; this document is a draft and must not be marked validated by planning.
