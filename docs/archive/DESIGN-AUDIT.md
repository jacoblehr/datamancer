# Front-end design & UX audit

*Scope:* `src/ui/src` (about 11.7k lines at the time of this audit: home, workspace, workflow, transform, grid, profile, charts, run/binding/contract
components), tested against the sample pack in [`examples/sample-orders`](../examples/sample-orders/README.md) run
through the headless runner. This was a static review plus CLI runs; no live screenshots were captured. Before Phase 7
starts, capture a baseline of each screen with the sample project loaded.

> **Status:** every Phase 7 item below is implemented (see [ROADMAP.md](ROADMAP.md)); the findings are kept as the
> rationale. At the time of this audit, Phases 8–9 tracked the remaining upgrades; the current roadmap marks those
> phase items complete.

**Bottom line:** the engine is now much stronger than the interface. Runs are safe, contracts are enforced, drift is
detected, history is kept. The UI, though, still presents the workflow as a set of screens rather than as
*the recurring loop* named in the roadmap. Three problems dominate. Step previews don't chain. The workflow screen
has too much chrome and an overloaded toolbar. A first-time user has nothing to learn from.

## What already works well

- A consistent dark token palette (`surface/brand/info/warning/danger`) and shared component classes (`btn-*`, `panel`,
  `badge-*`, `menu`, `tab-bar`, `kbd`) in `index.css`.
- Keyboard-first touches: command palette (Ctrl+K), Ctrl+Enter run/apply, Ctrl+1/2/3 views, Ctrl+W, middle-click to close tabs.
- Honest data disclosure: the grid says "/ N loaded" and "Search loaded rows". Transform previews include full-dataset stats.
- Destructive actions use inline confirmation instead of `window.confirm`. Toasts and a backend-restart banner exist.
- Safety components (`BindingReview`, `RunSummary`, `RunHistory`, `ContractEditor`) exist and are tested.

## Findings

Severity: **S1** breaks the mental model or loses data/trust · **S2** significant friction · **S3** polish.

### A. Workflow mental model

| ID | Sev | Finding | Evidence |
|----|-----|---------|----------|
| UX-1 | S1 | **Step previews don't chain.** `TransformView` always previews and commits against the workflow's *raw* input (`localDatasetId`). When editing step 6, the preview ignores steps 1–5. For example, `parse_currency` reports failures that an earlier `replace` step already fixes. The grid never shows "data after step N". | `WorkflowView.tsx` passes `datasetId={localDatasetId}`; `TransformView.handleCommit` result is only `registerDataset`'d |
| UX-2 | S1 | **"Apply" creates orphan datasets.** Each commit persists a new dataset with the input's name and project ID. The sidebar fills with identical `orders` entries, while the workflow keeps showing the raw input. Users see two competing concepts (Apply vs Run) and can't tell which result is real. | `handleTransformCommit` → `persistDataset(newDS)`; `ListProjectDatasets` has no source filter |
| UX-3 | S1 | **The recipe is invisible in the app.** The then-current README and roadmap call recipe YAML "the product", and the backend has `GET/POST /workflows/{id}/recipe`. The UI only imports and exports *JSON*. A user can't take a desktop workflow to cron, or bring a recipe back. | `WorkflowView.handleExportWorkflow`, `WorkspaceView.handleImportWorkflow`; `api/workflow.ts` has no recipe call |
| UX-4 | S1 | **The workflow forgets its input.** `localDatasetId` is component state, so reopening a workflow tab (or restarting) shows "No dataset loaded" even after a successful run. The recurring loop restarts from zero each time. | `WorkflowView` `useState<string \| null>(null)`; nothing seeds it from the last run |
| UX-5 | S2 | Home copy says dropping a file "will create a new project **and workflow**". It creates only a project and a dataset tab. | `HomeView.tsx` drop-zone copy vs `App.handleImportFileToNewProject` |
| UX-6 | S2 | No route from data to a workflow. `DatasetExplorer` has no "New workflow from this dataset" action. Profile issue cards and `ColumnInspector` there have no fix action, because `onNavigateToTransform`/`onApplyFix` aren't passed. | `DatasetExplorer.tsx`, `GridView.tsx:887` |
| UX-7 | S2 | Unsaved transform edits are guarded only when switching steps. Switching to Data/Profile, closing the tab, or pressing Esc in transform mode discards them silently. | `pendingSpecRef` checks only in `StepStack.onSelect` |

### B. Layout & information architecture

