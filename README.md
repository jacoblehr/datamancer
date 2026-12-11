# Refinery

> *Clean messy data once. Replay it forever.*

Refinery is a **local-first data workbench** for messy, recurring data workflows.
Import CSV/XLSX/JSON/Parquet or database tables, profile and clean them step-by-step, save those steps as a **Workflow**, then rerun it on next month's export in seconds.

> Workflows are ordered lists of saved steps. Imports become immutable Parquet
> snapshots; DuckDB runs transforms, profiles and exports against them. The runner
> checks each input's schema and reports drift on rerun. Memory and spill settings
> are cooperative limits, not an OS-level memory cap. See the [roadmap](docs/ROADMAP.md).

---

## Try it

Open **Refinery → Open sample** to try the guided [monthly orders workflow](examples/sample-orders/README.md).
The sample comes with a 12-step cleanup, a price list to join, and next month's export. The home screen also offers
[contact list cleanup](examples/sample-contacts/README.md) and a [stock reorder report](examples/sample-inventory/README.md).

![Refinery home screen with the three built-in sample projects](docs/screenshots/sample-gallery.png)

Run the orders workflow, then switch to **Result** to see its output. The first export goes from 39 rows to 30.
Use **Runs** to compare it with the next month's run or save a self-contained HTML report. In **Recipe → Versions**,
compare an earlier YAML recipe with the current one or restore it as a new version.

![Monthly orders workflow with all 12 steps applied and the 30-row result](docs/screenshots/workflow.png)

[Screenshot: YAML version comparison and restore](docs/screenshots/recipe-versions.png)

## Automate recurring runs

In a workflow, open **Automate** and choose an inbox folder and filename pattern, such as `orders-*.csv`. Run when
new files arrive, or check the folder on a schedule using a preset or a five-field cron expression in local time.
Existing files are skipped when you set up the inbox; use **Run now** to pick up waiting files or retry the newest one.
Automations use the workflow's selected reference datasets. Optionally write CSV, XLSX or Parquet to a separate
output directory, with `{input}` or `{yyyy-mm}` in the filename. Review failures and drift under **Recent activity**.

![Automate inspector with a saved daily inbox schedule and a Run now button](docs/screenshots/automation.png)

The desktop checks while the app is open. To use those same settings without a window, close the app and run
`refinery-backend automate` against its data directory (`REFINERY_DATA_DIR`, default `~/.refinery`). Do not point the
app and worker at the same directory at the same time. For an independently managed job, export a recipe and run
it from your OS scheduler or CI.

## Headless runs

A `workflow.v2` YAML recipe runs without the desktop app, using the same engine and column-matching rules:

```bash
refinery-backend run --recipe examples/monthly-customers.recipe.yaml \
  --input examples/monthly-customers-next.csv --out clean.csv --fail-on-drift
```

It keeps its own data directory (`~/.refinery-cli`, or `--data-dir`) so contracts, drift baselines and the step cache persist between runs. Supply the primary file as `--input FILE` and each named reference as `--input NAME=FILE`, for example `--input prices=prices.csv`.

For a database destination, use `--target-file target.json` instead of `--out`. For example,
`{"type":"sqlite","filePath":"clean.db","table":"customers"}` creates or replaces the `customers` table.
Use `type: "postgres"` or `"mysql"` with a `dsn` and `table` for a server database; keep files containing credentials private.
`--report run-{yyyy-mm-dd}.html` writes a run report, including for rejected runs.

Exit codes: `0` success, `1` failure, `2` needs a column mapping decision, `3` rejected by a data check or by
`--fail-on-drift`, `64` invalid CLI arguments. Exit `3` leaves the destination and previous baseline untouched.
Drift is advisory without `--fail-on-drift`. In **Contract**, set an emptied-values limit (`max_emptied` on a recipe
column) to fail when the run reports more newly emptied values than allowed. This uses per-step net null increases,
not a count of distinct rows affected.

Back up and restore: the app's sidebar writes a backup archive; `refinery-backend restore <archive>` restores it into an empty data directory (`REFINERY_DATA_DIR`, default `~/.refinery`) while the app is closed.

## Architecture

```
src/
  ui/          TypeScript + React (Tauri frontend)
  backend/     Go — business logic, file I/O, ordered step execution
src-tauri/     Tauri (Rust) — OS shell, IPC bridge, native windows
```

> **Note:** Tauri requires its Rust crate at `src-tauri/` (CLI convention).  
> Architecture docs refer to this layer as `src/tauri/`.

### IPC flow

```
React UI  ──invoke()──▶  Tauri command  ──HTTP──▶  Go sidecar (localhost)
```

The Go backend starts on a random port and writes `PORT=<n>` to stdout.  
The Tauri Rust shell reads this, stores the port, and proxies all `invoke()` calls.

---

## Quick Start

### Prerequisites

| Tool | Version |
|------|---------|
| Node.js | 20.19+ or 22.12+ (Vite 8 requirement) |
| Go | ≥ 1.25 |
| Rust | stable (via `rustup`) |
| Tauri CLI | `npm install` installs it |

### Install dependencies

```bash
npm install          # JS / Tauri CLI
go mod download      # Go deps
```

### Dev mode

```bash
npm run dev          # Rebuilds the Go sidecar, then starts Tauri + UI hot-reload
```

### Run tests

```bash
go test ./...        # Go unit tests
npm test             # Frontend tests (Vitest)
```

### Production build

```bash
npm run build        # Rebuilds the Go sidecar, then bundles the Tauri app
```

Linux produces a `.deb`. The [native bundle workflow](.github/workflows/desktop-bundles.yml) is configured for
macOS ARM64 DMG and Windows x64 NSIS candidates; see [release checks](docs/RELEASE-CHECKS.md) for build requirements.
These candidates are not signed production releases and do not auto-update.

