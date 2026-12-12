# Roadmap: Refinery

## Current Milestone: v0.2 Recurring Cleanup

Focus on the ranked shortlist in the [product roadmap](../docs/ROADMAP.md#ranked-shortlist). Historical work, Phase 10 release readiness, Phase 16 plugin hold, and deferred ideas live there. The [execution plan](../docs/ROADMAP-PLAN.md) defines scope and verification.

## Phases

- [x] **Phase 17: Reconciliation walkthrough** - Teach a safe recurring statement-to-ledger run with existing operations.
- [x] **Phase 18: Repeatable keyed corrections** - Review and reproduce narrow corrections without mutating input data.
- [x] **Phase 19: JSON Lines import (feasibility only)** - Gate complete: no-go, format not implemented.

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

## Progress

| Phase | Plans Complete | Status | Completed |
|-------|----------------|--------|-----------|
| 17. Reconciliation walkthrough | 1/1 | Verified (CLI and desktop API) | 2026-12-12 |
| 18. Repeatable keyed corrections | 1/1 | Verified (CLI, desktop API and UI build/tests) | 2026-12-12 |
| 19. JSON Lines import | 1/1 | Gate complete — no-go, implementation deferred | 2026-12-12 |

## Backlog

### Phase 999.1: Raw querying imported datasets (BACKLOG)

**Goal:** Let users run raw queries directly against imported datasets, use query results to define custom metrics and cards, and arrange those cards into custom dashboards.
**Requirements:** TBD
**Plans:** 0 plans

Plans:
- [ ] TBD (promote with /gsd:review-backlog when ready)

#### Potential integrations (unscheduled)

| Existing feature | Backlog option |
| --- | --- |
| Grid, Profile, and Charts | Start a query from the current grid filter or a profile finding. Save the result as a KPI, chart, or table card, and let a card open the matching rows in the grid. |
| Workflow and SQL steps | Explore an imported snapshot, a named reference, or a workflow result. Offer explicit promotion of a suitable saved query into the existing SQL step, with preview against the recipe's input contract. Editing a dashboard should never change a recipe. |
| Runs, replay, and HTML reports | Pin a metric to a run's snapshots and query revision so it can be reproduced. Compare compatible runs in a trend card, distinguish missing values from zero, and optionally include frozen card results in the existing HTML report. Extends [quality trends across runs and keyed snapshot comparisons](../docs/ROADMAP.md#new-ideas-to-explore). |
| Data checks and contracts | Let users review a metric as an advisory signal first, then explicitly promote it into a threshold check if it proves useful. If promoted, use the existing desktop/headless rejection behavior; simply adding a metric to a dashboard must not block publication. |
| Inbox automation and headless runs | Refresh cards from the latest successful run and show its timestamp. A failed or rejected run leaves the last good values visible but flagged. Later, evaluate emitting the same metrics from CLI/CI without opening the desktop. |
| Reconciliation and exports | Use the existing reconciliation sample for a dashboard with unmatched counts and amount differences. Drill into exceptions, then export only selected keys and reason columns for review, building on the [exception handoff idea](../docs/ROADMAP.md#new-ideas-to-explore). |

**Suggested first experiment:** In the reconciliation sample, save one read-only query against a pinned snapshot, show its exception count in a card, and open the same exceptions in the grid. Keep queries bounded and limited to explicitly selected local snapshots, with no source writes, external file reads, or network access.

**Decisions for later:** Pinned snapshot versus latest successful output; project-scoped versus workflow-scoped saved queries; which definitions belong in portable recipes; how cards show schema changes, stale data, or missing snapshots.