| ID | Sev | Finding | Evidence |
|----|-----|---------|----------|
| UX-8 | S2 | **Stacked chrome.** On the workflow screen, the workspace header (48px), the tab strip (~33px) and the workflow `Layout` top bar (56px) take about 137px before any data. Data/Profile/Charts adds a fourth navigation level, and the project sidebar plus step panel are two left columns. On a 768px-high laptop, under 80% of the height is left for content. | `WorkspaceView` header + tab strip, `Layout` `h-14` |
| UX-9 | S2 | **Overloaded workflow toolbar:** name, 3 view tabs, dataset chip, error chip, "N enabled", Replace data, Export, **Run**, Contract, History, Export workflow. That is 11+ controls in one row. The primary action (Run) sits mid-row, and secondary actions follow it. Contract and History are text-only toggles that look like plain buttons. | `WorkflowView.tsx` `topBar` |
| UX-10 | S2 | One error appears in three places at once: the toolbar error chip, the bottom-panel banner and a toast. | `runError` rendering |
| UX-11 | S2 | Tabs are persisted (`zustand/persist`), but `WorkspaceView` calls `closeAll()` on every project load. Open tabs never survive navigation or restart. | `WorkspaceView` first effect |
| UX-12 | S3 | Run status, logs, artifacts and history share one resizable footer that only appears after a run. History sits behind a top-bar toggle, far from the run it relates to. | `WorkflowView` `bottom` |
| UX-13 | S3 | Step rows show raw identifiers (`parse_currency / amount`, `filter_rows`). There's no drag-to-reorder (only ↑/↓), no per-step row-count delta, and no way to insert a step mid-list. Dead type icons remain for removed step types (`import`, `analysis`, `visual`, `script`, `export`). | `StepStack.tsx` |

### C. Feedback & trust

| ID | Sev | Finding | Evidence |
|----|-----|---------|----------|
| UX-14 | S1 | **Silent nulls.** In the sample, `parse_currency` turns 6 `"… USD"` amounts (15% of revenue) into blanks and the run still reports success. Parse failures appear in a step preview, but not in `RunSummary`, history or the CLI exit code. | sample-orders walkthrough |
| UX-15 | S2 | **Drift noise.** Drift is computed on *raw* inputs, so free-text columns produce meaningless warnings (`customer: 5 new value(s): " Bob Jones "…`). The real signal (`region: Central`) gets buried. There's no way to accept drift as a new baseline from the UI, or to ignore a column. | CLI output on February file |
| UX-16 | S2 | Charts need a profile ("Open the Profile tab and run profiling…") instead of profiling automatically. | `ChartView.tsx` empty state |
| UX-17 | S3 | The sample recipe's step "Drop invalid emails" actually *blanks* invalid emails (fixed in `examples/`). Op names don't say whether they change values, nullify them or drop rows. | `validate_*` ops |

### D. Visual design & accessibility

| ID | Sev | Finding | Evidence |
|----|-----|---------|----------|
| UX-18 | S2 | **Legibility.** `text-2xs` (10.4px) is used 138 times. `text-gray-600` (106 uses) and `text-gray-700` (21 uses) on `#101113` have about 2.6:1 and 1.6:1 contrast, below WCAG AA (4.5:1). Hints, counts and metadata, the information that builds trust, are the hardest to read. | grep counts |
| UX-19 | S2 | Undefined class: `className="input"` renders unstyled native selects in `ReferenceInputPicker` and the contract selector. The class should be `field-input`. | `index.css` has no `.input` |
| UX-20 | S2 | Modals (command palette, SQL connect) have no `role="dialog"`, `aria-modal`, focus trap or focus return. Tab buttons use `role="tab"` without a `tablist`. Many hover-only affordances (delete/close icons at `opacity-0`) can't be discovered by keyboard or touch. | 0 `role="dialog"` |
| UX-21 | S3 | Dark theme only, with no `prefers-color-scheme` support. `Inter`/`JetBrains Mono` are declared but not bundled, so rendering varies by OS. | `tailwind.config.ts` |
| UX-22 | S3 | Three different resize implementations (`Layout`, `WorkspaceView` sidebar, panels) with separate localStorage keys and no keyboard resizing. | `Layout.tsx`, `WorkspaceView.tsx` |
| UX-23 | S3 | Oversized view files (`TransformView` 1130, `WorkflowView` 1034, `ChartView` 1006, `GridView` 892 lines) make design changes risky. Split them while fixing UX-1/8/9. | line counts |

### E. Onboarding

