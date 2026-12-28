# Architecture Research

**Domain:** Dataset comparison and reconciliation in the existing ordered-step Datamancer runner  
**Researched:** 2026-12-16  
**Confidence:** HIGH

## Standard Architecture

### System Overview

Datamancer should add comparison as another validated, DuckDB-backed workflow step, not as a second workflow engine:

```text
workflow.v1 YAML
    |
    v
workflow.Compile / recipe validation
    |
    v
server.runWorkflow (one ordered primary pipeline)
    |                         \
    |                          \-- compare side plan: reference input + inline pre-steps
    v
DuckDB snapshots -----------------------> findings snapshot
    |                                      |
    |                                      +-- run metadata: summary, policy, exit outcome
    +-- stable __dm_row_id                 +-- CSV/JSON/HTML report artifacts
    |
SQLite runs/provenance <------------------+-- API/UI query and drill-through
```

The primary pipeline remains the only persisted execution plan. A compare step temporarily prepares its right-hand relation from a named reference input, applies the comparison join and rules in DuckDB, and publishes a findings dataset. Desktop and headless callers continue through `server.runWorkflow` / `RunHeadlessInputs`.

### Component Responsibilities

| Component | Responsibility | Typical implementation |
|---|---|---|
| `src/backend/recipe/recipe.go` | Serialize/deserialize the compare configuration in `workflow.v1` | Add typed validation around the existing generic `StepSpec.Config`; preserve YAML portability |
| `src/backend/domain/step.go` | Define `OpCompare` and compare config types | Add key mappings, field rules, tolerances, right-side pre-steps, and policy fields |
| `src/backend/workflow/plan.go` | Validate compare references and nested pre-steps without introducing graph semantics | Compile the outer ordered steps and validate the bounded inline right-side plan |
| `src/backend/server/handlers_runs.go` | Bind both inputs, execute the right-side preparation, publish findings, and retain run outcome | Add a compare branch in `runStep` or a dedicated `runCompareStep` service called by it |
| `src/backend/duckdb/` | Generate deterministic comparison SQL and bounded row/value queries | New `compare.go` plus row-id, duplicate, tolerance, and findings queries |
| `src/backend/domain/run.go` | Carry compare outcome and trace references | Add `CompareResults`/summary and findings artifact metadata; retain JSON-in-`runs.data` storage initially |
| `src/backend/store/store.go` | Persist run JSON and retain referenced findings/trace snapshots during GC | No separate findings table is needed for the first implementation; extend retention roots |
| `src/backend/server/handlers_report.go` and `src/backend/report/` | Export findings as CSV/JSON/HTML and augment existing run report | Reports read the findings snapshot, not a large JSON blob in SQLite |
| `src/backend/server/headless.go` and CLI dispatch | Map compare outcome to CI exit codes while using the same runner | Reuse `IsCheckFailed` and the existing exit-code mapping, adding compare policy details |
| `src/backend/server/lineage.go` | Describe compare inputs, findings output, and row-level trace only through product APIs | Keep OpenLineage schema-level; do not put cell values in lineage events |
| `src/ui/src/api/workflow.ts` and `src/ui/src/types/` | Typed compare/run/report/trace contracts | Add APIs for findings pages, summary, trace, and report export |
| `src/ui/src/views/workflow/` | Configure compare steps and show run result | Add `CompareStepEditor`, `CompareSummary`, and findings navigation |
| `src/ui/src/views/` / `views/grid/` | Render cell diffs and source-row drill-through | Add `CompareView`/`CompareFindingsGrid` using bounded pages and existing grid primitives |

## Recommended Project Structure

