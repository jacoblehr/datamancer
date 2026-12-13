# Roadmap: Refinery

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

#### Candidate delivery order (not scheduled)

| Slice | Candidate scope | Signal to continue |
| --- | --- | --- |
| 1. Explore and save | Start from a dataset, preview a bounded read-only query in the existing grid, and save the query against a pinned snapshot. Show its input, preview limits, and state if the snapshot is unavailable. | Reopen the reconciliation query and get the same result without changing any source or workflow. |
| 2. Build a dashboard | Reuse saved queries across cards. Start with a single-value metric and a drill-down table; add a chart only where the sample benefits. Preview edits and distinguish zero, no rows, and a failed query. | A reviewer can answer how many exceptions exist and identify the affected rows without writing SQL or leaving the project. |
| 3. Follow recurring runs | Offer an explicit choice between pinning a snapshot and following a workflow's latest successful output. Record the run, snapshot, and query revision behind each observation. | Across two successful runs and one rejected run, a reviewer can compare like-for-like values, reopen the previous result, and tell why the dashboard is stale. |
| 4. Reuse results outside the dashboard | Try a frozen HTML report and selected-column exception export first. Evaluate recipe promotion, CLI metrics, or blocking checks separately so viewing a dashboard cannot change run behavior. | A reviewer can act on the exported exceptions without receiving the full source data; a recipe owner can reproduce any behavior they explicitly adopt. |

#### Extensions to revisit on evidence

| Option | Revisit when |
| --- | --- |
| Shared dashboard filters and typed query parameters | Multiple cards need the same period, category, or status selector and users are maintaining nearly identical queries by hand. |
| Named inputs and saved derived datasets | A second real workflow needs to join snapshots or reuse one query result as a workflow input. Require explicit dataset bindings and lineage before materializing results. |
| Reusable dashboard templates | A second project can reuse the reconciliation layout with different inputs. Test rebinding against contracts and ship definitions without embedding source data or credentials. |
| Query caching and background refresh | Representative datasets make manual refresh too slow. Measure first, then evaluate reuse by query revision, snapshot identities, and parameters. |
| Alerts and metric thresholds | Users repeatedly act on an advisory signal. Try an in-app flag before notifications or checks that block output. |

**Decisions for later:** Project-scoped versus workflow-scoped saved queries; which definitions belong in portable recipes; whether pinned snapshots are retained automatically or must be managed explicitly; how cards show incompatible schema changes. Keep live database querying, source write-back, and hosted sharing outside these candidate slices.