| ID | Sev | Finding |
|----|-----|---------|
| UX-24 | S1 | **There is nothing to learn from.** An empty home screen offers a drop zone and a blank project. The only example was 4 rows and 2 steps. Contracts, aliases, drift, references and history only make sense across *two* runs, so a new user never discovers them. (The sample pack added in this audit is the content. Item 7.1 puts it in the app.) |
| UX-25 | S2 | The CLI's best feature, exit codes 2 and 3 for unattended runs, is never mentioned in the app. Nothing shows the user the command to schedule this workflow. |

## Improvement plan

> Progress is tracked as checkboxes in [ROADMAP.md](ROADMAP.md) (Phases 7–9). This section keeps the rationale.

### Phase 7: UX foundations (~2–3 weeks)

Ordered by dependency and value. Each item lists the findings it closes.

1. **Sample project in-app** (UX-24, UX-5). A home-screen card and command-palette entry, "Open sample project".
   It copies `examples/sample-orders/*` into a project, imports the datasets, loads both recipes through the recipe
   endpoint, and opens *Monthly orders* with January selected. Show a dismissible 5-step checklist (*Profile → Preview a
   step → Run → Swap in February → Review drift*) that ticks off from real events. Fix the drop-zone copy, or make the
   drop create a workflow as promised. *~2 days.*
2. **Step cursor: previews chain** (UX-1, UX-2). Add `POST /workflows/{id}/preview {upToStepId, spec?}`. It executes
   the enabled steps before the selected one through the existing step cache, then previews the spec on that
   intermediate. In the UI, selecting a step shows **"Input to this step"**. Data, Profile and Charts follow the cursor,
   and a footer reads "Showing data after step 4 of 11 · 30 rows". Replace **Apply** with **Save step**, which stops
   persisting datasets. Then delete `/transform/commit` and `/transform/revert`, and clean up existing orphans in GC.
   *~4–5 days; the biggest win.*
3. **Workflow remembers its inputs** (UX-4). Persist the last selected primary and reference datasets per workflow
   (server-side, next to the contract), falling back to the last successful run's inputs. *~1 day.*
4. **YAML everywhere** (UX-3, UX-25). Replace JSON import/export with "Export recipe…" and "Import recipe…", using the
   existing endpoints. Make import set `projectId`, which `handleImportRecipe` currently drops. Add a **"Run headless"**
   dialog that shows the exact `datamancer-backend run …` command for this workflow and its inputs, the exit-code table,
   and a copy button. *~1–2 days.*
5. **Workflow screen re-layout** (UX-8, UX-9, UX-10, UX-12):
   - Merge the workspace header and tab strip into a single 40px row with tabs inline after the project name.
   - Workflow toolbar: `[name] [input chip ▾ (replace/references)] ··· [Data|Profile|Charts] ··· [⋯ menu] [▶ Run]`.
     Run goes at the far right. Contract, History, Export data, Export recipe and Run headless move into `⋯`, or into
     a right-side **Inspector** with tabs *Step · Contract · Runs*.
   - Replace the footer with a slim **run bar**: status, rows in→out, drift chip, "View output". Logs and artifacts
     open in the Runs inspector.
   - Errors: inline where they happen, plus at most one toast. Drop the toolbar chip.
   *~3–4 days, done together with splitting `WorkflowView` (UX-23).*
6. **Trust surfacing** (UX-14, UX-15, UX-17):
   - `RunSummary` gains per-step *parse failures / rows nulled / rows removed* counts with a warning tone. Optionally
     add a contract rule ("fail if > N parse failures"), enforced by the CLI with exit 3.
   - Drift: compute value drift after trimming, skip high-cardinality text by default, and add per-column policies
     (*track values · track stats only · ignore*). Add a one-click **"Accept as new baseline"** in history.
   - Op labels state their effect: "Validate email (blank invalid)", "Remove rows where…".
   *~3 days.*
7. **Close the data→workflow loop** (UX-6, UX-7, UX-16). Add "New workflow from dataset" to the dataset explorer,
   wire issue fixes in the explorer and grid inspector (create or append to a workflow), guard unsaved changes on every
   navigation, and auto-profile when Charts opens. *~2 days.*
8. **Design-system pass** (UX-18 to UX-22):
   - Type scale: base 13px; replace `text-2xs` with an 11px minimum and keep it for badges and kbd only.
   - Contrast: re-map muted text to tokens (`text-muted` ≈ gray-400, `text-subtle` ≈ gray-500 on raised) that pass AA.
     Add a lint rule banning `text-gray-600/700` on dark surfaces.
   - Fix `.input` → `field-input`. Bundle the fonts (or drop them from the config).
   - Accessibility: build one `Dialog` primitive (role, aria-modal, focus trap and restore, Esc) and use it for the
     palette and SQL dialog. Add a `tablist` wrapper, and make hover-only actions visible on focus-within.
   - Use one `useResizable` hook for all panels, with keyboard support (arrow keys on a focused handle).
   - Remove the dead step-type icons. Make tab state survive project switches (UX-11).
   *~3 days.*