```text
src/backend/
├── domain/compare.go                 # CompareSpec, finding, summary, trace contracts
├── duckdb/compare.go                 # SQL generation and findings/trace queries
├── duckdb/row_identity.go            # stable source row-id helpers and migration behavior
├── workflow/plan.go                  # outer and bounded inline-plan validation
├── recipe/recipe.go                  # workflow.v1 representation (generic config retained)
├── server/compare.go                 # compare execution, persistence, export shaping
├── server/handlers_compare.go        # findings, trace, and compare report endpoints
├── server/handlers_runs.go            # invoke compare step and finalize run outcome
├── server/handlers_report.go          # route compare report formats
├── store/store.go                     # retention roots/schema version only if needed
└── report/compare.go                  # CSV/JSON/HTML compare rendering

src/ui/src/
├── api/compare.ts                     # findings, summary, trace, report APIs
├── types/compare.ts                   # frontend DTOs
├── views/workflow/CompareStepEditor.tsx
├── views/CompareView.tsx
├── views/compare/CompareFindingsGrid.tsx
├── views/compare/CompareSummary.tsx
├── views/compare/ValueTracePanel.tsx
└── views/grid/                       # reuse bounded paging, filtering, highlighting
```

### Structure Rationale

- Keep compare execution in the server/duckdb boundary because the backend is authoritative and already owns `runWorkflow`, snapshots, checks, and exports.
- Keep findings as a normal immutable dataset artifact so the existing grid, export, snapshot, and retention mechanisms can be reused.
- Keep the right-side preparation inline in the compare config rather than creating reusable recipe references. This preserves the explicit no-DAG constraint and prevents hidden dependencies between independently versioned recipes.
- Use a separate `domain/compare.go` rather than expanding `domain/run.go` with many anonymous maps; run JSON should contain a compact result reference and summary, not all findings.

## Architectural Patterns

### Pattern 1: Compare as a terminal analysis step with a findings output

**What:** `compare` consumes the current transformed primary dataset and one named reference input. It emits a findings table as the step dataset. The run also records a `CompareResult` summary and an artifact containing the findings dataset ID plus source dataset IDs.

**When to use:** Whenever the workflow's purpose is reconciliation. The compare step should normally be last; validation should reject or clearly warn about transforms after it because their input is findings, not the original primary rows.

**Trade-offs:** A findings output is composable and exportable, but it changes the meaning of the final workflow output. Preserve the compared primary and right-side snapshots in compare metadata so the UI can drill through them. Do not silently pass through the primary dataset: that would make the exported result disagree with what CI evaluated and would require a second implicit output channel.

Suggested config:

```yaml
- id: reconcile
  name: Reconcile migrated customers
  op: compare
  params:
    input: migrated_customers       # named reference input; primary is current pipeline
    keys:
      - left: customer_id
        right: legacy_id
      - left: region
        right: region_code
    fields:
      - left: email
        right: email_address
        transform: trim_lower
      - left: balance
        right: account_balance
        transform: decimal
        tolerance: {absolute: "0.01", relative: "0.0001"}
    reference_steps:
      - op: trim
        column: legacy_id
      - op: cast
        column: account_balance
        params: {type: decimal}
    duplicate_policy: finding       # finding, not silent row multiplication
    discrepancy_policy: fail        # fail CI when non-match findings exist
```

The exact YAML can remain generic under `params`, but validation should normalize it into typed `domain.CompareSpec` before execution.

### Pattern 2: Bounded inline right-side plan, not a referenced recipe

**What:** The right side is a named input contract plus an ordered `reference_steps` array scoped to this compare step. These steps are executed against the reference snapshot only, with the same transform compiler and DuckDB implementation as normal steps. They cannot reference the primary, another reference, or a nested compare.

**Why this recommendation:** A referenced recipe would introduce version selection, its own primary-input semantics, nested input binding, cache invalidation, and effectively a DAG while pretending to be a list. Inline pre-steps are visible in one recipe, deterministic, easy to hash in provenance, and compatible with desktop/CLI parity.

**Trade-offs:** Inline steps are less reusable and can duplicate cleanup logic. Accept that duplication for v0.3; later add a deliberately explicit reusable transform template only if real examples justify it. Do not permit arbitrary outer step IDs or `before/after` references inside `reference_steps`.

### Pattern 3: Findings as rows, summary as run metadata

**What:** Each finding is a row in a Parquet-backed dataset. Recommended columns are:

