# Refinery

> *Clean messy data once. Replay it forever.*

Refinery is a **local-first data workbench** for messy, recurring data workflows.
Import CSV/XLSX/JSON/Parquet or database tables, profile and clean them step-by-step, save those steps as a **Workflow**, then rerun it on next month's export in seconds.

---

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
| Node.js | ≥ 20 |
| Go | ≥ 1.22 |
| Rust | stable (via `rustup`) |
| Tauri CLI | `npm install` installs it |

### Install dependencies

```bash
npm install          # JS / Tauri CLI
go mod download      # Go deps
```

### Dev mode

```bash
npm run dev          # Starts Tauri dev shell (UI hot-reload + Go backend)
```

### Run tests

```bash
go test ./...        # Go unit tests
npm test             # Frontend tests (Vitest)
```

### Production build

```bash
npm run build        # Bundles Tauri app + Go sidecar
```

---

## Project Structure

```
src/
  backend/
    domain/      Core types: Dataset, Workflow, Step, Run, Binding, Issue
    dag/         Async reactive DAG engine
    profiler/    Auto-profiling + issue detection
    importer/    File and database importers
    transform/   Column and row transforms
    binding/     Schema matching for rerun
    exporter/    File and database exporters
    store/       SQLite metadata store
    server/      HTTP IPC server
    main.go      Sidecar entry point
  ui/
    src/
      api/       IPC wrappers (one file per backend domain)
      store/     Zustand state stores
      components/  Shared UI components
      views/     Full-page views (Home, Workflow, Profile, …)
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
| **Workflow** | Ordered, serializable DAG of Steps |
| **Run** | One execution of a Workflow against a bound input |
| **Schema Binding** | Mapping that reconciles a new file's columns to a saved Workflow's schema |
| **Issue** | Auto-detected data quality problem with a suggested fix |

---

## MVP Scope (v1)

- [x] CSV / XLSX / JSON / Parquet import
- [x] SQLite / MySQL / Postgres source import and table export
- [x] Auto-profiling (type inference, null %, duplicates, enum issues, email/date formats)
- [x] Column transforms (trim, case, parse, extract, map)
- [x] Derived column builder
- [x] Preview + diff + commit model
- [x] Workflow save / load
- [x] Rerun on new file with schema binding
- [x] Basic visuals (histogram, bar, time series)
- [x] Export CSV / XLSX / Parquet

## Dataset Sources

Existing file import/export endpoints still accept `filePath` and `outputPath`.
Structured source specs are also supported through the same endpoints:

```json
{
  "source": {
    "type": "postgres",
    "dsn": "postgres://user:pass@localhost:5432/app",
    "table": "public.customers"
  }
}
```

For imports, database sources accept either `table` or `query`. For exports, database targets replace the named `table`. Supported `type` values are `file`, `parquet`, `sqlite`, `mysql`, and `postgres`.

## Roadmap

**v2:** TypeScript (Deno) scripting, HTTP/API enrichment, workflow versioning, run history  
**v3:** WASM plugins, scheduling, cloud sync (opt-in), connectors
