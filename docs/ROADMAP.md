# Refinery roadmap

Follows [REVIVAL.md](REVIVAL.md) (milestones 1, 2A and 2B are done). The product focus stays
the recurring loop: **import → inspect → preview → commit → export → rerun on next month's file.**

Estimates are rough single-developer effort. Phases 1–2 are cheap and reduce risk; phase 3 unlocks
most later work.

## Guiding principles

1. **Narrow scope.** The recurring cleanup loop is the product. Charts, scripting and graph
   editing compete with mature tools. Keep them experimental until the core loop is polished.
2. **The recipe is the product.** A workflow is a readable, version-controllable YAML file
   (steps + input contract). The desktop app edits it. A command-line runner executes it.
3. **SQL everywhere.** Every supported step compiles to DuckDB SQL: one correctness surface, one
   performance model, no Go/SQL parity drift.
4. **Safety is the selling point.** Reviewed column matches, immutable snapshots and atomic
   exports. Show it in the UI, e.g. "Matched 12/12 columns · 0 changes detected".
5. **Refactor in passing.** Split oversized files while working in them, not as a separate project.

## Phase 1 — Housekeeping (~1–2 days)

- [x] Stop tracking generated sidecar binaries: `src-tauri/binaries/*` untracked and ignored
      (only `.gitkeep` is kept). History not rewritten; old blobs remain in past commits.
- [x] CI (`.github/workflows/ci.yml`): gofmt, `go vet`, `go test -race`, UI lint/test/build,
      and `cargo check` after building the sidecar.
  - [x] Follow-up: pin actions to commit SHAs.
- [x] LICENSE: MIT.
- [x] Fix the nested `<button>` in `ProjectSidebar.tsx` (`SectionHeader`).
- [x] Experimental features are already unreachable from the UI: the graph editor components
      (`AddNodeDialog`, `DependencyView`, `WorkflowTreeView`, `NodeDetailPanel`, `ScriptNodeEditor`)
      are not imported anywhere, workflows only create `transform` steps, and the transform panel
      offers only built-in operations. No toggle needed. Deleting the unused graph UI is decided in
      phase 3. The backend graph/runtime endpoints remain reachable until phase 2 adds auth.

**Done when:** CI is green on main, the repo has no generated binaries, and experimental
features are hidden by default.

## Phase 2 — Secure the local backend (~2–3 days)

- [x] Per-launch token: the Go backend generates 32 random bytes at startup and prints
      `TOKEN=` before `PORT=` on stdout, a pipe only Tauri reads. The Rust proxy sends
      `Authorization: Bearer`. The WebSocket offers the subprotocols `refinery.events` and
      `refinery.token.<token>`, and the server echoes only `refinery.events`.
- [x] CORS support removed: the webview reaches HTTP only through the Rust proxy. The
      `Host` header must be `127.0.0.1:<port>` or `localhost:<port>`, which blocks DNS
      rebinding. WebSocket origins are limited to the exact Tauri origins and the Vite dev
      server (`localhost:5173`), not any localhost port.
- [x] SQL nodes run in a separate in-memory DuckDB (`duckdb.OpenSandbox`) with
      `enable_external_access=false` and `lock_configuration=true`: no file reads/writes,
      ATTACH, or extension loading, and no visibility of app tables. (SQL nodes were later
      removed with the graph engine; the sandbox is kept for the planned SQL step.)

**Done when:** a request to the backend port without the token fails. A webpage in a normal
browser cannot drive the backend. SQL nodes cannot read arbitrary local files.

## Phase 3 — One execution engine (~1–2 weeks)

- [x] **Decision: saved steps are the only execution model; the graph engine is removed.**
      Your data had 1 graph node, 0 edges and 0 artifacts, against 15 step workflows and 11 runs.
      Every safety feature (contracts, reviewed matching, snapshots, budgets, replay) existed only
      for steps. The graph would have needed all of them rebuilt, a canvas UI, and the Deno
      code-execution surface. Removed: `dag/`, `runtime/`, `graph_handlers.go` (11 routes),
      graph domain types, store node/edge/artifact methods, and 7 unused UI files (~4.5k lines).
      The `nodes`/`edges`/`artifacts` tables remain (inert legacy data, cleaned up on workflow
      delete). The graph's useful ideas return as step features below.
