# Refinery

> *Clean messy data once. Replay it forever.*

Refinery is a **local-first data workbench** for messy, recurring data workflows.
Import CSV/XLSX/JSON/Parquet or database tables, profile and clean them step-by-step, save those steps as a **Workflow**, then rerun it on next month's export in seconds.

> **Revival status:** The CSV import → profile → preview → commit → export path
> and dataset/run-output persistence now have integration coverage. Single-input
> transformation recipes now enforce schema bindings, reviewed header changes,
> and type checks on rerun. Common CSV/Parquet transforms now stay disk-backed,
> exports stream, and large profiles are explicitly sample-based. Execution has
> memory/spill settings, time budgets, and bounded Go fallbacks—not a hard RSS cap.
> Workflows are ordered lists of saved steps; the earlier experimental graph
> engine (Deno scripting, HTTP nodes) has been removed. See [revival status and next milestones](docs/REVIVAL.md)
> for verified behavior, limitations, and a sample-file walkthrough.

---

## Headless runs

A workflow exported as a recipe (`workflow.v2` YAML) runs without the desktop app, with the same engine and column-matching rules:

```bash
refinery-backend run --recipe examples/monthly-customers.recipe.yaml \
  --input examples/monthly-customers-next.csv --out clean.csv [--fail-on-drift]
```

It keeps its own data directory (`~/.refinery-cli`, or `--data-dir`) so the captured contract, drift baseline and step cache persist between scheduled runs. Exit codes: `0` success, `1` failure, `2` the input's columns need a mapping decision, `3` `--fail-on-drift` detected primary-input drift. Exit `3` leaves the destination untouched and records the rejected attempt without advancing the drift baseline. Without the flag, detected drift is reported as a warning and does not block export.

Back up and restore: the app's sidebar writes a backup archive; `refinery-backend restore <archive>` restores it into an empty data directory (`REFINERY_DATA_DIR`, default `~/.refinery`) while the app is closed.

## Architecture

```
src/
  ui/          TypeScript + React (Tauri frontend)
  backend/     Go — business logic, file I/O, DAG execution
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

---

## Project Structure

```
src/
  backend/
    domain/      Core types: Dataset, Workflow, Step, Run, Binding, Issue, Node, Artifact
    dag/         Async reactive DAG engine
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
| **Dataset** | Immutable snapshot of tabular data at a DAG node |
| **Step** | A single transformation (filter, rename, parse, …) |
| **Workflow** | Ordered, serializable DAG of Steps / Nodes |
| **Node** | A compute node in the DAG with a type, runtime kind, and spec |
| **Run** | One execution of a Workflow against a bound input |
| **Schema Binding** | Mapping that reconciles a new file's columns to a saved Workflow's schema |
| **Issue** | Auto-detected data quality problem with a suggested fix |
| **Artifact** | Persisted result of a node execution (URI, hash, schema) |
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

- **Row-level:** filter, dedup, sort, slice
- **Column-level:** trim, case (upper/lower), parse, extract, map values
- **Derived columns:** DSL expression builder
- **Undo:** revert the last commit within a 5-minute snapshot window

### Workflows

A workflow is an ordered list of saved steps plus one input contract:

- **Steps:** built-in transformations, compiled and validated before a run starts
- **Input contract:** the captured schema; later files are matched to it, and uncertain matches need review
- **Lazy preview** (first N rows) and **full execution** are separate paths
- **Recipe:** export any workflow to a portable YAML file and reimport it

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

**v2:** Workflow versioning, run history browser, scheduled/recurring runs  
**v3:** WASM plugins, cloud sync (opt-in), additional connectors
