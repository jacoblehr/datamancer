# Refinery roadmap

Follows [REVIVAL.md](REVIVAL.md) (milestones 1, 2A and 2B are done). The core loop is
**import → inspect → preview → commit → export**, with the option to save and rerun the workflow on other tabular data.

Phases 1–9 record completed core work and the distribution gap. Phases 11–15 record v1 implementations and their checks. Phase 10 (release readiness) is ongoing; Phase 16 (plugins) is on hold. See the [ranked shortlist](#ranked-shortlist) for current priorities and the [audit shortlist](#audit-shortlist-2026-12) for hardening work. Phase numbers are stable references, not a mandate to finish Phase 16 first.

## Guiding principles

1. **Narrow scope.** Focus on inspecting, cleaning, and transforming tabular data from files or databases, whether
   the task is ad hoc, event-driven, or scheduled. Prioritize that loop over general-purpose scripting or graph editing.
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
- [x] LICENSE: AGPL-3.0-only (moved from MIT; see [licensing notes](LICENSING.md)).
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

- [x] Recipe file format (YAML, `workflow.v1`) as the single source of truth for steps + input contract (columns, types, required, aliases).
- [x] Command-line runner: `refinery-backend run --recipe recipe.yaml --input march.csv --out clean.csv`. Exit 2 means mapping needs review; exit 3 means a data check or strict drift rejection.
      It uses the same engine and column-matching rules, and exits with a non-zero code when
      a match needs approval. With `--fail-on-drift`, detected drift on any input rejects the
      run before exporting; the attempt remains in history without advancing the drift baseline.
- [x] Package for Linux: `npm run build` produces a `.deb` (app + backend, desktop entry, icons). See F-12 for native build candidates, signing and updates.
- [x] Graceful sidecar lifecycle: the backend stops gracefully when the app exits (stdin closes) or on SIGTERM; the shell restarts it after a crash (backoff, max 3 per 5 min) and the UI shows a banner.

**Status:** desktop/CLI recipe parity and Debian packaging are verified. Signed builds are tracked under F-12 and Phase 10.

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
  - Follow-up shipped: a per-column threshold for values emptied by a run (see Phase 9).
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

## Phase 8 — Design upgrades

- [x] **Step list 2.0:** drag-and-drop reorder, "Insert after" on the selected step, plain-language summaries
      ("Map 9 values in region"), and per-step chips from the last run (rows removed, values emptied). Step actions
      appear only on the selected step, so they never cover a title.
  - Toggling a step previews the final output's row count and schema with and without that change before saving. The Runs panel shows an output row-count sparkline across recent successful runs.
- [x] **Run comparison:** "Compare with previous" on each run opens a side-by-side view. It shows input schema and value
      changes (new or removed columns and categories, null-rate moves, distinct counts) for the primary and reference
      inputs, rows out and emptied values per step, and the output size.
- [x] **Project home:** `GET /projects/overview` powers home cards (workflow and dataset counts, latest run with drift
      and emptied badges). The workspace landing page lists each workflow's last input, last run and rows out.
- [x] **Grid → steps:** "Make this a step" turns the workflow grid's filters (values, blanks, conditions) into a SQL
      step and its sort into a sort step, inserted right after the point the grid shows.
  - Inspect a column to pin it, use arrow keys to navigate the grid, and press Enter or **View cell** to read a full value (including formatted JSON).
- [x] **Optional light theme.** Dark stays the default. Theme (Dark / Light / Match system) is set on the home screen
      or in the command palette. Colours are CSS variables, so the dark palette is unchanged.
  - **Compact rows** toggles grid density and remembers the preference.
- [x] **Empty and loading states:** workflow, data, profile, chart and diff views explain what's loading or suggest a next action when there's no result.

## Phase 9 — High-value features

- [x] **F-1 Column operations:** `select_columns` (keep in order, or drop), `rename_columns`, `cast` (blank if
      unconvertible, reported by run metrics).
- [x] **F-2 Aggregate and pivot:** group by + count, count distinct, sum, avg, min, max (deterministic order).
      Explicit pivot categories become named output columns; absent categories don't change the schema.
- [x] **F-5 Check steps:** `assert` with `unique`, `not_null` (minimum % filled) or `row_count` (min/max). The data
      passes through unchanged; a failure stops the run with "check failed: …" (exit 3 headless, output untouched),
      and previews show the message. The sample checks that order IDs are unique.
- [x] **F-6 Per-column drift policies** (Phase 7): `stats` / `ignore` in the contract editor and recipes.
- [x] **F-8 Value clustering:** "Suggest from the data" on Map values groups case/spacing variants and unambiguous
      short codes (`N`, `north`, and `NORTH` with trailing whitespace → `North`) from the profile of the data at that step.
- [x] **F-9 Output destinations:** `--out` and `--report` accept dated paths and `{input}`. Use
      `--target-file` instead of `--out` for a SQLite, MySQL or Postgres table.
- [x] **F-10 Run report:** a self-contained HTML report per run (inputs and matching, drift, steps, output columns):
      "Report" in the app, `--report FILE` on the CLI (also for failed runs).
- [x] **F-3 Watched folder / inbox:** each workflow can queue runs for new matching files. Drift and review failures
      appear in recent activity and in-app notifications, with background desktop notifications where permitted.
      `refinery-backend automate` runs the same inboxes without a window; stop the app first.
- [x] **F-4 Schedules:** Automate supports presets and five-field cron expressions in local time. The Recipe panel
      generates the headless command for OS scheduling or CI.
- [x] **F-7 Recipe versioning:** metadata schema v2 records each workflow's current recipe on upgrade, then versions
      future edits. The Recipe panel compares an older recipe with current YAML and can restore it as a new version.
- [x] **F-11 Sample gallery:** monthly orders, contact deduplication, and a warehouse reorder report with a supplier
      join. A test keeps the embedded recipes and sample data identical to the walkthrough files in `examples/`.
- [~] **F-12 Distribution:** a native build workflow is configured for macOS ARM64 and Windows x64 bundle candidates.
      Run and verify these candidates on their target platforms. Signing, notarization and auto-update still need
      release credentials and an update endpoint.
- [x] **Follow-up from Phase 7:** set a per-column `max_emptied` limit in a recipe or the Contract editor.
      Exceeding the limit fails the run before output is published.

## Phase 10 — Release readiness

**Status:** The candidate workflow stages native installers with checksums and automated smoke logs. The [installed-app checklist](RELEASE-CHECKS.md#clean-installed-app-check) is ready, but clean native install, gallery export, and relaunch results are still outstanding. Candidate testing does not need production signing credentials. Pre-release verification on Linux (2026-12): `go vet`, Go and UI tests, lint, property, fuzz and mutation runs, DB exporter tests against MySQL and Postgres, and the 20M-row `make bench-large` envelope all pass, and `make build` produces the `.deb`. None of this replaces the clean-machine checks below. See the [execution plan](ROADMAP-PLAN.md#phase-10--release-readiness).

**Goal:** turn native build candidates into releases people can install and upgrade safely. This closes F-12, not a new feature track.

- [ ] Test installation on clean Linux, macOS ARM64, and Windows x64 machines. Open a sample, run it, export it, quit, and relaunch with the same data directory. Record the tested OS versions and retain installer checksums and smoke-test results.
- [ ] Document release and rollback procedures, including when to back up before a metadata migration. Provision signing and macOS notarization credentials outside the repository; document who can publish and rotate them.
- [ ] Add a signed update channel and a staged release checklist. Verify valid updates, rejection of invalid signatures, interrupted downloads, and that an upgrade preserves existing data and recipes.

**Depends on:** target-platform runners or machines; signing and notarization credentials and an update endpoint for production releases. Don't block local verification on credentials.

**Done when:** a clean install and a supported-version upgrade pass on each published target, the update signature is verified, and the rollback procedure has been rehearsed with a disposable data directory.

## Phase 11 — Reliable unattended runs

**Goal:** make watched folders and schedules safe to leave running without someone watching the app.

- [x] Enforce a single writer per data directory across the desktop, automation worker, headless runner, and restore command. A conflicting process exits with instructions rather than sharing mutable state.
- [x] Persist one job per observed file version, distinguish interrupted jobs, and require explicit retry or replay. Publish unattended exports atomically without replacing an existing destination.
- [x] Document readiness and schedule policy. Show the next check, job state, last activity, and why a version is waiting or blocked.
- [x] Expose actionable failures in the job list and worker logs. Retry by job ID, or approve a mapping before continuing.

**Depends on:** the existing inbox/scheduler, run history, and metadata store. Land writer exclusion before recovery and retry changes.

**Verification:** process-level writer contention and backend tests for a fresh file, output collisions, both sides of publication with seeded interrupted state, and daylight-saving transitions. Native release smoke tests and kill-at-publication fault injection remain follow-up checks.

## Phase 12 — Reproducibility and retention

**Goal:** explain which inputs and recipe produced a result, and what can be safely removed.

- [x] Record the exact YAML recipe and its SHA-256 digest, engine build, input snapshot IDs, and resolved mappings. Include provenance in run reports.
- [x] Add **Replay this run** using the recorded recipe and retained snapshots. Missing inputs or recipes block replay; the current workflow and drift baseline are unchanged.
- [x] Preview and confirm cleanup of run intermediates, stale previews, and orphaned snapshot files. Keep inputs, outputs, selected datasets, and recorded check snapshots. Require a new preview when deletion candidates change.

**Depends on:** recipe history from Phase 9 and single-writer protections from Phase 11 for destructive retention operations.

**Done when:** a sample run replays against its original inputs after the recipe is edited; backup/restore preserves the recorded provenance; and cleanup preview and execution agree without removing retained dependencies.

## Phase 13 — Better imports and review

**Goal:** turn ambiguous inputs and blocked runs into specific choices users can act on.

- [x] Preview XLSX worksheets and CSV/TSV delimiter, encoding, and header settings before import. Save options with the snapshot and reuse them when replacing a workflow input.
- [x] Review blocked inbox jobs in Automate. See expected and available columns plus confidence. Approve just this job or save aliases to the workflow's contract.
- [x] Show the failed check's step, observed result, and expected threshold. On demand, show up to ten affected row positions for uniqueness and fill checks without revealing cell values.

**Depends on:** durable job IDs from Phase 11 and the existing contract and preview APIs. Import options can ship independently of the review queue.

**Done when:** a user can choose a non-default sheet, rerun on renamed headers, approve the mapping, and diagnose a failed check on sample data without changing the source file or guessing which step failed.

## Phase 14 — Report templates and inline reports

**Goal:** let users generate and inspect a report without leaving the workspace or rerunning the workflow.

- [x] Save reusable data-only templates with built-in counts, a missing-values chart, and an optional bounded sample table.
- [x] Render an inline report against a selected snapshot or completed run. Identify the exact source and return an error if it is unavailable.
- [x] Export standalone HTML with the same renderer and source. Workflow report publishing is separate.

**Depends on:** snapshot previews and the existing HTML report exporter. Use Phase 12 provenance for replayable reports.

**Done when:** a user saves a report template, renders it inline against two different snapshots or completed runs, and exports matching metrics, charts, and tables without changing the source, recipe, or run history.

## Phase 15 — Suggested fixes and cleanup presets

**Goal:** turn common data quality issues into reviewable steps and give users a starting point for recurring cleanup.

- [x] Preview suggested fixes for whitespace, casing variants, duplicates, and mixed dates with real engine results and profile evidence.
- [x] Offer contact cleanup, reconciliation, and inventory normalization presets. Require explicit column mapping before preview; users can edit the steps after adding them.
- [x] Save accepted fixes and presets as ordinary recipe steps. Nothing is applied to the source snapshot.

**Depends on:** profiling, contract mapping, step previews, and the review patterns from Phase 13. Does not require a plugin system.

**Done when:** a user can preview, accept or reject, and edit a suggested fix; start from a preset; and export the saved recipe to rerun it headlessly with the same result.

## Phase 16 — Plugin architecture (on hold)

**Reopen when:** A shipped adapter or report demonstrates a real need for separately versioned, out-of-tree delivery. First prove desktop/CLI parity for that capability and document an enforceable permission and resource boundary for each supported OS. A built-in adapter alone is not an argument for plugins. No promoted phase depends on this work.

**Goal:** extend Refinery through a small, versioned interface without weakening local-first defaults or making recipes harder to reproduce.

- [ ] Pilot one opt-in extension for a proven import/export adapter or report capability. Publish a manifest and interface that declare the plugin ID, version, supported capabilities, input/output schemas, and required host API version.
- [ ] Run executable plugins outside the app process with enforced time and resource limits. Deny filesystem and network access by default, grant only explicit permissions, and keep credentials out of recipes. Leave the existing SQL sandbox unchanged.
- [ ] Keep plugin IDs, versions, and configuration in `workflow.v1` recipes that require them. The desktop and headless runner should reject missing, incompatible, or denied plugins before execution, with a clear explanation and no silent fallback.
- [ ] Test install, enable/disable, upgrade, and rollback with the reference plugin. Require an explicit trust policy before supporting third-party code; defer a marketplace, custom UI, and general scripting.

**Depends on:** Phase 12 run provenance and a stable adapter or Phase 14 report interface. Use the reference plugin to validate the boundary before adding more extension points.

**Done when:** the same pinned reference plugin runs in the desktop app and CLI with matching results, denied permissions are enforced, and a missing or failed plugin leaves the source snapshot and existing output untouched.

## Ranked shortlist

The [simulated workflow walkthroughs](WORKFLOW-WALKTHROUGHS.md) exercised existing features and identified plausible friction. They are not evidence of customer demand. Prioritize the ability to install, repeat a workflow with the intended inputs, and explain what happened. Observe real operators before committing to new feature work.

| Order | Decision | Evidence required to advance |
|---|---|---|
| Now | **Phase 10: Verify the installed app.** Run the clean-machine matrix before feature expansion; candidate verification does not require production signing credentials. | Record native install, sample run, export, and relaunch/re-export for Linux x64, macOS ARM64 and Windows x64. Signing, update verification, and rollback rehearsal remain public-release gates. |
| Next: validate with users | **Make the second run understandable.** The toolbar now shows the primary and named reference selections; blocked review identifies the affected input and links back to its selector. The orders browser walkthrough covers both primary and reference recovery. | Observe a real operator naming both inputs before running, identifying the file and field that blocked March, and recovering without changing the recipe or silently swapping a reference. |
| Discovery | **Test exception handoff with existing tools.** Try a reconciliation result filtered and narrowed to approved keys and reason columns. Check how users interpret deduplication advice. | A second reviewer identifies the known exceptions and next action without amounts, matched rows, or the ledger. Only design a new export control if the existing path consistently prevents that outcome. |
| Discovery | **Document the headless readiness path first.** Show `validate`, `test --cases`, and scratch `preview` with a named reference and the relevant exit outcomes. | Prototype bind-only preflight only if real jobs still face costly or ambiguous previews. It must distinguish ready, unmapped required columns, and missing named references without executing transforms or changing persisted state. |
| Evaluation only | **Phase 22: Compare AI refinement with scan-only drafts.** Include the inventory missing-value case. No broader assistant scope or new operations based on simulation. | Set the bar before running the evaluation. Compare expected rows and keys, unintended changes, and time to a correct draft; report results separately from recipe validity. A successful preview that loses a required row fails the task. |

Phases 17–18 are delivered foundations, not next-up feature candidates. Phase 19 (JSON Lines) and Phase 16 (plugins) remain gated; Phase 23's typed SQL and cookbook are sufficient until a real recurring workflow demonstrates an operation gap. The [execution plan](ROADMAP-PLAN.md) retains delivery details for numbered phases.

## Phase 17 — Reconciliation walkthrough

- [x] Add a synthetic bank statement and ledger sample to the desktop gallery and `examples/`. Use shared transaction IDs and integer minor units; show statement-side matches, missing ledger entries, and amount mismatches with known results.
- [x] Show a second period with a compatible header rename and a bad input that stops before publication. Document how to run both paths from the desktop and CLI.

**Verified:** [Walkthrough](../examples/sample-reconciliation/README.md) and [CLI / desktop API evidence](../.planning/phases/17-reconciliation-walkthrough/17-VERIFICATION.md); native walkthrough not run.

**Depends on:** Existing sample gallery, reference input contracts, joins and checks. No new operation or dependency on Phase 18.

**Done when:** The gallery and exported CLI recipe produce the same expected exceptions; the bad case produces an actionable check failure without replacing existing output.

## Phase 18 — Repeatable keyed corrections

- [x] Add one saved `apply_corrections` step that reads an explicitly bound corrections snapshot and replaces one text column by exact text key. Preview the change count and block missing, blank or ambiguous correction keys before materializing a result.
- [x] Quick-add configured steps independently from the workflow editor; verify the same recipe in the CLI and in a replay. Do not add inline edits or write back to a source.

**Verified:** [User guide](KEYED-CORRECTIONS.md) and [CLI, desktop API and UI tests/build](../.planning/phases/18-repeatable-keyed-corrections/18-VERIFICATION.md); native walkthrough not run.

**Depends on:** Named inputs and the shared runner, Phase 12 provenance and replay, and Phase 13 review patterns. Phase 17 may provide a fixture but is not a prerequisite.

**Done when:** A corrected output can be produced from unchanged source and correction snapshots on both desktop and CLI; an invalid or ambiguous correction produces no new result and leaves any existing export intact.

## Phase 19 — JSON Lines import

**Gate: no-go.** No representative fixture from a named producer and concrete recipe; [see decision and staged-type evidence](../.planning/phases/19-json-lines-import/19-01-SUMMARY.md). JSON Lines was not implemented.

- [ ] Validate one concrete producer/workflow and pin fixture expectations for `.jsonl`/`.ndjson`: object per line, deterministic columns, explicit null and type behavior, and useful line errors.
- [ ] If validated, add the format to the shared file import path and desktop picker, then verify that desktop and CLI see the same snapshot data. Defer export, compressed streams and network connectors.

**Depends on:** The existing snapshot importer and input binding. No dependency on plugins or earlier shortlist phases.

**Done when:** The validated input can be imported and used by the same recipe on desktop and CLI; malformed input fails with a line number and leaves no published partial snapshot. Without a representative input or a bounded, faithful importer, stop after documenting the feasibility result.

## Phase 20 — Grid filter blank/literal fix

**Status: Done.** The mutation pilot found that a literal `__REFINERY_NULL__` cell value shared the blank option's key, so selecting one selected the other.

- [x] UI filter keys escape any value that could be mistaken for the blank marker (`valueKey`/`keyValue`), so the value-to-key mapping is one-to-one.
- [x] The grid query sends literal `values` plus an explicit `blank` flag. `GridNullKey` is removed from the backend.
- [x] Saved steps (`gridToSteps`) unescape keys, so each selection keeps its meaning.

**Done when:** a dataset holding both a blank and the literal marker text filters each separately in the grid and in a saved step. Tests: `TestGridValueListTreatsMarkerTextLiterally`, `toSteps` and `filterOptions` marker cases.

## Phase 21 — Recipe regression cases

**Status: Done (first slice).** `refinery-backend test --recipe FILE --cases DIR` runs each case folder (`case.json` with inputs, expected exit code and expected CSV) in a fresh data directory and prints a row diff on failure. No new recipe schema. The reconciliation sample ships three cases (January, February, duplicate IDs).

- [x] A deliberately changed recipe fails with a useful diff (`TestRecipeTestCommandCatchesChangedRecipe`).
- [ ] Revisit only on demand: expected check-failure messages, Parquet/XLSX expected outputs, order-insensitive comparison, and a desktop surface.

## Phase 22 — Assisted step suggestions (BYOK)

**Status: Steps 1–3 built; Step 0 only a first run and Step 4 not started.** Step 0 was meant to gate the assistant; it was run once, with no agreed threshold, and the assistant was then built at the user's direction. Treat model quality as unproven. This phase is not a plugin entry point and does not reopen Phase 16. It does not displace Phase 10, which still gates public releases.

An optional assistant that proposes workflow steps from a dataset's schema and profile. Refinery does not bundle a model or run a hosted service: the user supplies their own provider and key, or a local endpoint. The assistant only **proposes** steps; the existing validate, preview, drift and run paths do all the real work, and nothing is applied without an explicit accept.

**Principles**
- The assistant produces steps in the existing recipe/transform format. It is never a second engine.
- Off by default. With no provider configured, the app behaves exactly as today.
- Data leaving the machine is visible and opt-in. Default payload is schema and column profile statistics; sample rows are a separate per-workflow opt-in.
- Local endpoints (Ollama, LM Studio, vLLM, any OpenAI-compatible URL) are first-class, not an afterthought.

### Step 0 — Experiment (before any UI)
- [ ] With a throwaway script, give 3–4 models the schema/profile of the four sample projects and ask for cleanup steps as `TransformSpec` JSON. Score: parses, passes `ValidateOperation`, preview succeeds, matches the sample recipe's intent.
- [ ] Proceed only if a small local model and one hosted model both clear a threshold agreed beforehand. Record results in this section.
- [ ] Also test the subscription route: run `claude -p` and `codex exec` non-interactively on the same tasks. Confirm each can run with tools disabled, in a scratch working directory, without reading the data directory, and that its output parses as steps. If a CLI cannot be restricted this way, drop it as a provider. Record the exact flags used and the vendor terms checked.
  - Probe: `scripts/step0-cli-probe.sh` (synthetic data only; spends a little subscription quota). First single run, claude 2.1.282 and codex 0.157.0: both returned steps that parse and pass `validate`, and neither echoed a canary file. `claude` runs with `--tools "" --permission-mode dontAsk --no-session-persistence`. `codex exec` has no flag that removes its shell tool, so it relies on `--sandbox read-only` in a scratch directory, which still permits reads elsewhere on disk; treat codex as weaker isolation until that is resolved. One run per CLI is not a result: the threshold, the sample projects and vendor-terms check are still open.
  - Recipe-generation run (`scripts/step0-generate-eval.py`; contacts, orders, inventory and reconciliation samples; prompt is the no-values profile, the catalog, the deterministic draft and a one-line goal; one validation retry allowed): all 8 model replies (claude and codex) passed `validate` with no retry. 6 of 8 ran on the sample file with `preview`. The other 2, both from claude, added `assert` steps requiring 100% fill that the sample data fails, so the recipe rejects its own input (exit 3). Recall of the hand-written recipes' (op, column) pairs: baseline 0.21/0.36/0/0, models 0.12-0.57, above the baseline in 7 of 8 cells, with more extra steps (up to 9). This used one run per cell and a crude recall measure (the hand recipes use joins and inputs a single file cannot reveal), and I did not fix a pass threshold beforehand, so it shows the route is viable, not that it clears a bar. Still open: the agreed threshold, a local model, human review of draft quality, repeat runs for variance, and the vendor-terms check.
  - The baseline run found a real bug: the draft declared column types from the profile's inference, which disagree with the importer's types, so 3 of 4 drafts were blocked at binding on their own file. Fixed (the contract lists column names only), with `TestGeneratedDraftsPreviewOnTheShippedSamples` as the guard.

### Step 1 — Agent-facing tool package (backend, no AI)
- [x] A step catalog (`src/backend/catalog`): operations, parameters and examples, exposed as `refinery-backend steps --json`. Tests fail if the catalog and the engine's operation list disagree, if an example does not validate, or if a shipped example recipe fails validation.
- [x] A JSON Schema for `workflow.v1` recipes generated from the catalog (`refinery-backend schema`).
- [x] The expression language documented from the parser's own function list. Authoring it exposed that the grammar has no arithmetic or `and`/`or`; the catalog states that and the validator rejects such expressions with a pointer to the docs.
- [x] `inspect`: row count, types, null and unique rates, patterns, issues and suggested steps. No cell values unless `--samples` (`TestInspectOmitsCellValuesUnlessAsked`).
- [x] `validate --recipe` with structured step-level errors (step number, ID, field), including unknown fields, missing parameters, enum values, undeclared inputs and expression errors.
- [x] `preview --recipe --input`: runs in a scratch data directory and returns per-step row counts, emptied values, drift and a bounded result (`TestPreviewReturnsBoundedResultAndStepCounts`).
- [x] `--json` for `run` and `test`, with unchanged exit codes.
- [ ] Not done: column-level checking of a recipe against a specific input before running (`preview` finds these by running). Per-step row previews, as in `POST /transform/preview`, are not exposed on the CLI; `preview` shows only the final result.

### Step 2 — Provider layer (backend) — built
- [x] `assist.Provider` with an OpenAI-compatible adapter (custom base URL, so local servers work), an Anthropic adapter, and a `cli` kind that runs the user's own `claude` or `codex`. Calls come from the sidecar, never the webview. No automatic retries resend data; redirects are not followed, so a key cannot be forwarded.
- [x] API keys in the OS keychain (`go-keyring`; Secret Service on Linux), or read from an environment variable the user names. Never in `assist.json`, recipes, backups (the settings file sits outside the archive) or logs; provider errors have the key scrubbed and are length-capped. Tests assert the key is absent from the settings response and file.
- [x] The `cli` kind accepts only `claude` or `codex` (a settings route must not become command execution), runs in a scratch directory, with a timeout and an output cap. `claude`: `--tools ""`, no session persistence. `codex`: read-only sandbox only, which still permits reads; documented as weaker.
- [x] Settings screen: provider, model, base URL, key, environment variable, local-only, and "Test connection", which sends one fixed message with no dataset data. Local-only refuses anything that is not a loopback OpenAI-compatible server, including CLI providers.
- [x] Generation runs as a background job (`POST /datasets/{id}/assist/generate`, poll `GET /assist/jobs/{id}`, cancel with `DELETE`): ordinary requests have a two-minute budget and two slots, which a model call would exceed and block. One job at a time.
- [ ] Not done: Windows and macOS keychain behaviour is untested (the package compiles for both); an error-message pass for provider-specific failures (quota, expired login); streaming; a per-provider token budget.

### Step 3 — Assistant panel (refine only)
- [ ] "Suggest steps" on a dataset or column, plus "Explain this recipe" and "Suggest a fix" for a failed step or drift report. No open-ended chat in the first release.
- [x] **Generate a recipe from an issue scan, no model (done).** `refinery-backend generate --input FILE` (`src/backend/generate`) turns the profiler's issues and suggested fixes into a validated `workflow.v1` draft: steps ordered trim, case, validate, parse, then dedup; steps whose safety the scan cannot judge (mixed date formats) are written disabled; mostly-empty columns, mixed types and outliers get no step and appear under review. It works with no provider configured and is the baseline for the model-assisted version. Exposed to the desktop app through `POST /datasets/{id}/generate-recipe`, `POST /recipes/validate` and `GET /catalog`, and in the workflow screen as **Draft from scan** (`ScanDraft.tsx`): every step is previewed before it is added, and steps the scan cannot judge safe start unticked.
- [ ] **Model-assisted recipe generation.** Starts from the issue-scan draft instead of a blank page, so the model's job is to refine it against the user's goal. From a file (or a dataset) and an optional one-line goal (or a dataset) and an optional one-line goal ("clean this for import into the CRM"), the assistant drafts a complete `workflow.v1` recipe: input contract, steps and checks. The CLI gains `refinery-backend generate --input FILE --goal TEXT`, which prints the draft and its validation report and never runs it. The draft must pass `validate`, then `preview` on the user's own file, before it is offered. It is saved as a new workflow or recipe version only on explicit accept, and a first run still goes through the normal contract capture and drift checks. A draft that cannot be made valid after one retry is reported as failed, not repaired silently. Add generated cases for `test --cases` only if the user opts in.
- [ ] A "What will be sent" view before the first request per workflow, listing the exact payload. Sample-row sharing is a separate toggle that is off by default.
- [ ] The model calls the Step 1 tools (catalog, inspect, validate, preview). Proposals that fail validation are retried once with the error, then shown as failed rather than silently dropped.
- [ ] Proposals appear as a pending diff over the step list. The user accepts or rejects each step; accepted steps create a normal recipe version and can be restored from **Recipe → Versions**.
- [ ] A local-only setting that disables non-local providers entirely.

Built so far for Step 3: **Refine with AI** inside Draft from scan (`AssistPanel.tsx`, `AssistSettings.tsx`) and `generate --ai` on the CLI. The user reviews the exact text first (provider, local or not, byte count, full text); the server refuses a prompt whose hash differs from the one shown; a refinement that does not validate after one retry is reported and never offered; accepted steps still go through preview and the normal add path. Verified with a Playwright test against a local OpenAI-compatible stand-in. Also built, with no model: **Suggest a fix** for failed runs (`src/backend/diagnose`, `GET /runs/{id}/fix`, `FixSuggestions.tsx`). It explains a failed check or error from the run's record (check type and columns, per-step rows in and out, values emptied per step), reads no cell values, and proposes a step only where one is safe to propose: deduplication before a unique check, and a clearly labelled placeholder fill for a fill-rate check. A proposed step is added before the failed step only on the user's click. Verified end to end: a duplicate-ID statement fails its check, the dedup step is added, and the rerun succeeds. Not built: model-assisted fixes, fixes for input drift and for binding failures beyond guidance, and "Explain this recipe". Also not built: a per-workflow opt-in for sample rows (rows are never sent), and a persistent record of what was sent.

### Step 4 — Evaluation
- [ ] A small fixed task set reusing the `test --cases` format, runnable against any configured provider, so prompt and model changes can be compared. Not part of the default CI run, which must not need a key or network.
- [ ] Compare with scan-only drafts on expected output and reviewer effort. Pin the task and quality threshold in advance. Include a case where a valid, executable filter must retain a row with an unreadable count; losing the row fails even when preview succeeds. See the [simulated authoring walkthrough](WORKFLOW-WALKTHROUGHS.md#round-4--recipe-authors-preview-a-useful-draft-and-spot-a-plausible-bad-one).

**Out of scope:** reusing subscription login tokens inside Refinery; a hosted or proxied Refinery AI service; autonomous apply or run; sending row data by default; assistant-written plugins (Phase 16 stays parked); an MCP server (cheap to add over Step 1 later, only on demand).

**Done when (addition):** with no provider, `generate` drafts a valid recipe from the scan; with a configured provider, a user can refine it into a draft recipe for a sample file from the app or CLI, see it validated and previewed, and accept it as a workflow; no draft is saved or run without that accept.

**Done when:** with a local model configured, a user can ask for suggestions on the sample orders data, see exactly what was sent, preview and accept a valid proposal, and find it in recipe versions; with no provider configured the app is unchanged; no key appears in the database, backup archive or logs (tests); and an invalid or failed proposal never changes the recipe.

## Phase 23 — Operation and expression expansion

**Status: In progress. The classic expression language has been removed** (decision below); SQL is the only expression language. 23.0's spike and measurements are done and 23.1's backend slice is built (typed SQL expressions on `derived` and `filter_rows`, an allow-list checker, validation, catalog and editor selector, with tests). The convergence plan below (SQL primary, classic frozen) is the chosen direction; its Stage 1 is next. Written from a read of the engine, not from usage data: the repository has no record of which operations users miss, so every item below is a hypothesis to confirm against a real workflow before it is built. Not a plugin entry point (Phase 16 stays parked), and it does not displace Phase 10.

### What the code shows today

- **33 operations**, and an expression language that is deliberately tiny: one value or one comparison. The evaluator (`dsl.evalBinary`) already implements `+ - * /` and `&& ||`, but the parser cannot produce them, so they are unreachable.
- **Expressions use text semantics.** `dsl.EvalRow` works on `fmt.Sprint` text, and `duckdb/dsl.go` compiles an expression to SQL only where DuckDB provably gives the same answer. `split`, `parse_date`, `parse_number`, `map`, mixed-type `if` and non-literal regexes fall back to a per-row Go function. That fallback's cost on large files has **not been measured** (the 20M-row benchmark exists; this path has not been run against it).
- **Adding an operation touches at least six places:** `domain/step.go`, `transform.ValidateOperation` and the Go oracle in `transform.go`, the DuckDB SQL, `catalog/catalog.go`, and the UI (`types/index.ts`, `stepText.ts`, `TransformView.tsx`). Contract tests keep the UI union, the catalog and the engine in step, which is good, but each new operation is expensive.
- **A policy tension.** Principle 3 says "SQL everywhere, no Go/SQL parity drift"; Phase 3 required a Go parity test per operation, and the Go engine is kept as the oracle. Every new operation would otherwise need two implementations.
- **The `sql` step already exists** as an escape hatch (one SELECT in an isolated DuckDB with external access off). It can do arithmetic and window functions, but it is opaque: the catalog cannot check it, the UI cannot edit it as a form, and an assistant cannot be told what is safe in it.
- **Gaps seen in the engine:** joins are inner or left only and the key column must have the same name on both sides; aggregates are `count`, `count_distinct`, `sum`, `avg`, `min`, `max`; checks are `unique`, `not_null`, `row_count`; no window or unpivot operations; casts cover five types; no date arithmetic.

### Decisions needed before building

1. **How to get arithmetic and boolean logic.** *Decided: typed SQL mode per step, with SQL as the primary language and the classic language frozen as legacy (option A, below). The spike passed; see 23.0 and the convergence plan.*
   Original reasoning: Recommended: keep the current expressions **frozen** (saved recipes and replays must keep producing the same results) and add a typed expression mode, chosen per step (for example `lang: sql`), that is a restricted DuckDB scalar expression. DuckDB parses and type-checks it against the input's real column types; a function allow-list is enforced by walking the parsed tree. Models already write SQL fluently, which helps the assistant. The alternative, extending the text-semantics language, makes `+` ambiguous (add or concatenate) and keeps the full parity burden. This depends on a spike (Phase 23.0): whether DuckDB's parse tree is available inside the sandbox with extension loading disabled.
2. **The parity policy.** Recommended: new operations are SQL-only, tested with golden fixtures and property invariants instead of a second Go implementation; the existing operations keep their oracle until retired. This changes Phase 3's rule and needs your sign-off.
3. **An admission rule** so scope stays narrow (principle 1). An operation is added only if (a) a workflow in `examples/` or a recorded real case needs it, (b) existing operations cannot do it in two steps without hurting reviewability, and (c) it is deterministic and fits the sandbox.

### Rules that apply to every addition

- **Determinism.** No `random()`, `now()`, `current_date`, `uuid()` or anything else that changes between runs; replay must reproduce a run. Date-relative operations take an explicit as-of date or use the run's recorded start date.
- **Sandbox.** The allow-list excludes anything that reads files, environment or extensions (`read_csv`, `glob`, `getenv`, ...) and anything that can allocate without bound (`generate_series`, huge `repeat` or padding) unless capped.
- **Nulls.** Failed conversions become empty and are counted in the run's emptied-values metrics, as today.
- **Recipes stay `workflow.v1`.** Additions are new operations and an opt-in per-step mode; no existing recipe changes meaning. The engine version is already recorded in run provenance; pin DuckDB and test function behaviour on upgrade.

### Sequence

**23.0 Foundation (about 1–2 weeks).** *Spike done: go. Measured: the old language's Go fallback is about 1.4x the compiled cost at 1M and 5M rows (`TestExpressionFallbackCost`), with no cliff. The registry refactor is deferred: the UI already forces a label per operation through an exhaustive type, so the first additions will go through the existing path and the real touch cost will be measured before refactoring.*
- [ ] One registry entry per operation (metadata, parameters, validation, SQL builder, UI label and form fields), replacing the scattered switches, keeping the existing contract tests.
- [ ] Spike for decision 1: parse and type-check an expression through DuckDB with external access and extension loading disabled, and walk the tree for an allow-list. Go or no-go recorded here.
- [ ] Measure the per-row Go fallback on the 20M-row benchmark and on 1M rows, so the cost of the old language is known.
- [ ] A definition of done for an operation: registry entry, catalog example that validates, golden fixture, property or invariant test, UI form and label, README line.

**23.1 Typed expressions.**
- [ ] `lang: sql` on `derived` and `filter_rows` (or a `compute` step if the spike favours it): arithmetic, `and`/`or`/`not`, `CASE`, `IN`, rounding, string and date functions from a documented allow-list.
- [ ] Validation before the run, against the input's column types, with the step, the column and a "did you mean" for misspelled columns; shown in the editor with live preview.
- [ ] Replay-compatibility test: every recipe under `examples/` runs byte-identical before and after.
- [ ] Adversarial tests for the allow-list, a fuzz target for the tree walker, and the 20M-row benchmark no slower than the old derived step.

**23.2 decision: no new first-class cleaning steps on current evidence.** The admission rule asks for a real workflow that needs a step and cannot do it in two steps. Looking for that evidence:
- **The shipped samples need nothing new.** Each of the four sample recipes is expressible with existing steps and SQL expressions, and the contacts sample does not even clean its phone or company columns, so there is no recorded demand there.
- **The assistant did not hit a capability wall.** The Step 0 generation experiment was rerun on the SQL-first catalog (claude and codex, four samples, one validation retry allowed): all 8 recipes were valid on the first try, none used the `sql` escape hatch, none invented an operation, and 7 of 8 ran on the sample file (the eighth added an `assert` that its own data fails, as before). They used the existing operations plus simple SQL expressions. This is one run per cell with no agreed pass threshold, so it shows nothing is obviously missing, not that quality is good.
- **Most of the planned steps are one expression.** Regex replace, substring, concatenation, padding-free formatting, rounding, date parts and differences, fill from another column, and accent stripping are each a single `derived` step. Instead of building steps, `duckdb.SQLExpressionCookbook` lists 18 such tasks, and a test runs every entry through the real engine and checks its stated result (a deliberately wrong expectation or expression was shown to fail it). The catalog publishes the cookbook, and the editor has an "Insert an example" picker so someone who does not write SQL can start from one.
- **One thing the experiment surfaced:** both models wrote `on_hand <= reorder_point` for the inventory sample. In SQL that silently drops the row whose count is unreadable, which the hand-written recipe keeps on purpose. Neither is wrong; only the hand-written one says what empty means. The expression notes and the cookbook now say to use `coalesce` for that.

What an expression cannot do is a different matter: **operations over sets of rows** (fill down or up, rank or top-N per group, running totals, unpivot, joins other than inner and left, more aggregates). Those belong to 23.3 and stay gated on a real workflow that needs them. Revisit this decision when one appears, or when a form-based step is wanted purely for people who will not write SQL (a discoverability argument, which the example picker only partly answers).

Original 23.2 list, kept for reference (not scheduled):
**23.2 First-class cleaning steps**, each subject to the admission rule:
- Text: regex replace, left/right/substring, pad, concatenate columns, split into columns, strip accents, collapse whitespace (exists in expressions, not as a step).
- Number and date: round, absolute value, clamp, percent; extract a date part, add days or months, difference between dates, reformat.
- Empty values: fill from another column, fill down or up (with an explicit ordering column), remove blank rows.
- Rows: keep the top N per group, keep the row with the largest value, rank.

**23.3 Structure (only on demonstrated need).** Unpivot; right, full, anti and semi joins; joins on differently named keys; more aggregates (median, standard deviation, first, last, string aggregation, count of empties); running totals and lag/lead.

**23.4 More checks.** Value range, regex match, allowed values, values present in a reference input, and a warn-or-fail severity per check.

**23.5 Make the new capability usable by the assistant and the diagnosis.**
- [ ] Compact the catalog the assistant receives (it is about 23 KB for 33 operations and would grow several times over). Send only operations relevant to the profile's issues, or a short index plus detail on request.
- [ ] New issue types in the profiler where a step can follow (numbers with units, mixed phone formats, dates in text) and matching rules in `diagnose`.
- [ ] Re-run the Phase 22 generation experiment against a threshold fixed beforehand. *Rerun once on the SQL-first catalog (results under 23.2); still no threshold was agreed beforehand, so this item stays open.*

### Decision: the classic expression language is removed

The convergence plan below (option A) was overtaken by a decision to remove the classic language outright. What made that cheap and safe now:
- The project has not been released (no public release before Phase 10), so the only saved recipes are the shipped samples and the author's own.
- Classic appeared in five shipped expressions. They were migrated by hand and **verified against the real samples**: all nine sample runs (outputs, exit codes and messages, including the intentional failures) are byte-identical before and after, and a deliberately naive translation was shown to fail that check. The one non-obvious case is the inventory sample, where an unreadable count is empty and the classic comparison treated empty as 0, so that row was kept for someone to check; the SQL version says so explicitly with `coalesce(on_hand, 0)`.

What was removed: the `dsl` package (parser, Go evaluator, function table and their tests), the classic SQL compiler and its Go row-by-row fallback functions in DuckDB, the Go in-memory engine's `derived` and `filter_rows`, the `/expressions/validate` and `/expressions/preview` routes, the classic documentation, the editor's language selector, and the fuzz and mutation targets that pointed at the `dsl` package (the SQL checker is fuzzed instead).

What replaced it:
- `derived` and `filter_rows` take `lang: sql`, which is now a required value. **A step without it fails** with a message that explains the removal and how to rewrite the expression, and is never read as SQL: `lower(trim(email))` is valid in both languages but treats an empty value differently, so a silent reinterpretation would change old results. Validation, preview and run all give the same message, and the editor shows a warning on such a step.
- Old runs cannot be replayed if their stored recipe used classic expressions; replay reports the same message. Acceptable only because nothing outside the author's own data exists yet.

What this dropped from the plan: the verified-migration tool (Stage 3) is **not built**. For five shipped expressions, a translator with a verification corpus would have been scaffolding used once. If recipes with classic expressions turn up that matter, revisit it; the rewrite guidance and the failing message are the interim path.

Mutation testing of the SQL allow-list (`duckdb/sqlexpr.go`) replaced the `dsl` mutation target and is part of `make test-mutation` with a 95% efficacy gate. First run: 83% (39 of 47 killable mutants; 3 uncovered). The 8 survivors were real untested edges: the exact length, node and depth limits, and defence-in-depth checks (a WITH clause, DISTINCT/FILTER/ORDER BY on an allowed function, casts to INTERVAL) that DuckDB's own parser makes unreachable through real SQL, so they now have tests on crafted syntax trees. Now 50 of 50 killed. A passing mutation score does not prove the allow-list complete; it shows its conditions are tested.

### Language convergence (option A): SQL primary, classic frozen, verified migration

**Why.** Two expression languages in one product cost clarity: two ways to write one condition, mixed recipes, and two things to document and for the assistant to learn. They cannot simply be merged, because the classic language's rules differ in meaning, not only in features: values compare as printed text, `<` and `>` parse both sides as numbers, an empty value prints as `<nil>`, and `==` is a text comparison. Changing those would silently change saved recipes and break replay. So the plan is to make the split temporary or harmless, not to pretend it is not there.

**Evidence gathered (a probe on the five classic expressions in `examples/`, now deleted):**
- The SQL the classic compiler already emits is exact by construction and passes the new allow-list for four of five, but it is unreadable (`lower(trim(email))` becomes 143 characters of regular-expression whitespace handling) and `on_hand <= reorder_point` expands to 5,862 characters of number-parsing emulation, over the 4,000-character limit. So the compiler's output is a safety net, not a migration target.
- Faithful translation is genuinely semantic, not mechanical. Example: in the classic language an empty `on_hand` fails to parse as a number and compares as 0, so `on_hand <= 5` is true; in SQL it is NULL, which is not true. A rule-based translator would get that wrong without telling anyone. That is why migration must be **verified against data**, not trusted.
- The new filter rule (an empty result counts as not true: keep drops it, remove keeps it) was chosen to match the classic text-equality behaviour for `status == "test"` style filters, so those translate directly.

**Stages.** Each stage stands alone; stop at any point.

*Stage 1: SQL is the default; classic is legacy (about 3 days). **Done** except the generation experiment re-run, which belongs to 23.5.*
- [x] The editor's language selector defaults to SQL for new derived and filter steps. Classic stays selectable and is labelled "Classic (legacy)". An existing step shows its stored language.
- [x] Recipes written by the app, the generator and the assistant carry an explicit `lang: sql`. An omitted `lang` still means classic, forever: changing that would change old recipes.
- [x] The catalog and the assistant prompt lead with SQL and move classic to a short legacy section. The Step 0 generation experiment is re-run on the new catalog (23.5; **not yet done**).
- [x] `validate` reports an informational note, never an error, for a classic expression: "legacy; see migrate".
- Done when: a new recipe made through any surface uses SQL, and no recipe that already exists changes behaviour (examples replay byte-identical).

*Stage 2: classic is frozen and pinned (about 1 day). **Done**: `dsl/frozen_test.go` pins the function table and the grammar, and the package comment says why.*
- [x] A policy line in the docs: no new classic functions or behaviour.
- [x] A test pinning the classic function list and arities, so a change needs an explicit, reviewed edit. Existing parity tests already pin behaviour.

*Stage 3: verified migration (1–2 weeks). **Not built; superseded by the removal above.***
- [ ] A translator from the classic syntax tree to idiomatic SQL for a conservative subset: string functions, `if` to `CASE`, text equality, `is_blank`, `coalesce`. Anything involving the text-number coercions is flagged "needs review", not translated silently.
- [ ] **Verification, not trust.** For each translated step, run the old and new expression over (a) the user's input files and (b) the existing stress corpus of tricky values (empty, `" 5"`, `"1e3"`, `"abc"`, Unicode spaces) and compare row by row. A step migrates only when every row agrees; otherwise the report shows the differing rows and the step stays classic. The report says plainly that agreement is proven for the data tested, not for all data.
- [ ] `refinery-backend migrate-expressions --recipe FILE --input FILE...` writes a new recipe and a per-step report (migrated, needs review, cannot migrate, with the reason). It never overwrites the original.
- [ ] In the editor, **Migrate to SQL** on a classic step: show the SQL, show how many rows of the current snapshot would differ, and let the user accept. This reuses the preview diff already in the app.
- Done when: the migration of each `examples/` recipe is verified, with every step either migrated with zero differing rows or left classic with a stated reason, and the tests include a case where a naive translation would have been wrong (the empty-value comparison above).

*Stage 4: measure, then decide about removal (after real use). **Done early, by decision: classic was removed.***
- [ ] Count how many classic expressions in `examples/` and in real recipes migrate cleanly. The bar for considering removal is that nearly all do and none in `examples/` remain classic.
- [ ] Removal is a separate decision with two open problems: replay reads the recipe stored with a run, so removing the classic evaluator breaks replay of old runs; and recipes need a version bump. The options are to keep a read-only classic evaluator for replay (which means keeping it), or to declare old runs non-replayable with a clear message. **It is acceptable and possibly right to stop at Stage 2 and keep classic as permanent frozen legacy.**

**Open decisions**
1. Whether migration may emit the unreadable exact-emulation SQL for steps that cannot be translated idiomatically. Recommended: no. Leave those steps classic.
2. Whether removal of classic is a goal at all, or whether "frozen and labelled" is the end state.
3. Whether a recipe-level `expressions: sql` setting (one language per recipe, no mixing) is worth a schema change. Recommended: not now; the per-step marker plus a validator note covers mixing.

**Risks**
- A translation that is equal on tested data but not on all data. Mitigation: the stress corpus, the user's real files, and an honest report; the original recipe is always kept.
- Users who skip the language label and are surprised by SQL null rules. Mitigation: the editor explains them where the expression is typed, and the preview shows the result.
- The assistant keeps producing classic expressions from habit. Mitigation: a regression check on the generated recipes' `lang`.
- The allow-list blocks a function a real migration needs. Mitigation: extend it by review, with a test for each addition; never loosen it to make a migration pass.

**Order of work.** First finish and commit the current slice (a typed-expression browser test still fails and has not been diagnosed), then Stage 1, 2, 3 in that order. Stage 4 waits for real usage.

### Out of scope
Scripting languages, plugins, network lookups, fuzzy matching, machine learning, random sampling, and the parked regression and Monte Carlo steps.

### Risks
- SQL semantics (null propagation, integer versus decimal division, case sensitivity) will surprise users used to the old language. Mitigation: show the typed result of an expression in the editor, and document the differences next to the allow-list.
- A sandbox hole in the expression walker is the highest-impact failure; it gets the heaviest testing and mutation runs.
- Catalog growth can make the assistant worse, not better, if the prompt balloons; 23.5 is part of the phase, not an afterthought.
- DuckDB function behaviour can change between versions; pin it and keep golden fixtures.

**Done when:** a recipe can compute a total as `price * quantity` and filter on `a and b`, with the expression checked against column types before the run; old recipes replay identically; every new operation meets the definition of done above; and the sandbox tests show no non-allow-listed function is reachable.

## Audit shortlist (2026-12)

This code and UX review was run against `42bba3c` plus the uncommitted Phase 10 workflow changes. `go vet`, `go test ./...`, `tsc` and 76 UI tests pass. Items are ranked by user harm × likelihood, then by cost. P0 items are small correctness fixes, so do them first. P1 items affect trust or accessibility, and can run alongside Phase 10. P2 items are polish and maintainability work, and can wait until P0 and P1 are done.

**Status (2026-12-12):** all 14 items were implemented and verified by Go, Rust, Vitest, Playwright and Docker database tests. Round 2 split the four large views and added `recipe-versions.png` to the regeneration spec. The large-data benchmark still needs a run on the Phase 10 release machines.

| # | Pri | Finding (evidence) | Fix, and done when |
|---|---|---|---|
| A1 | P0 | **CI is red.** `gofmt -l` flags `server/headless_test.go` from `42bba3c`, which fails the CI gofmt gate. | Run `gofmt -w`. Optionally add a pre-commit hook. Done when CI on main is green. **Done: formatted; CI gofmt passes.** |
| A2 | P0 | **Orphaned runs never finish.** No startup code reconciles runs left `running` after a crash, kill or `sched.Submit` error. Cancel returns 409 "run is not scheduled", and `RunHistory` polls every 1.8 s indefinitely while any run reports `running`. | At startup, mark `running` or `pending` runs with no live job as interrupted. Fail the run when `Submit` errors, and let Cancel clear an orphan. Done when a killed backend relaunches with that run shown as interrupted and polling stops. **Done: startup marks unfinished runs as failed ("interrupted …"), and a failed `Submit` fails its run. Tested in `run_recovery_test.go`.** |
| A3 | P0 | **MySQL table export is not atomic.** `replaceSQLTable` runs `DROP` and `CREATE` inside a transaction, but MySQL DDL commits implicitly. A failed insert can therefore leave the target dropped or partly written. Inserts are also sent one row at a time. | Load into a temporary table, then rename it into place (`RENAME TABLE` on MySQL; one transaction on Postgres and SQLite). Batch the inserts. Done when a failure injected mid-insert leaves the previous table intact on all three engines. **Done: MySQL loads a staging table and swaps it in with an atomic `RENAME TABLE`; inserts are batched. `make test-db` (Docker Compose) checks MySQL 8.4 and Postgres 17, and CI runs it.** |
| A4 | P0 | **Step edits fail silently.** In `WorkflowView`, remove, reorder, rename and insert-after don't handle promise errors, so a failure shows no message. Insert-after makes two non-atomic calls (add, then reorder), which creates two recipe versions and can leave the step at the end. Remove bypasses the unsaved-edits `guard`. | Route all step mutations through one helper that shows failures as toasts. Accept a `position` when adding a step. Offer *Undo* after a remove, using recipe versions. Done when a forced backend error shows a toast and insert-after creates one version. **Done: step mutations report failures as toasts; Remove offers Undo through recipe versions; `insertAt` makes insert-after one version.** |
| A5 | P1 | **Grid search, filter and sort cover only the loaded page.** They apply to at most one page (100 rows by default). On a large dataset, "no matches" or a sorted top row is misleading, which undermines principle 4. | Run grid search, filter and sort in DuckDB over the whole snapshot through a paged query endpoint. Keep the current behaviour as a fallback, labelled with counts ("3 matches in loaded rows · search all N"). Done when search on a 1M-row snapshot reports a dataset-wide count. **Done: `POST /datasets/{id}/query` searches, filters and sorts the whole snapshot. A test checks that it keeps the same rows as "Make this a step". At 20M rows: numeric filter or sort under 1 s, free-text search about 2 s, later pages immediate.** |
| A6 | P1 | **Large-data limits are untested.** The main engine is fixed at `memory_limit=256MB`, `threads=2` and `max_temp_directory_size=1GB`. The repository has no benchmarks, and the README states no supported size. A multi-GB sort or join can fail when it runs out of spill space. | Derive limits from available RAM and disk, and allow overrides in config. Add a benchmark fixture for 1–5 GB of CSV, with import, sort, join and export timings. Publish the supported size range. This absorbs the "Explain slow or storage-heavy runs" idea below. Done when the benchmark runs in CI or on a release machine and the README states the limits. **Done: the budget comes from host RAM, CPUs and disk, with `REFINERY_DUCKDB_*` overrides, and is logged at startup. `make bench-large`: a 1.3 GB CSV runs in about 35 s, where the old limits ran out of memory. Limits are documented in the README.** |
| A7 | P1 | **Charts bypass the theme and design tokens.** `ChartView` and `ColumnInspector` hard-code about 50 dark-palette hex colours, so tooltips stay dark in the light theme. Chart axes use 8–10 px ticks and `#6b7280` fills, and `StepStack` has an 8 px badge. These break the Phase 7 rules (11 px minimum, AA contrast), and `designTokens.test.ts` checks only class names. | Read chart colours from CSS variables through a small `useChartTheme` hook. Extend the token test to cover inline styles and Recharts props. Done when both themes pass a contrast check and no `text-[8px]` remains. **Done: `useChartTheme` reads chart colours from theme tokens; the 8 px badge is gone; the token test now covers font sizes and hex colours.** |
| A8 | P1 | **There are keyboard gaps and no accessibility lint.** The home drop zone, the main entry point, is a clickable `div` with no role, tab stop or Enter handler, and the copy never says "or click to browse". Five other clickable `div`/`span`/`td` elements have no role. `npm run lint` runs only `tsc`, so the existing `eslint-disable react-hooks/...` comments refer to a linter that doesn't run. | Add ESLint with `react-hooks` and `jsx-a11y` to CI. Make the drop zone a labelled button. Done when lint is clean and every primary action works by keyboard. **Done: ESLint (`react-hooks`, `jsx-a11y`) runs in `npm run lint` with no findings; the drop zone is a keyboard-operable button.** |
| A9 | P1 | **Restore can leave a half-written directory.** A failed restore leaves a partly populated data directory, and a retry then fails because the directory isn't empty. Archives are never checked against the snapshots the database references, and the `backup` package has no unit tests. | Restore into a temporary sibling directory and rename it into place on success. Add `restore --verify`. Add tests for truncated, corrupt and mismatched archives. Done when an interrupted restore leaves the destination empty and can be retried. **Done: restore stages, verifies, then moves into place; `restore --verify` added; `backup` has unit tests.** |
| A10 | P2 | **The layout breaks at common widths when an inspector is open.** The toolbar crumb truncates ("Result of all st…"), the pager wraps to three lines, the *Compact rows* toggle disappears, input selects clip ("39 rov"), and the search placeholder is cut off (see `docs/screenshots/automation.png`). | Set minimum widths, collapse secondary controls to icons, and widen the input selects. Done when the 1280×800 and 1440×900 layouts, with and without an inspector, need no truncation for core controls. **Done: container queries size the toolbar, crumb row and pager; toasts are opaque and sit above the run bar; icon-only actions keep accessible names. `e2e/layout.spec.ts` checks both sizes.** |
| A11 | P2 | **Errors lose their structure.** The Rust proxy drops the HTTP status, and a non-JSON error body becomes "failed to parse backend response". About 60 call sites build their own message with `err instanceof Error`, and several polls end in `.catch(() => {})`. | Return `{status, code, message}` from `invoke_backend` and add one `toMessage` helper. After repeated poll failures, show a quiet stale-data hint. Reuse a single `reqwest::Client`. Done when a 409 "storage busy" error can be told apart from a 500 in the UI. **Done: the proxy returns `{status, message}`; the UI throws `ApiError` and uses one `errorMessage` helper (50 call sites); the client is reused; the Runs panel flags stale polling.** |
| A12 | P2 | **UI tests are thin.** The UI has about 850 test lines against 14.5k source lines, with no tests for `TransformView` (1.4k lines), `GridView`, `WorkflowView` or `ChartView`. No browser end-to-end test runs in CI, and the Phase 7 "Done when" flow was checked by hand. | Add a Playwright smoke test against Vite and the real backend: open the sample, step through it, run January then February, review drift and copy the headless command. Split `TransformView` by operation family when next editing it (principle 5). Done when the smoke test runs in CI. **Done: Playwright smoke tests (walkthrough, layout, light charts, release CSP) run against the real backend in CI. `TransformView` was not split; see the follow-ups.** |
| A13 | P2 | **Documentation has drifted.** The README roadmap table stops at Phase 16, and its `#ideas-for-consideration` and `#phase-16--plugin-architecture` anchors are dead. The home screenshot predates the reconciliation sample. Sample cards show lowercase names ("contact list cleanup"). The drop-zone copy omits TSV and database import. | Update the README table and anchors, retake the screenshots, and give samples display titles. Done when a link check passes. **Done: README table and anchors fixed (links check clean); gallery and workflow screenshots retaken; sample titles capitalised; drop zone mentions TSV and database import.** |
| A14 | P2 → Phase 10 | **The production CSP is loose.** It allows `script-src 'unsafe-inline' http://localhost:*` and `connect-src` to any loopback port. | Move the dev allowances to `devCsp` and drop `unsafe-inline` from the release build. Track this under the Phase 10 release checklist. **Done: release CSP has no inline or remote scripts (`devCsp` keeps the dev allowances); `e2e/csp.spec.ts` runs the built UI under it.** |

## Audit round 2

Reviewed the uncommitted round-one changes, then traced the workbench, import/run, export and restore paths. The Linux Playwright harness covers the real backend, the built bundle under release CSP, and keyboard flows in light at 1280×800 and dark at 1440×900. The Tauri bridge is simulated; packaged WebViews, native dialogs and OS notifications were not exercised. The resource probes cross-build for macOS (arm64/amd64) and Windows (amd64), but runtime verification was Linux only. The lockfile matches both manifests, pins `esbuild`, and has no changes to declared runtime dependency ranges; it was not regenerated.

| ID | Pri | Finding (evidence) | Fix and done when | Status |
|---|---|---|---|---|
| A15 | P1 | **Grid pages could show the wrong matches.** `grid_query.go` formatted argument lists with `%v`, so distinct pairs of values containing spaces could share a cache key. Internal row names could collide with user columns, including case variants. | Encode argument boundaries and choose a distinct row-position alias. Done when successive selections get separate match sets and user columns survive a filtered scan. | **Done** — DuckDB query tests. The match cache remains serialized and assumes immutable snapshot paths. |
| A16 | P1 | **Backup verification could ignore a damaged gzip footer.** Tar ends before the gzip reader necessarily validates its checksum. | Read the gzip stream through EOF after the tar marker. Done when corrupt and missing footers fail verification without publishing files. | **Done** — backup tests. |
| A17 | P1 | **Undo could roll back unrelated edits.** The remove toast restored a whole recipe version without checking what had changed since, and a failed save in the navigation prompt could go unreported. | Check the expected recipe version inside the restore transaction; refuse Undo for dirty drafts and report edit errors. Done when a stale restore returns 409 without adding a version and keyboard Undo restores an immediately removed step. | **Done** — Go and Playwright coverage. |
| A18 | P1 | **Narrow editor preview and missing accessible names.** With Automate open at 1280×800 the fixed editor width left the preview mostly clipped; parameter captions were not associated with controls. Profile search/sort state and automation time/chooser names also needed work. | Stack editor and preview at narrow container widths, associate form labels and expose toggle states. Done when browser keyboard tests can preview/save, find a profile column and select a schedule in both themes, and the preview stays reachable with an inspector open. | **Done** — Playwright keyboard and layout checks. |
| A19 | P1 | **Grid controls gave misleading results.** The final partial page could repeat rows; reopening a restricted popup could clear its value filter on Apply; rare page values displayed `1` regardless of their actual count. A failed fetch could also show an empty result message. | Align the last-page offset, preserve unchanged selections, distinguish page counts from whole-snapshot counts, and separate error from empty states. Done when tests cover those cases and Escape returns to the filter trigger. | **Done** — Vitest and Playwright. |
| A20 | P2 | **Limits and export edge cases.** `ParseByteSize` could overflow before clamping, and DuckDB received decimal MB even though the budget was in binary units. MySQL staging names could cut a multibyte character. | Check multiplication, use byte units, and truncate staging names by character. Done when Go checks the effective memory setting and the Docker MySQL test replaces a table with a long multibyte name. | **Done** — Go and Docker tests. |
| A21 | P2 | **Restore validation was not crash-atomic publication.** A kill between moving `datasets/` and `refinery.db` could leave a destination that refused a retry. | A publishing marker blocks backend startup and allows a retry to roll back under the writer lock. The database is moved after the snapshots; an interruption after commit does not roll back completed data. `--verify` is unchanged. | **Done** — covered by simulated process interruption, not a power-loss test. |
| A22 | P2 | **Desktop and scale coverage remains Linux-first.** Chromium exercises the release policy, not the installed platform WebViews. The memory probe uses host RAM, not a container or process limit; the benchmark covers one recipe and machine. | Run Phase 10 packaged smoke tests and the benchmark on release machines; set explicit budgets in constrained deployments. Done when the native run, restore, theme and automation flows and resource measurements are recorded. | **Deferred** — Linux benchmark measured a 1.29 GB/20M-row run in 34.1 s; first grid page 0.86–2.17 s. |

Also checked: startup reconciliation under the single-writer lease; transactional `insertAt`; MySQL staging and PostgreSQL rollback; structured Rust proxy responses and release/dev CSP separation. Deliberately left `planGridQuery`'s broader structure intact. The grid value list is a shortlist, not a distinct-values scan; follow-up parity cases include a string equal to the blank sentinel, typed text representations and numeric edge cases. Native keyboard/assistive-technology coverage and crash cleanup for interrupted MySQL staging writes remain follow-ups.

## Technical debt round (2026-12)

Baseline at `cf62d8c`. Measured with `go vet`, staticcheck, `deadcode`, gocyclo/gocognit, dupl, clippy (default and pedantic), ESLint complexity and knip, then reviewed by hand. Go coverage is measured across packages (`-coverpkg=./src/...`).

| Measure | Before | After |
|---|---|---|
| staticcheck findings | 5 (one was a test assertion bug, SA4000) | 3 (ST1005 on user-facing copy, left as is) |
| Unreachable Go functions, tests included (`deadcode -test`) | 14 | 0 |
| Go non-test lines | 17,472 | 17,229 |
| Functions over cyclomatic 15 / cognitive 20 | 36 / 40 | 34 / 38 (`executeRunWithOptions` 31 → 5, `exportSnapshot` 33 → 17, `runCommand` 27 → 16) |
| Go tests, cross-package statement coverage | 648, 77.7% | 681, 80.0% |
| UI unit tests | 90 | 126 |
| Unused UI dependencies | 1 (`@tauri-apps/plugin-shell`) | 0 |

| ID | Finding (evidence) | Change | Status |
|---|---|---|---|
| D1 | **Go tooling scanned `node_modules`.** `go vet ./...` and `go test ./...` built a Go package that ships inside the `flatted` npm package. | `ignore ./node_modules` in `go.mod`. | **Done** |
| D2 | **Dead code.** There was a non-parity `dsl.ToSQL` with its own SQL templates, unused DuckDB table-name helpers, `ImportParquet`, `CreateTableAs`, `ColumnTransformSQL`, `TableExists`, `ProfileColumnSQL`, `Server.Start` and `GetProjectByDirectory`. Several DuckDB helpers quoted identifiers with Go's `%q`. | Removed. All identifiers now go through `quoteIdent`. | **Done** |
| D3 | **DuckDB views were registered for every dataset but never read.** Imports and restores kept one view per dataset in `csvTables`. Only cache eviction dropped them; every query reads the Parquet snapshot directly. | Views now exist only while an import or restore needs them. The `csvTables` map and its mutex are gone, along with a row-count cache that only tests used. Test: `TestImportAndRestoreLeaveNoEngineViews`. | **Done** |
| D4 | **A degraded mode without DuckDB.** If the engine failed to open, the backend started anyway ("large-file support disabled"). Every data path then failed with misleading "no snapshot" errors, and runs dereferenced a nil engine. | `server.New` now returns an error, and the backend exits with it. 14 `duckDB` nil checks and 6 test-only `store == nil` checks were removed. | **Done** |
| D5 | **Storage failures were reported as 404 with raw error text.** Seventeen handlers mapped every lookup error to 404 with `err.Error()`. | Added `store.ErrNotFound`, wrapped by all lookups, and one `writeLookupError` helper: 404 for missing records, generic 500 otherwise. Test: `TestLookupErrorsSeparateMissingFromFailure`. | **Done** |
| D6 | **Run outcome handling was repeated about 20 times.** Each step of `executeRunWithOptions` chose between fail and cancel on its own. The input dataset was persisted twice, and a check failure was recorded as `dataset execution failed: duckdb: snapshot parquet: Invalid Input Error: check failed: …`. | One place now records the outcome: cancelled (cancel or time budget) or failed. `runStep` names the step and records a check as `step "X": check failed: …`. Tests: `TestRunOutcomesAreRecorded`, `TestCancelledRunIsRecordedAsCancelled`. | **Done** |
| D7 | **The DSL parser misread numbers.** `fmt.Sscanf` read `1.2.3` as `1.2` and `-` as `0`, with no error. | `strconv.ParseFloat` now rejects these. Parser and validator table tests, plus a fuzz test (parse, validate, evaluate never panic). | **Done** |
| D8 | **UI and engine operation lists had drifted.** The TypeScript `TransformOp` union lacked `apply_corrections`, so the step list showed "apply corrections". | Added the op, its label and its summary. A Go test compares the TS union with the `domain` constants. An invariant test checks that every op summarises malformed configs. | **Done** |
| D9 | **Speculative live-step UI.** `useRunStream` and `StepStack` handled `node.state.changed`, which the backend never publishes. `EventTypes` listed five other events that nothing sends or reads. | Removed. The hook keeps the run log and row count, which are live, through a tested `applyRunEvent`. | **Done** |
| D10 | **Thin tests on critical paths.** The importer had 2% direct coverage, the DSL parser and GC retention had none, export target guards were untested, and CLI exit codes 2 and 64 were untested. | Added table tests for importer formats and errors, `retainedDatasets` (extracted from `buildCleanupPlan`), export guards (snapshot directory, sibling prefix, formats, temp files), and CLI exit codes. | **Done** |
| D11 | Smaller items: a test asserted `!rows.Next() \|\| !rows.Next()`; the desktop lock was held through an unread global; transform and materialize error mapping was duplicated; `main.runCommand` was long. | Rewrote the test loop; replaced the global with `runtime.KeepAlive`; added `stepError`; extracted `runExitCode`, `writeRunReport` and `printDrift`. | **Done** |

**Follow-up 1 — Done:** DuckDB snapshot execution converts failed assertions to `CheckError`; run and automation handling no longer classify errors by message text. Assertion failures retain their step-scoped message and row diagnostics, and check failures still exit 3 in the CLI. A regression test distinguishes an invalid column name containing `check failed:` from an actual check violation.

**Follow-up 2 — Done:** A headless recipe without an explicit primary schema now reuses its first captured contract for the same recipe and input key. A regression test covers a renamed required column returning exit 2 on a later run. Explicit recipe columns still take precedence.

**Follow-up 3 — Done (A21):** Restore retries roll back interrupted staging or publication under the writer lock, without touching committed restores. Tests simulate interruption during staging, before publication, after each of the two moves, and after commit.

**Follow-up 4 — Done for this round:** Extracted the grid pager, profile column cards and workflow input chooser without changing their controls. By ESLint's nonblank/noncomment line count and complexity, `GridView` went from 543/88 to 469/76, `ProfileView` from 401/34 to 326/33 and `WorkflowView` from 577/53 to 547/53. No size target was imposed on the remaining views.

**Remaining debt:**
- Keep splitting large view components only at cohesive seams, with Playwright as the safety net.
- `transform.Apply` and `profiler` keep a second, in-memory engine. It exists only as the parity oracle for the DuckDB SQL (Phase 3) and is worth keeping while the SQL forms change.
- A22 (release-machine coverage) still needs packaged macOS and Windows builds and release hardware.

## Technical debt round 2 (2026-12)

Baseline at `1645c96`, measured with `govulncheck`, staticcheck, `deadcode -test`, gocyclo/gocognit, jscpd (duplication), knip, clippy, `go mod tidy -diff`, `npm audit`, `go test -race` and Go cross-package coverage.

| Measure | Before | After |
|---|---|---|
| `govulncheck` reachable vulnerabilities | 58 (Go 1.25.0 standard library, excelize 2.8.1, x/net, compress, mapstructure) | 0 (Go 1.26.12, excelize 2.11.1 pre-release, x/net 0.64.0) |
| `go mod tidy` drift | `x/text` listed as indirect | none |
| Unused UI exports (knip) | 10 functions, plus one 121-line component (`DiffView`) that nothing imported | 0 |
| Duplicated code (jscpd, 33k lines) | 3 clones, 49 lines | 1 clone (14 lines in `store.go`) |
| Functions over cognitive 20 | 39 | 37 (`materialize` 59 → 29; `summarizeColumn`, `StreamRows` split into steps) |
| staticcheck, `deadcode -test`, clippy, `npm audit`, race detector | 3 (copy text), 0, 0, 0, clean | unchanged |
| Cross-package Go coverage | 80.0% | 80.6% |

Changes:
- **Toolchain and dependencies:** Go 1.26.12 (the fixes for x/net and most of the standard library need 1.26), and updated excelize, compress, mapstructure and x/text. `x/net` 0.64.0 was the first fixed release.
- **Duplication:** identifier quoting shared by the importer and exporter now lives in `sqlident`. Recipe parsing and validation is one `parseRecipe` for the desktop import and the headless runner.
- **Error handling:** a failure to persist a failed or cancelled run was silently dropped in six places. It is now logged (`recordFailure`, `cancelRun`). Every response carries `X-Content-Type-Options: nosniff`.
- **Bug found while adding tests:** CSV and XLSX exports of JSON columns wrote Go map formatting (`map[k:1]`). Objects and arrays are now written as JSON text. Regression tests cover CSV and XLSX.
- **Complexity at cohesive seams:** `previewPrefix` and `previewReferences` out of `materialize`; `countFormats`, `addLengthStats` and `addNumberStats` out of `summarizeColumn` (output pinned by a golden test generated from the old code); row sinks out of `StreamRows`; `canPreviewForm` and `stepConfigFromSpec` out of `TransformView`, with unit tests. The Playwright suite passes (8 of 10, 2 skipped by design).

Follow-ups completed after the first pass:
- CI and `make vuln` now run `govulncheck` and `npm audit` (high and above), and CI checkouts no longer persist credentials.
- A server-level regression test covers JSON-column exports. It fails when the fix is removed.
- In-range npm and Cargo updates, then the major upgrades vite 8.4, vitest 5, React 19, recharts 3, `@tanstack/react-table` 9, zustand 5, TypeScript 6 and `eslint-plugin-react-hooks` 7 (classic rules only), and the Go direct dependencies (excelize is now a tagged release), each gated by lint, unit tests, build and the Playwright suite.
- `WorkflowView` lost its run orchestration (`useWorkflowRun`, with `remapBinding` unit-tested) and three presentational pieces: 665 → 518 lines, `executeRun` out of the component.

Remaining, deliberately left:
- The largest functions are dispatch switches (`applyOp`, `transformSQL`, `evalCall`, `cellSQL`). Splitting a switch to lower its score would hide the op table, so they stay as they are.
- `GridView` (complexity 76) and `TransformView` (about 50) are still large components, mostly JSX conditionals around hooks that earlier rounds already extracted. Split them only along seams that have Playwright coverage.
- `transform.Apply` and `profiler` remain the parity oracle for DuckDB (Phase 3), kept while the SQL forms change.
- Dependencies deliberately held back, each with its reason:
  - **Tailwind 4:** it raises the minimum browser (Safari 16.4, Chrome 111), while the build targets ES2020 for older system webviews that are not yet verified on macOS and Windows, and the CSS-variable colour system would need rewriting for no gain. Revisit with the A22 platform checks.
  - **`@types/node` 26:** held at 22 to match the Node version CI and the docs support.
- A22 (release-machine coverage) still needs macOS and Windows hardware.

## Technical debt round 3 (2026-12)

Baseline at `9e6823d` with the same tools as round 2, plus an import-graph review, shuffled and repeated test runs, a docs link and path check, and a manual review of the scheduler, event hub, schema migrations and Rust supervisor. Package imports are acyclic with `domain` at the base; shuffled and `-race` runs found no order dependence or races; docs had no broken links. Most of the code needed no change, so this round is small.

| Measure | Before | After |
|---|---|---|
| staticcheck | 3 findings (copy text), not run in CI | 0 with ST1005 configured off in `staticcheck.conf`; runs in `make lint` and CI |
| Contract tests between Go and UI | operation names only | operation names plus every UI interface field against the Go struct that serves it |
| Persist-then-cache pairs in `server` | 9 hand-paired call sites | 1 (`persistDataset` saves and caches) |
| Other measures (govulncheck, deadcode, cyclomatic/cognitive counts, coverage 80.5%) | | unchanged |

Changes:
- **Scheduler:** job IDs without a run ID came from `time.Now().UnixNano()`, which coarse clocks (Windows) can repeat; they now use a counter, with a test. Finished-job cleanup uses a timer instead of one sleeping goroutine per job.
- **Schema version:** the migration stamp is built from `SchemaVersion` instead of a second literal that had to be bumped in step.
- **Contract test:** `TestUITypesMatchDomainStructs` fails when the UI declares a field the backend never sends, the usual way a renamed Go field breaks the desktop silently. It was shown to fail on an invented field. Fields only the wrapper type `AutomationStatus` serves are listed explicitly.
- **README:** the project structure listed removed or missing parts (a Diff view, and no `sqlident`, `datalock`, `sysinfo`, hooks or `testcmd.go`); it is current again.

Reviewed and left as is: user-facing 4xx messages that return `err.Error()` (all are meaningful sentences, and 5xx responses use a generic message), `context.Background()` in deferred cleanup (deliberate: cleanup must outlive a cancelled request), the four `exhaustive-deps` suppressions, and the Rust supervisor (bounded restarts, stdin-owned child, tested handshake).

## Reviewed backlog (not scheduled)

| Idea | Disposition and revisit trigger |
|---|---|
| **More starter recipes** | The bank reconciliation pack shipped in Phase 17. Add more packs only for a workflow that the current gallery and presets do not already teach. |
| **Bulk corrections** | Phase 18 shipped one-key, one-field corrections. Revisit bulk fields only if chaining separate steps is a demonstrated burden. Interactive source editing remains out of scope. |
| **More import/export adapters** | Phase 19 deferred JSON Lines import pending a representative producer and fixture. Keep JSON Lines export for a named downstream consumer with round-trip requirements; keep spreadsheet service import for a specific read-only workflow with a credential, pagination and retry policy. |
| **Chain recipes** | Research, not implementation. First document two recurring jobs where named inputs plus the existing CLI are insufficient. Reproduce one as a two-stage CLI wrapper with pinned recipes; evaluate lineage, stop-on-failure, resume and retention before proposing a native scheduler feature. No branching or loops. |
| **Export modes** | Defer append and keyed merge. Require a concrete target and a transaction/idempotency design that handles lost acknowledgement after commit, duplicate attempts and partial failure. File-output collision protection does not establish safety for database writes. |
| **Advanced analysis steps** | Park both regression and Monte Carlo: weaker fit than cleanup and more method/validation work. If a recurring user needs it, prototype regression on known fixtures first; keep seeded simulation a separate proposal. |
| **Executable plugins (Phase 16)** | Keep the design constraints but park implementation behind the Phase 16 gate. Prefer built-in capabilities while interfaces and demand are unproven. |

## New ideas to explore

Unscheduled backlog candidates. Each needs a small experiment before it becomes a phase.

| Idea | Small experiment and success signal |
|---|---|
| **Recipe regression fixtures** | Shipped as Phase 21. Extend only on the revisit triggers listed there. |
| **Explain slow or storage-heavy runs** | On representative large files, capture step timings, cache hits and snapshot sizes without row data. Proceed only if this identifies which step to change in a repeatable case that current metrics do not explain. |
| **Compare two output snapshots by key** | Use existing SQL on two retained outputs to prototype added, removed and changed counts with bounded examples. Require unique keys and explain inconclusive matches; pursue a UI only if this answers a question the current schema/drift comparison cannot. |
| **Headless input preflight** | Document and test the existing `validate` / `test --cases` / `preview` path first. Only prototype a bind-only check if transform cost or readiness ambiguity remains a demonstrated blocker. See the [ranked shortlist](#ranked-shortlist). |
| **Exception handoff** | Trial a restricted reconciliation export using existing tools before adding UI. Retain only approved keys and reason columns; the receiver must identify the known exceptions without the full ledger or snapshot row positions. See the [ranked shortlist](#ranked-shortlist). |
| **Quality trends across runs** | Sketch a view of row counts, check outcomes and emptied-value counts across a few saved runs. Mark recipe or contract changes and missing observations so a user can distinguish a real deterioration from an incomparable run. Start with existing metrics. |
| **Deep backup verification** | Prototype opt-in Parquet read checks and try them on a valid archive and a repacked archive containing an unreadable snapshot. Keep fast `--verify` unchanged; measure the time and disk cost before choosing how to expose the deeper check. |
| **Expand property-based and mutation testing** | First expansion done: grid filter modules, generated DuckDB/Go transform parity and DSL mutation ([results](GENERATIVE-TESTING-PLAN.md#expansion-round-grid-filters-transform-parity-dsl-mutation)). DSL function coverage and parity for sort, filter and derived steps are done. Authoring now rejects the ignored `split` index, `regex_extract` group and `parse_date` format arguments; implement them in both engines only on demand. Join, union and aggregate now have generated reference-model tests. Next: pivoted aggregates and multi-key joins. |
| **oxlint replaced ESLint; oxfmt kept out** | Done for oxlint (UI lint is now `tsc` 7 plus oxlint, 0.9 s instead of 7.6 s; 180 fewer lockfile packages; the four suppressed hook cases and the two accessibility suppressions were re-checked and agree; suppressions use `oxlint-disable`). Investigation notes, 2026-12 (oxlint 1.97, oxfmt 0.82, measured on `src/ui`). **oxlint:** `@oxlint/migrate` converts the ESLint config; on a probe file with `any`, a missing hook dependency, a conditional hook, a click handler without a key handler, an `img` without `alt` and a dead anchor, ESLint and oxlint report the same 7 findings, and both are clean on the real code. Lint takes 0.05 s instead of 2.4 s. Dropping ESLint, typescript-eslint and the two plugins removes 180 of 638 lockfile packages and lifts the two dependency holds (ESLint 10, TypeScript 7), because TypeScript 7 type-checks the whole UI cleanly in 0.5 s instead of 4.5 s. Costs: oxlint's hooks rules are its own implementation, and its type-aware mode is not used here. A spike branch should confirm `react/exhaustive-deps` agrees on the four suppressed cases. **oxfmt:** not recommended yet. The repo has no formatter and hand-formats compactly; oxfmt (0.x) would rewrite 121 of 156 UI files (about 8,000 changed lines), and it moves one `eslint-disable` directive off its line. The formatted code type-checks and passes all 159 tests, so adopt it only if a formatter is wanted, as a single commit listed in `.git-blame-ignore-revs`. |
| **Distinguish blanks from literal grid filter values** | Shipped as Phase 20. |