- [x] Move operations to SQL, each with a Go parity test:
  - Unicode case: DuckDB matches Go for every code point except `ß` under upper, handled by
    splitting on it. The non-ASCII fallback is gone.
  - Sort: new total order shared by both engines (nulls, numbers, then text bytewise; stable).
    The old per-pair comparator was not transitive on mixed columns.
  - Filter and derived: a DSL→SQL compiler reproducing `dsl.EvalRow` exactly (`fmt.Sprint`
    text, `fmt.Sscanf("%f")` token rules, both truthiness rules). Hex and binary-exponent
    numbers raise a marker and the step reruns in Go. Not compiled: `split`, `parse_date`,
    `parse_number`, `map`, mixed-type `if`, non-literal regexes, typed columns in expressions.
  - Cell operations on integer and boolean columns.
  - Fixed on the way: DECIMAL values printed as driver structs (`{4 2 1234}`) in Go rows
    and CSV exports.
- [x] Remaining operations, now all disk-backed:
  - titlecase, split, extract_regex, validate_regex: native SQL matching Go.
  - parse_number, parse_currency, validate_url: redefined explicitly (no data to stay compatible
    with) as `transform.NumberPattern` / `transform.URLPattern`, shared by both engines.
  - parse_date, parse_json, and every cell op on float/DECIMAL/date/JSON columns: DuckDB scalar
    UDFs call `transform.Cell` on the scanned Go values, so they match Go by construction.
  - Sorting date/JSON columns via sort-key UDFs; filters with uncompilable expressions via a
    filter UDF that runs `transform.FilterMatches`.
  - Still Go-only (bounded): derived steps whose expression the DSL compiler rejects, because
    their result type is only known per row.
- [x] Dropped legacy data support (data deleted): schema stamped `PRAGMA user_version = 1`
      with no migrations, unused tables/methods removed, no re-import from original sources.
- [x] HUGEINT columns lose precision in snapshots: Parquet has no 128-bit integer, so DuckDB
      wrote them as DOUBLE. Fixed: stored as BIGINT/UBIGINT when every value fits, else exact text.
- [x] Exact full-dataset profiling: shared `profiler.ColumnSummary` definitions computed in SQL for
      snapshots and in Go for row datasets, finished by one shared step. Sampling removed. Also fixed
      nondeterministic ties, null handling, zero snapshot null/unique counts and candidate keys.
- [x] Retired the Go fallback. Every import (CSV, Parquet, XLSX, JSON, SQL) becomes a snapshot,
      streamed through DuckDB with full-data type inference. Every operation runs in DuckDB (Go UDFs
      for derived expressions the compiler cannot translate). Binding, profiling and export are
      snapshot-only, the store holds metadata only, and inline cell editing is removed (datasets are
      immutable). Go only reads bounded preview pages.
- [x] Full-dataset preview summary for order-sensitive steps (sort, dedup, filter): row-count
      and diff statistics across the whole dataset, not just the first-N preview.
- [x] **Join/union step** with a reference dataset (`join` inner/left on key columns, `union` by
      name), including recurring reference inputs: `params.input` names a workflow input with its own
      contract. Select or import each reference in the desktop and review mappings as needed;
      in the CLI, pass `--input NAME=FILE` and configure aliases for unattended runs.
- [x] **SQL step**: user SQL against the table `input`, run in a per-step sandbox DuckDB file (no file/network access); replaces the in-memory `duckdb.OpenSandbox`
      (replaces Deno scripting as the escape hatch).
- [x] **Step caching**: cache key = input dataset + step definition (binding and transforms; SQL steps uncached).
- [x] Split `handlers.go` into per-feature files and `GridView.tsx` into `views/grid/` modules (a data hook remains a possible follow-up). Originally: split `GridView.tsx` into a data hook,
      virtual table and toolbar.

**Done when:** every supported step has one SQL implementation, there is one tested runner, and
no supported operation has a row cap.

## Phase 4 — Trustworthy recurring runs (~1 week)

- [x] Detect data changes between runs: store per-run input stats (null rate, distinct count,
      enum values, row count) and compare them with the previous successful run, for the primary
      input and each named reference. Identify inputs without a baseline rather than reporting no drift.
- [x] Contract editor UI (validated server-side): required/optional fields, types, aliases. Today these are edited
      only through JSON/YAML/API.
- [x] Run history: input file → mapping used → output, with drift warnings; re-export any
      past run.
- [x] Run summary banner ("Matched N/N columns · M warnings · output schema unchanged").

**Done when:** a second month's run reports schema and statistical changes, and the user can
audit and reproduce any earlier run.

## Phase 5 — Disk management and portability (~1 week)

