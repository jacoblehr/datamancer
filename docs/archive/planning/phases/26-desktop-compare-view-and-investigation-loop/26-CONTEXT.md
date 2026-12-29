# Phase 26: Desktop Compare View and Investigation Loop - Context

**Gathered:** 2026-12-17
**Status:** Ready for planning

<domain>
## Phase Boundary

The desktop surface for the `compare` step. Users configure a comparison without editing YAML, see summary counts
and filterable findings from a saved run in a side-by-side diff, open a finding to see the original source rows from
both inputs, then correct the relevant mapping or step, rerun, and see whether the finding cleared. Earlier runs stay
unchanged and viewable.

Requirements: VIEW-01 to VIEW-05.

This is mostly UI work on the Phase 24 engine and the Phase 25 findings contracts, plus the small backend endpoints
the UI needs (source rows by ordinal). Not in this phase: value trace through intermediate steps (TRACE-01/02),
the 100k benchmark and sample project (Phase 27), changes to categories, finding shape or `fail_on` semantics.

</domain>

<decisions>
## Implementation Decisions

### Carried forward (locked by Phases 24 and 25)

- Current dataset = expected, reference input = actual. Categories `match`, `value_discrepancy`, `missing`,
  `unexpected`, `duplicate_key`; field results `equal`, `tolerated`, `different`.
- One finding row per differing or tolerated field; one row per missing, unexpected or duplicate record. Canonical
  deterministic order. Source row IDs are side-qualified import ordinals (`expected:N`, `actual:N`) in
  `expected_row_ids` / `actual_row_ids`.
- Findings and summary are persisted per run and compare step before downstream steps, and queried with
  `GET /runs/{id}/compare/{stepId}/findings` (category, field, exact full normalized key as JSON, offset/limit).
  Runs never overwrite earlier findings.
- Recipes stay YAML (`workflow.v1`); manual editing of compared values is out of scope.

### Where the view lives

- **D-01:** Add a new workbench mode `compare` (alongside grid, profile, transform, binding in
  `src/ui/src/views/workflow/workbenchModes.ts`). It is available when the selected step is a compare step and a
  saved run has findings for that step. It gets the full workbench width. — **Reversibility:** costly — mode wiring
  touches `WorkflowView`, `WorkflowToolbar`, keyboard shortcuts and the step cursor.
- **D-02:** Entry points: a findings count badge on the compare step in the step stack; an "Open findings" link in
  the run bar and in the runs inspector for runs with compare summaries.
- **D-03:** Configuring stays in transform mode (the compare editor form, D-09). The compare mode is for
  investigating; the two are linked by the edit actions in D-17.

### Diff layout and filters