```text
finding_id, category, key_json, left_row_id, right_row_id,
field, left_column, right_column, expected, actual,
tolerance_json, rule, compare_step_id
```

Categories are `match`, `value_discrepancy`, `missing`, `unexpected`, and `duplicate_key`; normally only non-match rows need to be emitted, with match counts retained in the summary. `expected`/`actual` are typed-safe display values (plus normalized text where necessary), not lossy Go formatting.

`CompareResult` stored in `domain.Run` should contain source dataset IDs, findings dataset ID, counts by category, total findings, policy, and whether the policy failed. The findings artifact contains the large data. This makes `GET /runs/{id}` cheap and keeps SQLite metadata bounded while retaining reproducibility.

### Pattern 4: Compare policy is a check outcome, not an engine error

**What:** Always publish the findings snapshot and summary after a valid comparison. If `discrepancy_policy: fail` and findings exist, set the run's check/compare failure details and prevent the normal export target from being written, matching existing `assert` and drift behavior. The findings artifact remains available for diagnosis and report export.

**Why:** A comparison that found differences completed successfully as analysis; treating it as an unhandled SQL failure loses the evidence users need. The headless command can still return exit code 3 through the existing check-failure path. A clean comparison returns 0. Invalid recipe/binding returns the existing validation/binding code; cancellation and operational errors retain existing behavior.

Implement `IsCheckFailed` to recognize a compare check failure (or wrap it as `duckdb.CheckError`) and extend the CLI's existing result-to-exit-code mapping. Do not invent a desktop-only exit path.

### Pattern 5: Stable row identity plus retained snapshots for tracing

**What:** Add an internal `__dm_row_id` at import/canonicalization time, derived deterministically from the source snapshot and original row ordinal (or a collision-safe hash plus ordinal). Preserve it through cell, filter, sort, join, and compare operations. For a reference side, carry a separate side-qualified ID. Findings store the IDs, not just display keys.

For value tracing, expose a trace query that uses retained per-step snapshots and the row ID to read the row at each prefix. Existing `Run.StepDatasetIDs` already retains one snapshot per executed step; extend step snapshots to guarantee row identity and record the right-side inline-step snapshots in `CompareResult`. The trace response can include:

```text
source row -> step id/name/op -> intermediate value -> compare rule
                                               expected / actual / tolerance / failure
```

**Cost and recommendation:** This is more reliable than re-executing prefixes: re-execution is expensive, can diverge after recipe/input changes, and cannot explain a run after retention. It costs one hidden column and additional snapshot disk for already-retained prefixes; reference-side snapshots add bounded cost. Do not materialize a full per-cell event log for 100k rows. Query only the selected key/row and selected field. For row-destroying operations such as aggregate, preserve a provenance JSON/list where feasible and mark trace as many-to-one; do not fabricate a single source row.

## Data Flow

### Request Flow

```text
User edits compare step
  -> WorkflowView / CompareStepEditor
  -> workflowApi.updateStep
  -> PUT /workflows/{id}/steps/{stepId}
  -> recipe + workflow validation

User runs workflow (desktop or CLI)
  -> POST /workflows/{id}/run or RunHeadlessInputs
  -> prepareRunInputs binds primary + named reference
  -> runWorkflow executes ordered primary steps
  -> runCompareStep prepares inline right steps and DuckDB compare SQL
  -> findings snapshot + CompareResult + artifacts
  -> existing run persistence/events/report/export path

User opens finding
  -> GET /runs/{id}/compare/findings?page... or bounded dataset rows
  -> finding row IDs
  -> GET /runs/{id}/compare/trace?findingId=...&field=...
  -> source and per-step snapshots queried by __dm_row_id
```

### State Management

Use existing workflow/run stores for lifecycle state, and add a compare store only for the currently viewed findings page, filters, selected finding, and trace. Do not load all findings into Zustand or the webview. The findings grid should use the same bounded paging/filtering approach as `useIncrementalRows` and `GridView`.

### Key Data Flows