- [x] Clean up old snapshots (startup + on demand; keeps imports, commits, run inputs/outputs and the latest two runs' intermediates): reference-counted garbage collection for snapshots that no
      dataset, run or undo entry uses.
- [x] Show disk usage in the app and warn as free space runs low.
- [x] Portable data directory: snapshot paths are stored relative to it. To move it: close the
      app, move the directory, set `REFINERY_DATA_DIR` (no in-app move command).
- [x] Backup/restore (in-app backup; `refinery-backend restore <archive>` into an empty directory) of the whole data directory, accounting for SQLite WAL files.
- [x] Within one backend, cleanup, backup and deletion do not overlap with snapshot publication
      or with each other. If storage is busy, retry after the active import, run or maintenance job finishes.
- [x] Clean up leftover DuckDB spill directories (now under `<data>/tmp`) at startup, which an abrupt termination can
      leave behind.

**Done when:** long-term use doesn't grow disk usage without limit, and moving or restoring
the data directory works.

## Phase 6 — Headless runner and packaging

- [x] Recipe file format (YAML, `workflow.v2`) as the single source of truth for steps + input contract (columns, types, required, aliases).
- [x] Command-line runner (`refinery-backend run --recipe … --input … --out … [--data-dir] [--fail-on-drift]`; exit 2 = needs mapping review, 3 = drift): `refinery run recipe.yaml --input march.csv --out clean.csv`.
      It uses the same engine and column-matching rules, and exits with a non-zero code when
      a match needs approval. With `--fail-on-drift`, detected drift on any input rejects the
      run before exporting; the attempt remains in history without advancing the drift baseline.
- [x] Package for Linux: `npm run build` produces a `.deb` (app + backend, desktop entry, icons). Still open: signing and auto-update (need release keys and an update server), and other OSes.
- [x] Graceful sidecar lifecycle: the backend stops gracefully when the app exits (stdin closes) or on SIGTERM; the shell restarts it after a crash (backoff, max 3 per 5 min) and the UI shows a banner.

**Done when:** the same recipe gives the same output from the desktop app and from cron/CI,
and there is an installable signed build for the primary OS.

## Phase 7 — UX foundations

From the [design audit](DESIGN-AUDIT.md) (finding IDs `UX-n` refer to it). The engine was ahead of the interface;
this phase makes the recurring loop visible and learnable.

- [x] **Sample project in-app** (UX-24, UX-5). "Open sample" on the home screen and in the command palette:
      `POST /samples/orders` extracts the embedded pack (kept identical to `examples/sample-orders` by a test) under
      `<data>/samples`, imports it, and creates the workflow with its inputs selected. A checklist (*Profile → Step
      through → Run → Next month → Review changes → Schedule*) ticks off from real actions. Dropping a file now
      creates the project *and* a workflow that uses it, as the copy said.
- [x] **Step cursor: previews chain** (UX-1, UX-2). `POST /workflows/{id}/materialize {beforeStepId|throughStepId}`
      runs the enabled steps before or through a step through the step cache, mapping the input through the contract
      when it matches. It compiles only the steps it applies, so a new unconfigured step does not block earlier
      cursors. Results are tagged `producedBy=preview` and collected after an hour. The left panel is the
      pipeline (Input → steps → Result); the data views follow the cursor, and the step editor previews on the
      step's input. "Apply"/undo became **Save step**, and project dataset listings show imports only (`?all=true`
      lists derived data). `/transform/commit` stays for API and tests; the UI no longer calls it.
- [x] **Workflows remember their inputs** (UX-4). `PUT /workflows/{id}/inputs` stores `selectedInputs` (UI state,
      not the recipe; the version is unchanged). Falls back to the latest successful run's inputs.
- [x] **YAML recipes in the UI** (UX-3, UX-25). Import recipe (into the current project) and the Recipe panel's
      export; the **Run headless** command builder shows the exact `refinery-backend run …` command, a
      `--fail-on-drift` toggle and the exit codes.
- [x] **Workflow screen re-layout** (UX-8, UX-9, UX-10, UX-12, UX-23). Workspace header and tabs in one 40px row
      with a collapsible project sidebar. One 44px workflow toolbar with Run at the far right. Contract, Runs and
      Recipe open in a resizable inspector. A slim run bar replaces the footer, and each error shows once. The
      workflow view was split into `views/workflow/*` modules.
- [x] **Trust surfacing** (UX-14, UX-15, UX-17):
  - Runs record per-step metrics (rows in/out, values that became empty). The run bar, the Runs panel, the step
    list chips and the CLI (`refinery: step "…": 6 value(s) became empty in amount`) report them.
  - Drift compares trimmed values. Contract columns take a drift policy (`stats` = no value tracking for free
    text, `ignore`), in the contract editor and as `columns[].drift` in recipes.
  - Operation labels state their effect ("Validate email (blank invalid)", "Parse currency (blank if unreadable)").
  - Dropped: "accept as new baseline". App runs never reject on drift, so every successful run already becomes the
    baseline; CLI rejections keep the old one by design.
  - Follow-up: an optional per-column threshold ("fail if more than N values are emptied") for unattended runs.