---

## Project Structure

```
src/
  backend/
    domain/      Core types: Dataset, Workflow, Step, Run, Binding, Issue, Artifact
    profiler/    Auto-profiling + issue detection
    importer/    File and database importers
    transform/   Column and row transforms
    binding/     Schema matching, approval validation, canonical column mappings
    workflow/    Deterministic saved-step plan compilation
    exporter/    File and database exporters
    store/       SQLite metadata store
    scheduler/   Concurrent job queue with priority classes
    dsl/         Expression language for derived columns
    recipe/      YAML workflow recipe serialisation
    server/      HTTP IPC server
    events/      WebSocket event hub
    duckdb/      DuckDB SQL engine integration
    main.go      Sidecar entry point
  ui/
    src/
      api/       IPC wrappers (one file per backend domain)
      store/     Zustand state stores
      components/  Shared UI components
      views/     Full-page views (Home, Project, Workflow, Profile, Chart, Diff, …)
      types/     Shared TypeScript types
src-tauri/
  src/
    main.rs      Tauri entry point
    lib.rs       App setup + plugin registration
    commands.rs  invoke_backend Tauri command
    sidecar.rs   Go sidecar lifecycle management
```

---

## Data Model

| Term | Meaning |
|------|---------|
| **Dataset** | Immutable snapshot of tabular data |
| **Step** | A single transformation (filter, rename, parse, …) |
| **Workflow** | Ordered steps and their input contracts |
| **Run** | One execution of a Workflow against its bound inputs |
| **Schema Binding** | Mapping that reconciles a new file's columns to a saved Workflow's schema |
| **Issue** | Auto-detected data quality problem with a suggested fix |
| **Artifact** | A result attached to a run, such as its output dataset |
| **Recipe** | YAML serialisation of a Workflow for sharing or version control |

---

## Features

### Import & Export

- **File formats:** CSV, XLSX/XLS, JSON, Parquet
- **Database sources:** SQLite, MySQL, Postgres (table name or raw query)
- **Export targets:** CSV, XLSX, Parquet, SQLite, MySQL, Postgres

Structured source specs are supported alongside plain file paths:

```json
{
  "source": {
    "type": "postgres",
    "dsn": "postgres://user:pass@localhost:5432/app",
    "table": "public.customers"
  }
}
```

For imports `table` or `query` are accepted. For exports the named table is created or replaced. `type` values: `file`, `parquet`, `sqlite`, `mysql`, `postgres`.

### Data Profiling

Auto-profile any dataset to get per-column statistics and actionable issues:

- **Stats:** null rate, unique rate, min/max/mean/stddev/percentiles, top values, string lengths, pattern detection (email, URL, ISO datetime, date formats)
- **Issues detected:** `invalid_email`, `mixed_date_formats`, `inconsistent_enum`, `high_null_rate`, `duplicate_rows`, `leading_trailing_whitespace`, `mixed_types`, `suspicious_outlier`
- **Dataset-level:** duplicate row count, candidate key identification

### Transforms

Non-destructive preview → diff → commit model. All transforms produce a new immutable Dataset.

- **Row-level:** filter, dedup, sort, slice, join and union
- **Column-level:** trim, change case, parse, extract, map, select/drop, rename and cast
- **Aggregate and pivot:** group rows and aggregate values. For a pivot, select a category column and name an output for each exact category to keep the recipe's output schema stable.
- **Quality checks:** enforce unique keys, minimum fill rates and row-count limits before publishing
- **Derived columns:** DSL expression builder
- **Undo:** revert the last commit within a 5-minute snapshot window

### Workflows

A workflow has one primary input and can have named reference inputs for joins or unions. Each input has its own schema contract; uncertain column matches require review before execution.

To rerun a join against a changing lookup, name the reference in the Join step and choose **Save for runs**. In **Reference inputs**, select an imported dataset or import a new file. Click **Run** and review any flagged mappings. **History** shows which mappings and snapshots the run used. To make a renamed header match automatically next time, add it as an alias in **Contract**.

Choose **Export recipe** to save a `workflow.v2` YAML file for headless runs or version control. **Import workflow** opens a YAML recipe or a legacy JSON workflow in the current project. For portable joins or unions, use named reference inputs instead of fixed dataset IDs.

### Projects

Group related Workflows and Datasets into Projects. Each project has its own namespace for runs and artifacts.

### Visualisations

Built-in chart view (powered by Recharts): histogram, bar chart, time series. Data is paged — the full file never loads into the UI process.

### Real-time Events

Execution progress streams to the frontend over WebSocket (`GET /events`). The scheduler emits state-change events (QUEUED → RUNNING → DONE / FAILED / CANCELLED) for every job.

---

## MVP Scope (v1)

- [x] CSV / XLSX / JSON / Parquet import
- [x] SQLite / MySQL / Postgres source import and table export
- [x] Auto-profiling (type inference, null %, duplicates, enum issues, email/date formats)
- [x] Column transforms (trim, case, parse, extract, map)
- [x] Derived column builder (DSL expressions)
- [x] Preview + diff + commit model
- [x] Transform undo (revert within snapshot window)
- [x] Workflow save / load
- [x] Rerun on new file with schema binding
- [x] Basic visuals (histogram, bar, time series)
- [x] Export CSV / XLSX / Parquet
- [x] Workflow recipe YAML export / import
- [x] Projects for grouping workflows and datasets
- [x] Async job scheduler with per-class concurrency limits
- [x] Real-time execution events over WebSocket

## Roadmap

See [docs/ROADMAP.md](docs/ROADMAP.md) for completed phases and what's still open, and [release checks](docs/RELEASE-CHECKS.md) for the Linux package and recipe parity tests.