1. **Two-input binding:** The primary remains the workflow's sole unqualified input. `params.input` identifies the right-side contract, using the current `ReferencedInputs`, `prepareRunInputs`, and reference binding behavior.
2. **Right-side preparation:** Resolve the named reference snapshot, run only its validated inline steps, and retain their snapshots under the run. No nested workflow scheduler or graph is introduced.
3. **Comparison:** DuckDB performs duplicate detection first, then a full outer keyed comparison. Composite keys are normalized as tuples; null-key behavior is explicit and classified, never allowed to disappear through SQL equality. Field rules produce one finding per field discrepancy, while missing/unexpected are row findings.
4. **Publication:** Findings become an immutable dataset and artifact. The run JSON stores summary/source references. HTML/CSV/JSON exporters stream findings from DuckDB.
5. **Drill-through:** The UI requests bounded source rows using stored dataset IDs and row IDs, then requests the trace from retained prefix snapshots. Editing the recipe simply reruns via the existing run path; the prior run remains immutable.
6. **Benchmark:** Add a generated sample project and a Go benchmark/test around the same `runWorkflow`/DuckDB path, measuring wall time, peak/budget memory, finding counts, and defect recall at 100k rows. Do not create a benchmark-only execution implementation.

## Scaling Considerations

| Scale | Architecture Adjustments |
|---|---|
| 0-1k rows | Full findings and summary queries are adequate; retain all compare step snapshots for excellent tracing. |
| 100k rows (v0.3 benchmark) | Stream findings exports, page UI queries, avoid Go row materialization, use DuckDB temp/spill budgets, and index/filter by finding category/key where practical. Keep only selected-row trace reads. |
| 1M+ rows | Consider partitioned findings or persisted DuckDB indexes only after measurement; keep the same API and snapshot contract. Do not precompute per-cell lineage for every row. |

### Scaling Priorities

1. **First bottleneck:** comparison SQL and duplicate/key normalization. Profile full outer joins, composite-key casts, and tolerance expressions on the synthetic 100k fixture.
2. **Second bottleneck:** report/UI materialization. Ensure CSV/JSON/HTML are streamed or bounded and never serialize all findings into `Run` or React state.
3. **Third bottleneck:** retention disk usage from per-step snapshots. Apply existing run retention consistently, but retain the snapshots referenced by a recent compare result and its trace contract.

## Anti-Patterns

### Anti-Pattern 1: Referenced recipes or a hidden compare DAG

**What people do:** Let a compare step point at another recipe and recursively execute it.

**Why it's wrong:** It creates ambiguous binding/version/cache semantics, violates the ordered-step product constraint, and breaks the claim that desktop and CLI execute one simple plan.

**Do this instead:** Use a named reference input with a bounded inline `reference_steps` list.

### Anti-Pattern 2: Returning the primary passthrough while hiding findings elsewhere

**What people do:** Make compare appear to produce the primary output and store discrepancies only in logs or a report.

**Why it's wrong:** Exported output, UI state, and CI evaluation no longer describe the same result; findings become hard to page, retain, and replay.

**Do this instead:** Make findings the compare step dataset and publish source datasets as explicit metadata/artifact references.

### Anti-Pattern 3: Re-executing recipe prefixes for every trace

**What people do:** Re-run the workflow from the beginning whenever a user opens a cell trace.

**Why it's wrong:** It is O(number of traces × workflow cost), can vary after input/recipe changes, and cannot explain retained historical runs reliably.

**Do this instead:** Preserve stable row IDs and query retained per-step snapshots for the selected row. Re-execution is only a fallback for old runs without row identity.

### Anti-Pattern 4: Store every finding in SQLite run JSON

**What people do:** Embed all discrepancy rows in `runs.data` for convenience.

**Why it's wrong:** Metadata grows with the dataset, run listing becomes slow, and JSON export/reporting duplicates the storage layer.

**Do this instead:** Store findings in Parquet and only summary/reference metadata in the run.

## Integration Points

### External Services

There are no new external services. CSV/JSON/HTML report generation uses the existing exporter/report boundaries; CI uses the existing headless process exit behavior. The benchmark uses generated local files and DuckDB only.

