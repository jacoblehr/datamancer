# Phase 26: Desktop Compare View and Investigation Loop - Research

**Researched:** 2026-12-18
**Domain:** React/Tauri desktop workflow UI, Go HTTP handlers, DuckDB immutable snapshots
**Confidence:** HIGH

<user_constraints>
## User Constraints (from CONTEXT.md)

### Locked Decisions

### Carried forward (locked by Phases 24 and 25)

- Current dataset = expected, reference input = actual. Categories `match`, `value_discrepancy`, `missing`, `unexpected`, `duplicate_key`; field results `equal`, `tolerated`, `different`.
- One finding row per differing or tolerated field; one row per missing, unexpected or duplicate record. Canonical deterministic order. Source row IDs are side-qualified import ordinals (`expected:N`, `actual:N`) in `expected_row_ids` / `actual_row_ids`.
- Findings and summary are persisted per run and compare step before downstream steps, and queried with `GET /runs/{id}/compare/{stepId}/findings` (category, field, exact full normalized key as JSON, offset/limit). Runs never overwrite earlier findings.
- Recipes stay YAML (`workflow.v1`); manual editing of compared values is out of scope.

### Where the view lives

- **D-01:** Add a new workbench mode `compare` (alongside grid, profile, transform, binding in `src/ui/src/views/workflow/workbenchModes.ts`). It is available when the selected step is a compare step and a saved run has findings for that step. It gets the full workbench width. — **Reversibility:** costly — mode wiring touches `WorkflowView`, `WorkflowToolbar`, keyboard shortcuts and the step cursor.
- **D-02:** Entry points: a findings count badge on the compare step in the step stack; an "Open findings" link in the run bar and in the runs inspector for runs with compare summaries.
- **D-03:** Configuring stays in transform mode (the compare editor form, D-09). The compare mode is for investigating; the two are linked by the edit actions in D-17.

### Diff layout and filters

