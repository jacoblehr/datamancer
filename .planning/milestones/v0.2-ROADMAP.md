# Roadmap: Datamancer

## Current Milestone: v0.2 Recurring Cleanup

Focus on the ranked shortlist in the [product roadmap](../docs/ROADMAP.md#ranked-shortlist). Historical work, Phase 10 release readiness, Phase 16 plugin hold, and deferred ideas live there. The [execution plan](../docs/ROADMAP-PLAN.md) defines scope and verification.

## Phases

- [x] **Phase 17: Reconciliation walkthrough** - Teach a safe recurring statement-to-ledger run with existing operations.
- [x] **Phase 18: Repeatable keyed corrections** - Review and reproduce narrow corrections without mutating input data.
- [x] **Phase 19: JSON Lines import (feasibility only)** - Gate complete: no-go, format not implemented.
- [x] **Phase 23: Operation and expression expansion** - Typed SQL expressions, editor preview and cookbook complete. Further operations remain demand-gated. See the [product roadmap](../docs/ROADMAP.md#phase-23--operation-and-expression-expansion).
- [ ] **Phase 22: Assisted step suggestions (BYOK)** - Step 1 (machine-readable CLI: steps, schema, validate, inspect, preview, `--json`) done; the assistant is gated on an unrun experiment. Not a plugin entry point.

## Phase Details

### Phase 17: Reconciliation walkthrough

**Goal**: Ship a synthetic bank statement walkthrough in the sample gallery and CLI examples.
**Depends on**: Existing gallery, named contracts, join, and check support.
**Requirements**: REC-01, REC-02
**Success Criteria** (what must be TRUE):
1. Both clients produce the expected matched, missing, and amount-mismatch results, in stable order.
2. A second period exercises a contract alias; the duplicate-ID fixture rejects before replacing an output.

**Plans**: 1 plan

- [x] 17-01: Pin a headless reconciliation example, wire it into the gallery, and verify parity and the failure path.

### Phase 18: Repeatable keyed corrections

**Goal**: Save, preview, run, and replay one-field corrections using a declared named input snapshot.
**Depends on**: Existing named inputs, provenance/replay, and workflow preview. Follow Phase 17 by priority, not technical dependency.
**Requirements**: COR-01, COR-02, COR-03
**Success Criteria** (what must be TRUE):
1. Desktop preview shows the actual number of changed rows; desktop and headless exports agree and retain source snapshots.
2. Invalid or ambiguous correction keys cannot publish a result.
3. Replay and cache behavior respect the correction snapshot identity.

**Plans**: 1 plan

- [x] 18-01: Implement and verify portable keyed corrections and the desktop preview.

### Phase 19: JSON Lines import

**Goal**: Make an evidence-based go/no-go decision for local JSON Lines import, then add the bounded format only if justified.
**Depends on**: Existing snapshot importer and file input binding. No dependency on Phase 18 or plugins.
**Requirements**: JLI-01
**Success Criteria** (what must be TRUE):
1. Representative producer data passes the documented format, fidelity, and resource-bound smoke tests, or the no-go explains the blocker.
2. On go, activate JLI-02 before planning implementation and verify desktop/CLI parity and atomic failure.

**Plans**: 1 gate; implementation not planned.

- [x] 19-01: [Feasibility gate — no-go](phases/19-json-lines-import/19-01-SUMMARY.md).

### Phase 22: Assisted step suggestions (BYOK)

**Goal**: Give scripts and an optional bring-your-own-key assistant a safe way to propose recipe steps, reusing the existing validate, preview, drift and run paths.
**Depends on**: Existing recipe format, `workflow.Compile` and the engine. No dependency on Phase 16 (plugins stays on hold).
**Details**: [Phase 22 in the product roadmap](../docs/ROADMAP.md#phase-22--assisted-step-suggestions-byok).

**Plans**: Step 1 done; Steps 0, 2–4 unplanned.

## Progress

| Phase | Plans Complete | Status | Completed |
|-------|----------------|--------|-----------|
| 17. Reconciliation walkthrough | 1/1 | Verified (CLI and desktop API) | 2026-12-12 |
| 18. Repeatable keyed corrections | 1/1 | Verified (CLI, desktop API and UI build/tests) | 2026-12-12 |
| 19. JSON Lines import | 1/1 | Gate complete — no-go, implementation deferred | 2026-12-12 |
| 22. Assisted step suggestions | Step 1 of 4 | Step 1 verified (`go test ./src/backend/...`); assistant gated on Step 0 | — |
| 23. Operation and expression expansion | Scoped work complete | [SQL expressions and cookbook verified](phases/23-operation-and-expression-expansion/23-VERIFICATION.md) | 2026-12-14 |

## Backlog

### Phase 999.1: Raw querying imported datasets (CLOSED)

Closed in the 2026-12 simplification: dashboards and saved queries are a separate product. See [docs/ROADMAP.md](../docs/ROADMAP.md#not-doing).