- **D-04:** The findings table pages finding rows (the backend's unit), so totals and paging are exact. Columns: the
  key columns, field, expected, actual, delta, tolerance. `different` cells are highlighted as an error, `tolerated`
  cells as a warning and show delta and effective tolerance. Missing and unexpected rows show an empty, explicitly
  labelled absent side. Duplicate rows show reason (`duplicate` / `null_key`) and row count.
- **D-05:** Opening a finding shows a record detail drawer: the whole record side by side (expected row vs actual row,
  aligned by mapped column) with every differing cell highlighted. Its data comes from a findings query filtered on
  that exact key (all fields for the key) plus the source rows (D-13). No new grouped "per-record" backend query.
- **D-06:** Summary counts come from the run's compare summary and are shown above the table. Category chips show
  counts and act as the category filter. Also: a field dropdown and one exact-match input per key column (the
  full composite key is required, per Phase 25). Partial-key search stays deferred.
- **D-07:** Page size 100, bounded by the backend limit.
- **D-08:** One-sided columns from the summary are listed (they are not errors) so users can see what was not
  compared.

### Compare editor form

- **D-09:** A dedicated compare options form in transform mode (new component next to `RowOptions` /
  `MappingOptions`; `TransformView` already lists `compare` under Combine but has no options for it). Sections:
  - **Input picker** of declared named inputs, following `CorrectionsEditor`'s pattern.
  - **Key pairs:** rows of expected column / actual column with per-key normalisation toggles (trim, case, cast).
    Add, remove and reorder (positional mapping matters).
  - **Field table:** same-named columns are listed automatically (implicitly compared), each with an ignore checkbox
    and absolute/relative tolerance inputs. "Add mapping" pairs differently named columns and can attach a per-side
    transform/expression, reusing `ExpressionOptions`.
  - **`include_matches`** toggle.
  - **`fail_on`** as category checkboxes with the default (all except `match` and `tolerated`) shown.
- **D-10:** `reference_steps` are shown as a read-only ordered list with a link to edit them in the recipe panel.
  Nested step editing in the form is out of scope for this phase.
- **D-11:** A compare step can be saved without a preview, like `join` and `union` with a named input.
- **D-12:** The form round-trips the existing recipe params exactly; it must not drop or rewrite params it does not
  render (for example `reference_steps`). — **Reversibility:** costly — silently rewriting saved recipes would break
  users' versioned YAML.

### Source-row evidence

- **D-13:** "Original source rows" means the raw imported rows looked up by import ordinal, before any transform.
  Intermediate values belong to Phase 27's trace.
- **D-14:** Rows are read from the run's recorded input snapshots, never from the current files, so evidence for an
  old run stays correct after inputs change. New backend endpoint, roughly
  `GET /runs/{id}/compare/{stepId}/source-rows?ids=…`, scoped to the run and step like the findings endpoint. For
  the actual side the snapshot is the reference input before `reference_steps`. — **Reversibility:** costly — a new
  public backend contract the UI and Phase 27 will build on.
- **D-15:** Show all source columns, with the mapped and compared columns pinned first and the differing field
  highlighted.
- **D-16:** Duplicate groups list every row in the group, capped (around 50) with the total count shown.

### Edit-and-rerun loop

- **D-17:** Actions from a finding:
  - "Edit field mapping" opens the compare editor at that field's row (tolerance, transform, ignore).
  - "Edit key mapping" for missing, unexpected and duplicate-key findings (key pairs and normalisation).
  - "Go to step…" lists the earlier steps and opens the chosen one in transform mode.
- **D-18:** Rerun is a full run that creates a new run record; previews do not persist findings and cannot be the
  evidence. Unsaved edits must be saved first, using the existing `UnsavedChangesNotice` pattern.
- **D-19:** After the rerun the compare view switches to the new run and shows a "vs previous run" strip: the change
  in each category count, and the status of the finding the user started from — **cleared**, **still present** or
  **changed** — matched on category + normalized key + field, using the key-filtered findings query on the new run.
- **D-20:** A run picker shows earlier runs' findings read-only. Nothing in the loop mutates an earlier run.

### Claude's Discretion

- Component names and file split; exact colours and tokens (to be settled by the UI-SPEC).
- How the field dropdown gets its options (summary metadata vs a distinct-field query) and how the editor gets the
  reference columns after `reference_steps`.
- Drawer vs split-panel mechanics, keyboard navigation, and the exact cap for duplicate groups.
- How the originating finding is carried across the rerun (URL/state) and how "changed" is defined in detail
  (for example same key and field but different category or values).
- Endpoint parameter shape for source rows and its bound.

</decisions>

<canonical_refs>
## Canonical References

**Downstream agents MUST read these before planning or implementing.**

### Milestone scope

- `.planning/REQUIREMENTS.md` §Desktop compare view — VIEW-01 to VIEW-05; Out of Scope table (no manual value edits).
- `.planning/ROADMAP.md` §Phase 26 — goal, success criteria, UI hint.
- `.planning/PROJECT.md` — milestone goal and key decisions.

### Prior phase contracts

- `.planning/phases/24-compare-contract-and-core-engine/24-CONTEXT.md` — direction, categories, finding row shape,
  step params, source row identity.
- `.planning/phases/25-findings-reports-ci-and-backend-contracts/25-CONTEXT.md` — authoritative findings, filters,
  pagination, `fail_on`.
- `.planning/phases/25-findings-reports-ci-and-backend-contracts/25-VERIFICATION.md` — shipped backend behaviour.
- `.planning/research/ARCHITECTURE.md` — milestone architecture proposal (follow phase decisions where they differ).

### Product docs

- `docs/architecture/overview.md` — UI, Tauri shell and Go/DuckDB sidecar boundaries.
- `docs/guides/expressions.md` — typed expressions reused for field transforms.

</canonical_refs>

<code_context>
## Existing Code Insights

### Reusable Assets

- `src/ui/src/views/TransformView.tsx`: lists `compare` under Combine; `usesNamedInput` / `canSave` logic for named
  inputs to extend for compare.
- `src/ui/src/views/transform/RowOptions.tsx`, `MappingOptions.tsx`, `ExpressionOptions.tsx`, `Field.tsx`: option
  form building blocks.
- `src/ui/src/views/workflow/CorrectionsEditor.tsx`: named-input picker pattern (`DatasetSelect`).
- `src/ui/src/views/grid/GridPager.tsx`, `views/grid/cells.tsx`: paging and cell rendering.
- `src/ui/src/components/CheckFailureDetails.tsx`, `FixSuggestions.tsx` with `/runs/{id}/check-sample` and
  `/runs/{id}/fix`: the existing failure → evidence → fix pattern to mirror.
- `src/ui/src/views/workflow/RunComparisonDialog.tsx`, `compareRuns.ts`, `RunsPanel.tsx`, `RunBar.tsx`: run history
  and run-to-run comparison surfaces.
- `src/ui/src/views/workflow/UnsavedChangesNotice.tsx`, `useWorkflowRun.ts`, `runExecution.ts`: save-then-run flow.

### Established Patterns

- Workbench modes and inspectors in `src/ui/src/views/workflow/workbenchModes.ts` and `WorkflowView.tsx`.
- Backend: `src/backend/server/handlers_findings.go` scopes queries to run + compare step via
  `run.CompareSummaries[stepID]`; `src/backend/duckdb/findings_query.go` (`FindingsQuery`, `FindingsPage`).
- Source row IDs come from `sourceRowID` in `src/backend/duckdb/compare.go` (side prefix + `SourceOrdinalColumn`).
- `fail_on` is a compare step param read by `compareFailOn` in `src/backend/server/handlers_runs.go`.
- No UI code consumes `compareSummaries` or the findings endpoint yet; API types go in `src/ui/src/types/index.ts`
  and `src/ui/src/api/workflow.ts`.

### Integration Points

- New `compare` workbench mode and toolbar entry; step stack badge; run bar / runs inspector links.
- New compare options form in transform mode.
- New source-rows endpoint in `src/backend/server` registered in `handlers.go`, reading the run's recorded input
  snapshots.

</code_context>

<specifics>
## Specific Ideas

- Use the Phase 24 flagship fixture (legacy `customer_id, first_name, last_name, balance_cents` vs replacement
  `external_id, full_name, balance`) as the walkthrough: fix the `balance_cents / 100` mapping or tolerance from a
  finding, rerun, and see it cleared.
- `.planning/codebase/` maps are stale; read the code.

</specifics>

<deferred>
## Deferred Ideas

- Partial-key search in the findings filter (carried from Phase 25; revisit only with evidence).
- Editing `reference_steps` inside the compare form (read-only list plus recipe link for now).

</deferred>

---

*Phase: 26-desktop-compare-view-and-investigation-loop*
*Context gathered: 2026-12-17*