- **D-04:** The findings table pages finding rows (the backend's unit), so totals and paging are exact. Columns: the key columns, field, expected, actual, delta, tolerance. `different` cells are highlighted as an error, `tolerated` cells as a warning and show delta and effective tolerance. Missing and unexpected rows show an empty, explicitly labelled absent side. Duplicate rows show reason (`duplicate` / `null_key`) and row count.
- **D-05:** Opening a finding shows a record detail drawer: the whole record side by side (expected row vs actual row, aligned by mapped column) with every differing cell highlighted. Its data comes from a findings query filtered on that exact key (all fields for the key) plus the source rows (D-13). No new grouped "per-record" backend query.
- **D-06:** Summary counts come from the run's compare summary and are shown above the table. Category chips show counts and act as the category filter. Also: a field dropdown and one exact-match input per key column (the full composite key is required, per Phase 25). Partial-key search stays deferred.
- **D-07:** Page size 100, bounded by the backend limit.
- **D-08:** One-sided columns from the summary are listed (they are not errors) so users can see what was not compared.

### Compare editor form

- **D-09:** A dedicated compare options form in transform mode (new component next to `RowOptions` / `MappingOptions`; `TransformView` already lists `compare` under Combine but has no options for it). Sections:
  - **Input picker** of declared named inputs, following `CorrectionsEditor`'s pattern.
  - **Key pairs:** rows of expected column / actual column with per-key normalisation toggles (trim, case, cast). Add, remove and reorder (positional mapping matters).
  - **Field table:** same-named columns are listed automatically (implicitly compared), each with an ignore checkbox and absolute/relative tolerance inputs. "Add mapping" pairs differently named columns and can attach a per-side transform/expression, reusing `ExpressionOptions`.
  - **`include_matches`** toggle.
  - **`fail_on`** as category checkboxes with the default (all except `match` and `tolerated`) shown.
- **D-10:** `reference_steps` are shown as a read-only ordered list with a link to edit them in the recipe panel. Nested step editing in the form is out of scope for this phase.
- **D-11:** A compare step can be saved without a preview, like `join` and `union` with a named input.
- **D-12:** The form round-trips the existing recipe params exactly; it must not drop or rewrite params it does not render (for example `reference_steps`). — **Reversibility:** costly — silently rewriting saved recipes would break users' versioned YAML.

### Source-row evidence

- **D-13:** "Original source rows" means the raw imported rows looked up by import ordinal, before any transform. Intermediate values belong to Phase 27's trace.
- **D-14:** Rows are read from the run's recorded input snapshots, never from the current files, so evidence for an old run stays correct after inputs change. New backend endpoint, roughly `GET /runs/{id}/compare/{stepId}/source-rows?ids=…`, scoped to the run and step like the findings endpoint. For the actual side the snapshot is the reference input before `reference_steps`. — **Reversibility:** costly — a new public backend contract the UI and Phase 27 will build on.
- **D-15:** Show all source columns, with the mapped and compared columns pinned first and the differing field highlighted.
- **D-16:** Duplicate groups list every row in the group, capped (around 50) with the total count shown.

### Edit-and-rerun loop

- **D-17:** Actions from a finding:
  - "Edit field mapping" opens the compare editor at that field's row (tolerance, transform, ignore).
  - "Edit key mapping" for missing, unexpected and duplicate-key findings (key pairs and normalisation).
  - "Go to step…" lists the earlier steps and opens the chosen one in transform mode.
- **D-18:** Rerun is a full run that creates a new run record; previews do not persist findings and cannot be the evidence. Unsaved edits must be saved first, using the existing `UnsavedChangesNotice` pattern.
- **D-19:** After the rerun the compare view switches to the new run and shows a "vs previous run" strip: the change in each category count, and the status of the finding the user started from — **cleared**, **still present** or **changed** — matched on category + normalized key + field, using the key-filtered findings query on the new run.
- **D-20:** A run picker shows earlier runs' findings read-only. Nothing in the loop mutates an earlier run.

### Claude's Discretion

- Component names and file split; exact colours and tokens (to be settled by the UI-SPEC).
- How the field dropdown gets its options (summary metadata vs a distinct-field query) and how the editor gets the reference columns after `reference_steps`.
- Drawer vs split-panel mechanics, keyboard navigation, and the exact cap for duplicate groups.
- How the originating finding is carried across the rerun (URL/state) and how "changed" is defined in detail (for example same key and field but different category or values).
- Endpoint parameter shape for source rows and its bound.

### Deferred Ideas (OUT OF SCOPE)

- Partial-key search in the findings filter (carried from Phase 25; revisit only with evidence).
- Editing `reference_steps` inside the compare form (read-only list plus recipe link for now).
</user_constraints>

> Note: The authoritative verbatim decisions are in `26-CONTEXT.md`; this research follows them and does not reopen deferred ideas.

<phase_requirements>
## Phase Requirements

| ID | Description | Research Support |
|----|-------------|------------------|
| VIEW-01 | Configure a compare step in desktop without YAML | Compare editor must preserve the backend params contract and use the existing transform save path. |
| VIEW-02 | Show summary counts and filter findings by category, field, and key | `CompareSummary` is persisted on each run; the findings endpoint already returns `{summary, page}` and accepts category, field, exact complete composite key, offset, and limit. |
| VIEW-03 | Show paged side-by-side findings with highlighted differences | Findings rows are one-field-per-row and canonically ordered; the UI must page rows, group exact-key detail requests, and render semantic cell states. |
| VIEW-04 | Show original source rows from both inputs | Run provenance records raw captured input snapshot IDs; source ordinals are persisted in Parquet and source IDs are side-qualified ordinals. |
| VIEW-05 | Edit mapping/step, rerun, detect finding status, retain old runs | Existing workflow edit, save-then-run, polling, run-history, and immutable run/finding storage patterns provide the loop. |
</phase_requirements>

## Summary

Phase 26 is primarily a vertical UI slice over already-shipped compare/finding contracts, with one deliberately small backend addition: a run-scoped source-row lookup by persisted import ordinal. The backend already persists `CompareSummary` per compare step, stores each findings artifact as an immutable dataset, and resolves findings through `run.CompareSummaries[stepId]`; the UI should consume those contracts rather than recalculate comparison semantics. [VERIFIED: `src/backend/domain/run.go:33-35,137-170`; `src/backend/server/handlers_findings.go:15-54`]

The highest-risk planning areas are contract fidelity and state wiring. The compare editor must retain unrendered params such as `reference_steps`, preserve the saved `input` form value while the runner later resolves it to a dataset, and emit the exact key/field shapes accepted by `compareMappings` and `compareFields`. The investigation surface should become a new full-width `compare` panel mode, while transform mode remains the editing surface. [VERIFIED: `src/backend/duckdb/compare.go:322-420`; `src/backend/server/bounded_execution.go:154-214`; `src/ui/src/views/workflow/workbenchModes.ts:1-2`; `src/ui/src/views/WorkflowView.tsx:86-118,305-410`]

**Primary recommendation:** Implement in vertical seams: first add run-scoped source-row retrieval and typed UI API models, then build the compare editor with lossless param round-tripping, then add the compare workbench/findings drawer, and finally connect edit-save-run-result state to the existing run polling/history flow.

## Architectural Responsibility Map

| Capability | Primary Tier | Secondary Tier | Rationale |
|------------|-------------|----------------|-----------|
| Compare options editing | Browser / Client | API / Backend | Form state and navigation belong in React; persistence remains the existing workflow step update endpoint. |
| Findings summary/filter/page | API / Backend | Browser / Client | Backend owns authoritative persisted findings and bounded filters; UI owns controls and presentation. |
| Diff/detail rendering | Browser / Client | API / Backend | UI aligns finding/source values and highlights cells; backend supplies immutable bounded data. |
| Historical source-row evidence | Database / Storage | API / Backend | Raw Parquet snapshots and ordinals are the evidence source; handler enforces run/step scoping and bounds. |
| Save and rerun | API / Backend | Browser / Client | Existing scheduler/run lifecycle creates immutable run records; UI follows status and switches only after findings persist. |

## Standard Stack

### Core

| Library / subsystem | Version | Purpose | Why Standard |
|---|---:|---|---|
| React | `[VERIFIED: src/ui/package.json:16-17]` `19.3.1` | Desktop workbench surfaces and form state | Existing UI stack. |
| TypeScript | `[VERIFIED: src/ui/package.json:27-30]` `7.0.2` UI dev dependency | Typed API and component contracts | Existing project toolchain. |
| Go HTTP server | `[VERIFIED: src/backend/server/handlers.go:7-79]` repository implementation | Run-scoped findings/source endpoints and workflow mutation | Authoritative desktop backend boundary. |
| DuckDB / Parquet | `[CITED: docs/architecture/overview.md, Storage model and UI sections]` | Bounded snapshot reads and immutable evidence | Existing storage/execution boundary; do not load full datasets into React. |

### Supporting

| Library / subsystem | Version | Purpose | When to Use |
|---|---:|---|---|
| Zustand | `[VERIFIED: src/ui/package.json:18-22]` `5.1.0` | Existing workflow/dataset state | Use existing stores; compare-local state can remain component state unless shared navigation requires store state. |
| `lucide-react` | `[VERIFIED: 26-UI-SPEC.md, Design System]` resolved `1.91.0` in lockfile; declared range `^1.14.0` | Existing icon language | Reuse existing icons; do not add a component registry. |
| Vitest | `[VERIFIED: src/ui/package.json:11,29]` `^5.1.2` | UI unit/API tests | Add pure filter/status/form tests and API wrapper tests. |
| Playwright | `[VERIFIED: src/ui/package.json:12,27]` `^1.66.0` | Browser/e2e workflow tests | Add a focused compare investigation scenario using the existing real-backend fixture. |

**Installation:** No new external packages are required. The approved UI contract explicitly prohibits shadcn/third-party component blocks. [VERIFIED: `26-UI-SPEC.md`, Registry Safety]

## Package Legitimacy Audit

No package installation is recommended for this phase; therefore no registry legitimacy checks are needed.

## Architecture Patterns

### System Architecture Diagram

```text
Selected workflow + saved compare step
        |
        v
React WorkflowView -- transform mode --> CompareOptionsForm -- PUT /workflows/{id}/steps/{stepId}
        |                                      |
        |                                      +--> preserve unknown params/reference_steps
        |
        +-- compare mode --> GET /runs/{run}/compare/{step}/findings
        |                         |
        |                         +--> { summary, page.rows, total }
        |                         |
        |                         +--> GET /runs/{run}/compare/{step}/source-rows?ids=...
        |                                      |
        |                                      +--> raw captured Parquet snapshots by side + ordinal
        |
        +-- Save and run --> POST /workflows/{id}/run --> scheduler --> immutable new Run
                                                     |
                                                     +--> persisted CompareSummary/findings
                                                     |
                                                     +--> UI polls /runs/{id}, then switches compare view
```

### Recommended Project Structure

```text
src/backend/server/
├── handlers_findings.go       # existing findings contract; add source-row handler or adjacent file
├── handlers.go                # register source-row route
└── *_test.go                  # run/step scoping, ordinal lookup, bounds, snapshot immutability
src/backend/duckdb/
└── snapshot.go                # add a bounded ordinal lookup helper, hiding reserved lineage column
src/ui/src/
├── api/workflow.ts            # findings/source-row API wrappers
├── types/index.ts             # CompareSummary, FindingsPage, source-row contracts
├── views/transform/
│   └── CompareOptions.tsx     # dedicated lossless editor
├── views/workflow/
│   ├── CompareView.tsx        # summary/filter/table/detail/rerun status
│   ├── compareFindings.ts     # pure filter/status/key helpers
│   └── workbenchModes.ts      # add compare mode
└── views/WorkflowView.tsx      # mode/entry-point/run integration
```

### Pattern 1: Preserve-and-patch compare params

**What:** Initialize the form from `step.config`, keep an internal copy of the original params, update only fields rendered by the editor, and merge those changes back before `PUT /workflows/{id}/steps/{stepId}`. Do not rebuild params from only visible controls.

**Why:** The backend parser accepts `input`, `keys`, `fields`, `ignore`, `reference_steps`, `include_matches`, `fail_on`, and field/key-specific properties. `reference_steps` is executed as an ordered reference-only pipeline and is explicitly out of scope for nested editing. [VERIFIED: `src/backend/server/bounded_execution.go:154-200`; `src/backend/duckdb/compare.go:322-420`]

### Pattern 2: Run-scoped immutable evidence

**What:** Resolve source-row requests through the run's saved raw input snapshot IDs, not current selected datasets. Parse `expected:N` and `actual:N` IDs, query the corresponding raw snapshot by `__datamancer_source_ordinal = N`, and project public columns only.

**Why:** `RunProvenance.Snapshots` stores raw captured dataset IDs, while compare source IDs are generated from persisted ordinals. The reserved ordinal is intentionally omitted from public `Dataset.Columns`; it must remain an internal lookup key. [VERIFIED: `src/backend/server/run_provenance.go:42-57`; `src/backend/duckdb/compare.go:443-453`; `src/backend/duckdb/stage.go:25-28`; `src/backend/server/datasets.go:58-67,137-147`]

**Important reference-side detail:** `applyCompare` begins with the named reference dataset and applies `reference_steps` to a derived `current` dataset before comparing. The source evidence endpoint must instead use the raw reference snapshot from run provenance, because D-14 defines “original source rows” as before `reference_steps`; the ordinal survives lineage-preserving transforms, but the evidence is the raw row. [VERIFIED: `src/backend/server/bounded_execution.go:154-206`; `src/backend/server/run_provenance.go:49-57`]

### Pattern 3: Backend-bounded findings page

**What:** Use the existing `{summary, page}` response. Set UI page size to 100, reset offset on category/field/key changes, and pass the exact full normalized composite key as JSON. Do not implement client-side filtering over all findings.

**Why:** `FindingsQuery` is exact-key and schema-validating, canonical-ordering, and bounded; the backend hard maximum is 1000. Partial composite keys are rejected. [VERIFIED: `src/backend/duckdb/findings_query.go:12-40,68-121`; `src/backend/server/handlers_findings.go:29-54`]

### Pattern 4: Existing save-then-run lifecycle

**What:** Reuse `useWorkflowRun`/`runExecution` semantics: save step edits first, invoke the normal workflow run endpoint with current bindings, poll `GET /runs/{id}` until terminal, then use the completed run's persisted compare summary/findings.

**Why:** `startRun` validates ready bindings; `pollUntilDone` follows pending/running runs; `useWorkflowRun` updates `lastRun` only after success and existing run history refreshes from the workflow runs endpoint. [VERIFIED: `src/ui/src/views/workflow/runExecution.ts:1-36`; `src/ui/src/views/workflow/useWorkflowRun.ts:67-129`; `src/ui/src/components/useRunHistory.ts:12-88`]

### Compare params contract to encode

- `params.input`: named reference input in the saved recipe; runner resolves it to `params.dataset` before execution. [VERIFIED: `src/backend/server/bounded_execution.go:154-162`; `src/backend/server/handlers_runs.go:229-263`]
- `params.keys`: non-empty list of `{expected, actual, normalization?, cast?}`; accepted normalization strings are currently `trim`, `lowercase`, and `uppercase`; cast is validated against `string`, `integer`, `float`, `boolean`, and `date`. [VERIFIED: `src/backend/duckdb/compare.go:322-350`; `src/backend/duckdb/compare.go:500-528`]
- `params.fields`: optional list of `{expected, actual, absolute?, relative?, expected_expression?, actual_expression?, timezone?}`; omitted fields trigger automatic same-name comparison after excluding keys/ignored fields. [VERIFIED: `src/backend/duckdb/compare.go:61-65,153-165,353-420`]
- `params.ignore`: string list of expected-side names used to suppress automatic comparison. [VERIFIED: `src/backend/duckdb/compare.go:66-82,157-166`]
- `params.reference_steps`: ordered child transform mappings, max 32; no nested compare, join, union, apply_corrections, input binding, fixed dataset, or banned nondeterministic SQL. [VERIFIED: `src/backend/server/bounded_execution.go:164-200`]
- `params.include_matches`: boolean output option only; summary is forced to include matches independently. [VERIFIED: `src/backend/duckdb/compare.go:17-25,273-275`]
- `params.fail_on`: category list; backend default is `value_discrepancy`, `missing`, `unexpected`, `duplicate_key`; accepted categories also include `tolerated` and `match`. [VERIFIED: `src/backend/server/handlers_runs.go:271-321`]

### Anti-Patterns to Avoid

- **Recompute findings in React:** authoritative rows and counts are persisted backend evidence. [VERIFIED: `src/backend/server/handlers_findings.go:15-54`]
- **Read current selected files for historical details:** old runs must use `RunProvenance.Snapshots`. [VERIFIED: `src/backend/domain/run.go:45-51`; `src/backend/server/run_provenance.go:42-57`]
- **Serialize only visible form fields:** this silently drops `reference_steps` and future params. [VERIFIED: `src/backend/server/bounded_execution.go:164-200`]
- **Use findings dataset IDs from the browser:** the public handler intentionally resolves artifacts by run and step. [VERIFIED: `src/backend/server/handlers_findings.go:15-27`]
- **Treat a failed run as no evidence:** compare findings are published before `fail_on` rejection and failed runs remain queryable. [VERIFIED: `src/backend/server/handlers_runs.go:178-204`; `25-VERIFICATION.md`, Goal Achievement]

## Don't Hand-Roll

| Problem | Don't Build | Use Instead | Why |
|---|---|---|---|
| Run polling | New timer/state machine | `pollUntilDone`, `useWorkflowRun` | Existing lifecycle handles terminal states and stale input context. |
| Run history pagination | New history query | `useRunHistory`/`RunHistory` | Existing `before` cursor behavior is tested and bounded. |
| Form field primitives | New component library | `Field`, `ExpressionOptions`, `DatasetSelect`, local buttons | UI-SPEC mandates existing local primitives and no shadcn. |
| Findings pagination | Fetch-all/client slicing | Findings endpoint + `GridPager` pattern | Backend preserves exact totals and bounded memory. |
| SQL expression validation | New expression language | Existing typed SQL expressions / `ExpressionOptions` | Official project guide says expressions are allow-listed and deterministic. [CITED: `docs/guides/expressions.md`] |
| Historical row identity | Runtime row index | Persisted `SourceOrdinalColumn` | Runtime order can change; compare already uses immutable side-qualified ordinals. |

## Runtime State Inventory

| Category | Items Found | Action Required |
|---|---|---|
| Stored data | Run JSON stores `Provenance.Snapshots`, `ReferenceInputs`, and `CompareSummaries`; findings are referenced by immutable dataset ID. [VERIFIED: `src/backend/domain/run.go:21-51,137-170`] | Additive endpoint only; no migration expected. Ensure source snapshot references are retention roots. |
| Live service config | None identified in this desktop-local architecture. | None. |
| OS-registered state | None identified. | None. |
| Secrets/env vars | None specific to compare view. Existing Tauri bearer/auth boundary remains unchanged. | Do not expose snapshot paths or dataset IDs in new public payloads. |
| Build artifacts / installed packages | No new package or artifact requirement. | Run normal UI build/e2e build paths. |

## Common Pitfalls

### Pitfall 1: Confusing raw reference input with post-`reference_steps` data
**What goes wrong:** The detail drawer shows transformed reference values or reads the currently selected file. **Why:** compare applies reference steps before comparison, while D-14 requires raw imported rows from the run snapshot. **How to avoid:** resolve the reference contract name through `RunProvenance.Snapshots` and query raw ordinal rows. **Warning sign:** a rerun or changed file changes an old run's source evidence.

### Pitfall 2: Dropping recipe params during editor save
**What goes wrong:** Saving the form removes `reference_steps`, unknown tolerance/expression fields, or explicit empty policies. **Why:** generic `TransformView` currently rebuilds many configs from form state. **How to avoid:** use a compare-specific patch/merge model and test untouched params round-trip byte/structure-equivalently. **Warning sign:** a save immediately changes YAML outside the edited field.

### Pitfall 3: Treating `discrepant` as “different rows”
**What goes wrong:** Summary and rerun status disagree with the findings table. **Why:** one value-discrepancy finding is emitted per differing/tolerated field; missing/unexpected/duplicate are record-level rows. **How to avoid:** match originating status on category + normalized key + field, and use the UI-SPEC definition of Changed for result/value changes. [VERIFIED: `src/backend/duckdb/compare.go:273-319`; `26-UI-SPEC.md`, Interaction Contracts]

### Pitfall 4: Sending partial composite keys
**What goes wrong:** Exact-key requests return a backend validation error. **Why:** Phase 25 deliberately rejects partial composite filters. **How to avoid:** render one input per key component and only send a key object when all components are present. [VERIFIED: `src/backend/duckdb/findings_query.go:68-81`]

### Pitfall 5: Switching to a rerun before findings persist
**What goes wrong:** The UI claims Cleared on an in-flight or failed run. **How to avoid:** keep the current run visible while pending/running; switch only after terminal run plus persisted compare summary/findings; failed reruns show failure and no cleared claim. [VERIFIED: `src/ui/src/views/workflow/runExecution.ts:5-36`; `26-UI-SPEC.md`, UI Considerations]

### Pitfall 6: Exposing reserved lineage metadata
**What goes wrong:** `__datamancer_source_ordinal` appears as a user field or recipe column. **How to avoid:** filter it from public schemas/row responses while using it internally for lookup. [VERIFIED: `src/backend/duckdb/snapshot.go:16-20`; `src/backend/duckdb/stage.go:25-28`]

## Code Examples

### Findings request shape

```ts
const key = Object.fromEntries(keyColumns.map((name) => [name, keyValues[name]]))
const result = await workflowApi.findings(runId, stepId, {
  category, field, key: allKeyValuesPresent ? key : undefined,
  offset, limit: 100,
})
```

This mirrors the handler's `key` JSON-object parsing and the backend's complete-key validation. [VERIFIED: `src/backend/server/handlers_findings.go:29-39`; `src/backend/duckdb/findings_query.go:68-81`]

### Lossless editor save skeleton

```ts
const nextParams = {
  ...originalParams,
  input: selectedInput,
  keys: keyPairs,
  fields: fieldRows,
  ignore: ignoredFields,
  include_matches: includeMatches,
  fail_on: failOn,
}
await onUpdateStep({ config: { ...step.config, op: 'compare', params: nextParams } })
```

The spread is essential: `reference_steps` and any unrendered params survive. The exact rendered values must conform to the backend shapes listed above. [VERIFIED: `src/backend/duckdb/compare.go:322-420`; `src/backend/server/bounded_execution.go:164-200`]

### Source-row SQL concept

```sql
SELECT * EXCLUDE ("__datamancer_source_ordinal")
FROM read_parquet(?)
WHERE "__datamancer_source_ordinal" IN (?, ?, ...)
ORDER BY "__datamancer_source_ordinal"
```

The implementation should use the repository's parameterized DuckDB query helpers and a bounded list, not interpolate paths or IDs. The reserved column name and public-column rule are verified in `src/backend/duckdb/stage.go:25-28` and `src/backend/duckdb/snapshot.go:16-20`.

## State of the Art

| Old Approach | Current Approach | When Changed | Impact |
|---|---|---|---|
| Read final pipeline output for compare evidence | Persist compare findings before downstream transforms | Phase 25, verified 2026-12-17 | UI can inspect findings even when later steps filter them or `fail_on` fails the run. [VERIFIED: `25-VERIFICATION.md`, Goal Achievement] |
| Recreate row identity at compare time | Persist import ordinal and carry it through lineage-preserving transforms | Phase 24/25 | Historical source rows can be addressed deterministically. [VERIFIED: `src/backend/duckdb/stage.go:25-28`; `src/backend/duckdb/compare.go:443-453`] |
| Unbounded run-history loading | `before` cursor paging with bounded pages | Existing current implementation | Compare run picker should reuse the same pattern and cap display at 50 per UI contract. [VERIFIED: `src/ui/src/components/useRunHistory.ts:12-88`; `26-UI-SPEC.md`] |

## Assumptions Log

| # | Claim | Section | Risk if Wrong |
|---|---|---|---|
| A1 | The new source-row query should return a map keyed by side-qualified source ID plus raw row values; exact wire shape is discretion. | Architecture Patterns | UI/API coupling could require a later contract adjustment. |
| A2 | A distinct-field endpoint is unnecessary because the UI can derive field options from loaded findings or summary/form metadata. | Common Pitfalls / Open Questions | Large or zero-page datasets may need a bounded distinct-field endpoint. |
| A3 | A compare-specific component can be integrated into `TransformView` without splitting the entire transform editor. | Recommended Structure | Poor separation could increase WorkflowView complexity. |

## Open Questions (RESOLVED)

1. **How should field-filter options be populated?**
   - What we know: the findings endpoint supports exact `field`; `CompareSummary` contains counts but not a field list. [VERIFIED: `src/backend/domain/run.go:137-170`; `src/backend/server/handlers_findings.go:29-54`]
   - Resolution: derive options from the selected compare step's explicit field mappings plus fields observed in the currently loaded bounded findings page. Do not add a distinct-field endpoint or fetch all findings; the dropdown remains usable when the first page is empty by retaining configured mappings.

2. **What exact source-row endpoint response should support duplicate groups?**
   - What we know: duplicate findings contain `actual_row_ids`/`expected_row_ids`, and the UI contract caps displayed rows while showing total count. [VERIFIED: `src/backend/duckdb/findings_query.go:22-31`; `26-UI-SPEC.md`, UI Considerations]
   - Resolution: enforce a server-side cap of 50 rows per side and return the total available count for each requested side. The response preserves requested side-qualified IDs and marks rows beyond the cap as omitted by the total, without exposing snapshot or findings dataset IDs.

3. **How should compare mode be entered when the latest run failed at `fail_on`?**
   - What we know: failed compare runs persist summaries/findings before the gate error. [VERIFIED: `src/backend/server/handlers_runs.go:178-204`]
   - Resolution: entry points use the selected compare step and selected run's persisted summary/findings artifact, regardless of terminal success versus `fail_on` failure. A failed run remains read-only and may open findings, while rerun status remains fail-closed and never claims Cleared without persisted comparable results.

## Environment Availability

| Dependency | Required By | Available | Version | Fallback |
|---|---|---:|---:|---|
| Node.js | UI tests/build | ✓ | `v24.24.0` | — |
| npm | UI tests/build | ✓ | `11.21.3` | — |
| Go | backend tests/e2e fixture | ✓ | `go1.26.12 linux/amd64` | — |
| Playwright | e2e | ✓ | `1.66.0` | Unit/API tests if browser execution is unavailable |

No external service or database process is required; DuckDB and SQLite are embedded in the Go backend. [CITED: `docs/architecture/overview.md`, System overview and Storage model]

## Validation Architecture

### Test Framework

| Property | Value |
|---|---|
| Framework | Go `testing` for backend; Vitest `5.1.2` for UI unit/API; Playwright `1.66.0` for e2e. [VERIFIED: `src/ui/package.json:11-13,27-29`] |
| Config file | `src/ui/vite.config.ts`, `src/ui/playwright.config.ts`; Vitest uses the Vite setup. |
| Quick run command | `go test ./src/backend/server ./src/backend/duckdb -run 'Test(Findings|Compare|SourceRow)' -count=1` and `npm run test --workspace=src/ui` |
| Full suite command | `go test ./src/backend/... -count=1 && npm run lint && npm run e2e --workspace=src/ui` |

### Phase Requirements → Test Map

| Req ID | Behavior | Test Type | Automated Command | File Exists? |
|---|---|---|---|---|
| VIEW-01 | Compare form saves inputs, keys, normalisation, mappings, tolerances, toggles, and preserves `reference_steps`. | UI unit + e2e | `npm run test --workspace=src/ui -- CompareOptions`; `npm run e2e --workspace=src/ui -- compare` | ❌ Wave 0 |
| VIEW-02 | Summary renders all categories; category/field/complete-key filters reset paging and call endpoint. | UI unit/API | `npm run test --workspace=src/ui -- compareFindings` | ❌ Wave 0 |
| VIEW-03 | Page size 100, side-by-side values, different/tolerated/missing/unexpected/duplicate rendering. | UI unit + e2e | `npm run test --workspace=src/ui -- CompareView`; `npm run e2e --workspace=src/ui -- compare` | ❌ Wave 0 |
| VIEW-04 | Source endpoint returns raw rows from the run's captured expected/reference snapshots, including bounded duplicate groups, with reserved ordinal hidden. | Go handler/integration | `go test ./src/backend/server -run 'Test.*SourceRows' -count=1` | ❌ Wave 0 |
| VIEW-05 | Save then full rerun; new run selected only after findings persist; origin status is Cleared/Still present/Changed; old run remains queryable. | Go integration + Playwright | `go test ./src/backend/server -run 'Test.*Compare.*Replay|Test.*SourceRows' -count=1`; `npm run e2e --workspace=src/ui -- compare` | ❌ Wave 0 |

### Sampling Rate

- **Per task commit:** focused Go package test or focused Vitest test.
- **Per wave merge:** `go test ./src/backend/server ./src/backend/duckdb -count=1` plus `npm run test --workspace=src/ui`.
- **Phase gate:** `go test ./src/backend/... -count=1 && npm run lint && npm run e2e --workspace=src/ui` before `/gsd:verify-work`.

### Wave 0 Gaps

- [ ] Backend source-row handler/query tests: run scoping, raw expected/reference snapshots, ordinal parsing, reserved-column filtering, unknown IDs, duplicate cap, and historical immutability.
- [ ] UI `CompareOptions` tests: exact params round-trip, automatic same-name fields, mapping/expression/tolerance editing, named input save without preview.
- [ ] UI `CompareView` tests: summary/filter/paging/detail states and rerun status matching.
- [ ] Playwright compare fixture/spec covering configure → run → open finding → edit mapping → rerun → cleared, plus prior run still available.
- [ ] No separate Vitest config was found; use the existing Vite/Vitest setup and package script rather than adding a second test framework. [VERIFIED: `src/ui/package.json:11`; `src/ui/vite.config.ts` exists]

## Security Domain

### Applicable ASVS Categories

| ASVS Category | Applies | Standard Control |
|---|---|---|
| V2 Authentication | yes | Preserve existing Tauri/Go bearer-token authentication; source rows must use the authenticated handler. [CITED: `docs/architecture/overview.md`, Tauri shell and Go sidecar] |
| V3 Session Management | yes | Do not create browser-local credentials or long-lived source-row URLs; use existing per-launch API boundary. |
| V4 Access Control | yes | Resolve only by run ID + compare step ID and run provenance; never accept arbitrary dataset/snapshot IDs from the UI. |
| V5 Input Validation | yes | Validate `ids`, side prefix, ordinal, count bounds, page size, and composite key JSON; use parameterized DuckDB queries. |
| V6 Cryptography | no new crypto | Reuse existing auth/provenance mechanisms; do not invent signing or encryption for this view. |

### Known Threat Patterns for Go/DuckDB desktop stack

| Pattern | STRIDE | Standard Mitigation |
|---|---|---|
| Snapshot path injection | Tampering / Information disclosure | Resolve dataset IDs through run metadata; parameterize `read_parquet(?)`; never interpolate paths. |
| Unbounded source-row request | Denial of service | Bound IDs, duplicate groups, returned bytes, and handler timeout; reuse `maxGoValueBytes`. |
| Cross-run evidence access | Information disclosure | Require run-scoped provenance and compare-step lookup; do not expose findings dataset IDs. |
| Reserved-column leakage | Information disclosure | Exclude `SourceOrdinalColumn` from public schema/row payloads. |
| Unsafe expression/config save | Tampering | Preserve backend validation and `ExpressionOptions`; do not execute expressions in the UI. |

## Sources

### Primary (HIGH confidence)

- `src/backend/domain/run.go` — persisted run provenance, reference inputs, compare summary.
- `src/backend/duckdb/compare.go` — exact key/field parser, source IDs, findings semantics.
- `src/backend/server/bounded_execution.go` — reference-side execution and compare materialization.
- `src/backend/server/handlers_findings.go` and `src/backend/duckdb/findings_query.go` — current findings contract, filters, pagination, bounds.
- `src/backend/server/run_provenance.go` and `src/backend/server/datasets.go` — raw snapshot capture and retention identity.
- `src/ui/src/views/WorkflowView.tsx`, `TransformView.tsx`, `useWorkflowRun.ts`, `runExecution.ts`, `RunHistory.tsx` — current UI wiring and run loop.
- `26-CONTEXT.md`, `26-UI-SPEC.md`, `25-VERIFICATION.md` — locked product and shipped-contract decisions.

### Secondary (MEDIUM confidence)

- `docs/architecture/overview.md` — system/storage boundaries.
- `docs/guides/expressions.md` — typed expression constraints.
- `src/ui/package.json` and `src/ui/e2e/fixtures.ts` — available test toolchain and real-backend browser fixture.

### Tertiary (LOW confidence)

- None; this session relied on repository source and approved phase artifacts rather than unverified web claims.

## Metadata

**Confidence breakdown:**
- Standard stack: HIGH — existing package manifests and source inspected.
- Architecture: HIGH — backend, storage, and UI integration paths inspected directly.
- Pitfalls: HIGH — derived from current parser/handler behavior and locked UI contract.

**Research date:** 2026-12-18
**Valid until:** 2027-01-17 for stable repository contracts; re-check if Phase 25 contracts change before implementation.