**Phase 7 is done when** a new user can open the sample project, see each step's effect in sequence, run January then
February, understand the drift report, and copy a working headless command, all without reading docs. The sample
walkthrough in `examples/sample-orders/README.md` §2 should then shrink to about 5 lines.

### Phase 8: Design upgrades (~2 weeks)

- **Step list 2.0:** drag-and-drop reorder, insert between steps, plain-language step summaries ("Map 9 region codes →
  4 values"), a per-step row-count sparkline from the last run, and enable/disable that shows the resulting diff.
- **Run comparison view:** pick any two runs and see side-by-side stats per column (null %, distinct, top values),
  row-count deltas and output schema diff. Open it directly from a drift chip.
- **Project home:** project cards show workflow count, last run status/time and a drift badge. The project landing
  page becomes a "health" table: workflow · last input · last run · drift · next expected file.
- **Grid upgrades:** turn the current grid filter/sort into a step ("Make this a step"), add column pinning, cell
  detail popover for long/JSON values, and keyboard cell navigation.
- **Light theme** and a density toggle (comfortable/compact), both token-driven.
- **Empty and loading states** use skeletons consistently. Every empty state gets a primary action and a link to the
  matching sample.

### Phase 9: High-value features

| ID | Feature | Why it matters |
|----|---------|----------------|
| F-1 | **Column ops:** rename, drop/select/reorder columns, cast type | The most common cleanup actions currently need a SQL step |
| F-2 | **Aggregate step** (group by + sum/count/avg/min/max) and pivot | The sample's regional summary needs SQL today. Summaries are what users hand to others |
| F-3 | **Watched folder / inbox:** point a workflow at a folder. New files matching a pattern queue a run, with a desktop notification on drift or review | Rerun a workflow on compatible files as they arrive, without the CLI |
| F-4 | **Schedules** around the headless runner (cron preview, last/next run, logs). `scheduler/` is only an in-process job queue today | Makes unattended runs discoverable without leaving the app |
| F-5 | **Data-quality assertions as steps:** "expect unique order_id", "expect amount not null ≥ 99%", "row count within ±20% of last run". Failures block export (exit 3) | Turns implicit checks into explicit, versioned contracts |
| F-6 | **Per-column drift policies** and accepted-baseline management (see item 7.6) | Cuts drift noise so real drift stands out |
| F-7 | **Recipe diff and versioning:** show workflow version history with a YAML diff, and restore a version | Recipes are the product, so changes to them should be reviewable |
| F-8 | **Fuzzy dedupe / value clustering** for `map_enum` (suggest `N`, `north`, `NORTH ` → `North` from profile top values) | Turns the most tedious manual step into one click |
| F-9 | **Output destinations:** write to a SQLite/Postgres table or a folder with a dated filename template (`orders-{yyyy-mm}.csv`) | Recurring exports usually land in the same place |
| F-10 | **Shareable run report:** a self-contained HTML/PDF of a run (inputs, mapping, drift, step counts, output schema) | An audit trail to hand to whoever receives the data |
| F-11 | **Sample gallery:** more packs (contacts dedupe, bank-statement normalising, inventory + supplier join), each with a guided checklist | Each pack teaches one feature. Doubles as regression fixtures |
| F-12 | Signing, auto-update, macOS/Windows builds (carried from Phase 6) | Distribution |

## Sample data & workflows

`examples/sample-orders/` (added with this audit; every scenario was checked with the headless runner):

- **January** clean run: 39 → 30 rows (trims, email validation, region mapping, currency/date parsing, test-order
  filter, dedupe, price-list join).
- **February:** renamed columns resolve through aliases. A new column and a new region are drift, so
  `--fail-on-drift` exits 3 and leaves the output untouched.
- **March:** missing required `sku`, so exit 2 (needs mapping review).
- **Regional summary:** a second recipe chained on the first output (filter + SQL rollup → 11 rows).
- **Built-in teaching moments:** the `USD` suffix (UX-14) and noisy customer-name drift (UX-15).

Item 7.1 puts this pack in the app as a one-click sample project, and F-11 grows it into a gallery.