### Internal Boundaries

| Boundary | Communication | New vs modified |
|---|---|---|
| Recipe ↔ workflow compiler | typed normalization/validation | **Modified:** `recipe/recipe.go`, `workflow/plan.go` |
| Workflow compiler ↔ server runner | `PlannedStep` with `OpCompare` | **Modified:** `domain/step.go`, `server/handlers_runs.go` |
| Runner ↔ DuckDB | compare SQL and snapshot APIs | **New:** `duckdb/compare.go`, row identity helpers |
| Runner ↔ metadata store | run JSON + artifact dataset references | **Modified:** `domain/run.go`, retention in `server/maintenance.go`; likely no new table |
| Reports/export ↔ findings | dataset ID and streaming queries | **Modified/New:** `server/handlers_report.go`, `report/compare.go`, compare handlers |
| Backend ↔ UI | bounded findings/summary/trace DTOs | **New:** compare API/types/handlers; **Modified:** workflow run UI |
| Source snapshots ↔ trace | hidden stable row ID | **Modified:** import/canonicalization and transform SQL generation |
| CLI ↔ compare policy | existing run outcome mapping | **Modified:** headless/main command handling, tests |

## Suggested Build Order and Dependencies

1. **Execution contract and schema:** Define `CompareSpec`, finding categories, summary, policy, recipe sketch, and validation rules. Add fixture tests for composite keys, transforms, tolerances, nulls, duplicates, missing, and unexpected rows.
2. **Stable identity and snapshot contract:** Add `__dm_row_id` at import/canonicalization and preserve it through existing operations. Establish retention tests before relying on it for trace.
3. **DuckDB compare engine:** Implement right-side inline step execution, duplicate detection, full comparison SQL, finding snapshot publication, and 100k benchmark fixture. This depends on steps 1–2.
4. **Runner/persistence integration:** Add compare branch to `runWorkflow`, compare metadata/artifacts, check policy, report retention, and replay/provenance behavior. Reuse existing `Run.StepDatasetIDs`, `RunCheckFailure`, events, and artifact publication.
5. **Headless/report/exit behavior:** Add CSV/JSON/HTML findings export and CI exit mapping; test that findings survive a discrepancy exit and normal output is not written under fail policy.
6. **Backend query APIs:** Add bounded findings/summary/source-row/trace endpoints and typed contracts. This depends on persisted findings and row identity.
7. **Desktop editor and compare view:** Add compare step editing, summary, diff grid, cell highlighting, source drill-through, trace panel, and edit-and-rerun. Reuse `WorkflowView`, `StepStack`, `GridView`, `workflowApi`, and `useRunStream` rather than a parallel workbench.
8. **Hardening:** Run recipe parity tests for desktop/headless, replay/retention tests, 100k performance and memory measurements, report golden tests, and full UAT.

Do not start the UI before the findings schema and trace contract are stable; do not optimize the benchmark before the DuckDB comparison plan is measured.

## Sources

- `/home/jake/workspace/refinery/docs/architecture/overview.md` — existing system boundaries and invariants
- `/home/jake/workspace/refinery/.planning/PROJECT.md` — v0.3 scope and no-DAG constraint
- `src/backend/workflow/plan.go` — ordered plan compilation and named reference classification
- `src/backend/server/handlers_runs.go` — shared desktop/headless run execution and check handling
- `src/backend/server/headless.go` — shared headless path and existing outcome helpers
- `src/backend/domain/run.go` — run provenance, step snapshots, checks, and artifacts
- `src/backend/duckdb/combine.go` — existing join/composite-key and duplicate-reference behavior
- `src/backend/server/handlers_report.go` — existing HTML report integration
- `src/backend/server/lineage.go` — existing schema-level lineage boundary
- `src/ui/src/api/workflow.ts` and `src/ui/src/views/WorkflowView.tsx` — existing frontend execution and workflow editing boundaries

---
*Architecture research for: Datamancer v0.3 Compare*
*Researched: 2026-12-16*