- [x] **Close the data → workflow loop** (UX-6, UX-7, UX-11, UX-16). "New workflow from this data"; issue fixes in
      the dataset explorer and the grid's column inspector create or extend a workflow. Unsaved step edits are guarded
      on step, view and cursor changes and on tab close. Tabs are kept per project. Charts report profiling errors.
- [x] **Design-system pass** (UX-18 – UX-22). Muted text meets WCAG AA (gray-500 lightened, gray-600/700 text
      banned by `designTokens.test.ts`); 11px minimum type; system fonts; the undefined `.input` class is removed.
      A shared `Dialog` (role, aria-modal, focus trap and return, Esc) is used by the palette, SQL dialog and
      confirmations. One `useResizable` hook gives keyboard resizing for all panels.
- [x] **Found on the way:** a second project could not be created (`projects.directory` is unique and the app
      always sent `""`); the store now keeps a per-project placeholder.

**Done when:** a new user can open the sample project, see each step's effect in sequence, run January then February,
understand the drift report, and copy a working headless command, all without reading docs. Verified end to end in a
browser against the real backend.

## Phase 8 — Design upgrades (~2 weeks)

- [ ] **Step list 2.0:** drag-and-drop reorder, insert between steps, plain-language summaries ("Map 9 region
      codes → 4 values"), a per-step row-count sparkline from the last run, and toggling a step previews the
      resulting diff.
- [ ] **Run comparison:** pick any two runs and compare per-column stats (null %, distinct, top values), row-count
      deltas and the output schema diff. Opens directly from a drift chip.
- [ ] **Project home:** cards show workflow count, last run status and time, and a drift badge. A project landing
      page lists workflow · last input · last run · drift · next expected file.
- [ ] **Grid upgrades:** "Make this a step" from the current grid filter/sort, column pinning, a cell detail popover
      for long and JSON values, and keyboard cell navigation.
- [ ] **Light theme and density toggle** (comfortable/compact), both driven by tokens.
- [ ] **Consistent empty and loading states:** skeletons everywhere. Every empty state offers a primary action and a
      link to the matching sample.

**Done when:** steps can be rearranged and understood without opening them, and any two runs can be compared in two
clicks.

## Phase 9 — High-value features

Rough priority order. Each feature ships with a sample pack or an extension of `examples/sample-orders`.

- [ ] **F-1 Column operations:** rename, drop/select/reorder, cast type. These are the most common cleanups and
      currently need a SQL step.
- [ ] **F-2 Aggregate and pivot steps:** group by + sum/count/avg/min/max, and pivot. The regional summary sample
      needs SQL today.
- [ ] **F-5 Data-quality assertions as steps:** "unique order_id", "amount not null ≥ 99%", "row count within ±20% of
      last run". A failure blocks export (exit 3 headless).
- [ ] **F-6 Per-column drift policies and baseline management**, building on Phase 7's trust work.
- [ ] **F-8 Value clustering for `map_enum`:** suggest groupings (`N`, `north`, `NORTH ` → `North`) from profile top
      values, or fuzzy-match duplicates.
- [ ] **F-3 Watched folder / inbox:** a new file matching a pattern queues a run, with a desktop notification on drift
      or when review is needed.
- [ ] **F-4 Schedules:** cron-style schedules around the headless runner, with last/next run and logs.
      `scheduler/` is only an in-process job queue today.
- [ ] **F-9 Output destinations:** a SQLite/Postgres table, or a folder with a dated filename template
      (`orders-{yyyy-mm}.csv`).
- [ ] **F-7 Recipe versioning:** workflow version history with a YAML diff, and restoring a version.
- [ ] **F-10 Shareable run report:** a self-contained HTML/PDF of inputs, mapping, drift, step counts and output
      schema.
- [ ] **F-11 Sample gallery:** contacts dedupe, bank-statement normalising, inventory + supplier join. Each has a
      guided checklist and doubles as a regression fixture.
- [ ] **F-12 Distribution:** signing, auto-update, macOS and Windows builds (carried over from Phase 6).

## Later / unscheduled

- ~~Multi-input/merge model~~ — done: one primary input plus reference inputs for join/union.
- ~~Replace mutable inline cell edits~~ — inline edits removed (datasets are immutable); a dedicated "edit cell" step type could be added.
- Re-evaluate scripting, HTTP enrichment and charts once the core loop is stable (after Phase 7).
