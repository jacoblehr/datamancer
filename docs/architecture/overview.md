<!-- generated-by: gsd-doc-writer -->
# Architecture overview

Datamancer is a local-first desktop workbench for importing, inspecting, transforming, and rerunning tabular-data workflows. The shipped system uses a React UI inside a Tauri shell, a Go sidecar for application and data-processing logic, DuckDB for snapshot-backed tabular execution, and SQLite for workflow and run metadata. The main output is an immutable dataset snapshot or an exported file/database result; workflows can also be serialized as `workflow.v1` YAML for headless execution.

## System overview

The application is a layered desktop system:

```mermaid
graph TD
  UI[React UI\nsrc/ui] -->|Tauri invoke| Shell[Tauri shell\nsrc-tauri]
  Shell -->|authenticated HTTP proxy| API[Go HTTP IPC server\nsrc/backend/server]
  UI -->|authenticated WebSocket| Events[Go event hub]
  API --> Domain[Domain and workflow services]
  Domain --> Store[SQLite metadata store]
  Domain --> DuckDB[DuckDB execution and profiling]
  DuckDB --> Snapshots[Parquet snapshots]
  API --> Export[File and database exporters]
  Recipe[workflow.v1 YAML] --> Runner[Go headless runner]
  Runner --> Domain
```

The Go backend is the authoritative application boundary. Rust provides the desktop lifecycle and IPC bridge, while TypeScript renders state and requests backend operations. The backend serves only on an OS-assigned loopback port and is started as a managed sidecar by Tauri.

## Major components

### Tauri shell and Go sidecar

`src-tauri/src/lib.rs` initializes Tauri, registers the shell and dialog plugins, starts the sidecar, and exposes the commands `invoke_backend` and `get_backend_connection`.

`src-tauri/src/sidecar.rs` launches `datamancer-backend serve`, reads its `TOKEN=` and `PORT=` startup handshake, stores the current connection, and supervises unexpected exits. The shell retries a failed backend with backoff and reports exit, restart, and failure events to the UI.

`src-tauri/src/commands.rs` is the HTTP bridge. It validates that paths are relative API paths, attaches the per-launch bearer token, forwards supported HTTP methods to `127.0.0.1`, and converts backend errors into a stable `{status, message}` shape for the frontend.

The backend's local IPC server is implemented in `src/backend/server/server.go`. It binds to `127.0.0.1:0`, emits the launch token and selected port, and shuts down with the sidecar context. The server accepts authenticated requests and has no browser-facing CORS surface.

### UI

The frontend entry point is `src/ui/src/main.tsx`; `src/ui/src/App.tsx` switches between the home screen and a project workspace. The UI is organized into:

- `src/ui/src/api/` — typed wrappers for backend domains; `src/ui/src/api/index.ts` routes calls through the Tauri command rather than making raw backend calls from views.
- `src/ui/src/store/` — Zustand stores for projects, datasets, workflows, tabs, and related UI state.
- `src/ui/src/hooks/` — shared behavior including workflow cursors, run streams, backend events, and incremental row loading.
- `src/ui/src/views/` — full-page surfaces such as the home, workspace, dataset, grid, chart, profile, transform, and workflow views.
- `src/ui/src/components/` — reusable inspectors, run summaries, step stacks, dialogs, automation panels, and status indicators.
- `src/ui/src/types/` — shared frontend contracts.

The UI requests bounded pages, profiles, summaries, previews, and live run events. It does not own the full dataset or execute transforms in the webview process.

The WebSocket hook in `src/ui/src/hooks/useBackendEvents.ts` obtains the current port and token through Tauri, connects to `/events`, and dispatches events to subscribed UI handlers. Run stop reasons, drift warnings and automation results update the relevant views without polling the entire run state.

### Go backend

`src/backend/main.go` is both the desktop sidecar entry point and the headless CLI entry point. With `serve` it opens the desktop service (with no command it prints help); other commands include `run` (with `--dry-run`), `test`, `inspect` (with `--draft`), `steps` (with `--schema`), `automate`, and `restore`.

`src/backend/server/` contains the HTTP handlers and orchestration boundary. Routes cover imports, datasets, profiling, transforms, workflows, runs, recipes, automation, projects, reports, maintenance, and event streaming. The server coordinates the store, scheduler, event hub, DuckDB engine, imports, exports, and binding.

The main backend boundaries are:

- `src/backend/domain/` — persisted and exchanged concepts such as datasets, workflows, steps, runs, contracts, bindings, issues, and preview diffs.
- `src/backend/importer/` — file and database input handling, producing snapshot-backed datasets.
- `src/backend/duckdb/` — disk-backed query, profiling, preview, expression, transform, and snapshot operations.
- `src/backend/transform/` — operation validation for the workflow compiler and scalar functions shared with DuckDB.
- `src/backend/reference/` — plain in-memory models of transforms and profiling. Only parity tests import it; DuckDB is the sole execution engine.
- `src/backend/workflow/` — validation and deterministic compilation of enabled saved steps.
- `src/backend/binding/` — input-contract matching and schema-drift decisions.
- `src/backend/scheduler/` — the serial run lane: desktop, replay and inbox runs execute one at a time and can be cancelled.
- `src/backend/recipe/` — YAML serialization and parsing for `workflow.v1`.
- `src/backend/exporter/` — CSV, XLSX, Parquet, and database destinations.
- `src/backend/automation/` — watched-folder matching.
- `src/backend/backup/`, `src/backend/report/`, and `src/backend/diagnose/` — data-directory portability, run reports, and recorded-run diagnostics.

## Storage model

Each data directory has one SQLite metadata database and a collection of immutable Parquet snapshots:

```text
<data directory>/
  datamancer.db
  datasets/<hashed-dataset-id>.parquet
  tmp/                         # DuckDB spill and temporary work area
  ...                          # backup and restore working files as applicable
```

`src/backend/store/store.go` persists projects, workflows, runs, profiles, datasets, automations, and automation jobs. SQLite is opened with a single connection, WAL mode, and a versioned schema (`store.SchemaVersion`). A database one version behind is upgraded in place on open; any other version is refused rather than partially read, and cursor queries can seek by start time without sorting the workflow’s history.

A project is a folder chosen when it is created (default `~/Datamancer/<name>`, or `DATAMANCER_PROJECTS_DIR`). Its `workflows/` folder holds one `*.recipe.yaml` per workflow and `datasets/` the user's data files. `src/backend/store/recipe_files.go` treats the recipe file as the workflow's definition: saves write it atomically, reads apply it over the database record, and an unreadable file stops the workflow from opening or running. The database keeps runtime state beside it (ID, project, revision, remembered inputs, captured fingerprints and column roles). Snapshots and run records stay in the data directory.

Dataset metadata in SQLite stores a snapshot reference; the server keeps no dataset state in memory and reads metadata from the store on each use, refusing a dataset whose snapshot file is missing. `src/backend/duckdb/snapshot.go` reads Parquet pages and bounded results through DuckDB.

The data-directory writer lock prevents the desktop backend, automation worker, headless runner, and restore operation from mutating the same directory concurrently. Startup recovery marks unfinished runs as interrupted. Garbage collection removes unreferenced snapshots and temporary work after the relevant metadata and file references are no longer needed.

## Workflow and recipe model

A workflow is an ordered, serializable set of enabled or disabled transform steps plus input and output contracts. The supported execution model is a deterministic saved-step plan, not a general graph runtime. `src/backend/workflow/plan.go` compiles and validates the plan before any transform is applied. Runs, previews, and recipe export use the same position order, preserving saved array order for ties. A step preview compiles only the enabled prefix selected by its cursor: disabled steps can anchor a cursor, and an unfinished step beyond it does not block the preview.

Input contracts describe expected columns, types, requiredness, aliases, drift policy, and optional emptied-value limits. `src/backend/binding/` resolves incoming inputs against those contracts. A mapping that needs review blocks the run before output publication rather than silently choosing a column.

A queued run keeps the step definition it accepted. First-time schema capture adds a missing contract to that run's recipe and merges it into the saved workflow only if the input slot is still compatible. It never reloads newer steps into the active run. The recorded recipe therefore describes the steps and contracts that actually ran.

For drift checks, the metadata store returns at most one baseline: the latest successful non-replay run of the workflow with input statistics that started no later than the current run. The current run is never its own baseline, and replays do not perform drift comparisons.

`GET /workflows/{id}/runs` retains its newest-first array response. Pass `limit` (1–200) for a bounded page and optionally a `status` filter. To continue, pass `before` with the last displayed run ID from this workflow; this excludes the anchor and keeps older pages stable when newer runs are added. Alternatively, pass a zero-based `offset` into the filtered runs. `before` and `offset` cannot be combined. With no paging or filter parameters, the route returns the full history for compatibility.

The workbench uses `?limit=1&status=succeeded` when it needs only the latest result or saved run inputs. The Runs panel uses `before` for older pages and polls active runs by ID. Project overviews count each workflow’s runs and decode only the newest record. Cancelling a scheduled run signals the worker and returns its persisted cancellation record; if the run completes instead, the request returns a conflict without rewriting that outcome.

`src/backend/recipe/recipe.go` serializes the workflow's contracts and steps as the versioned `workflow.v1` YAML format. The desktop imports and exports this format, and the headless `run` command uses the same workflow engine and binding rules. The recipe is the portable source of truth for sharing and version control; desktop-only selected input state is kept separately as UI state.

Transform execution is DuckDB-backed. Imports become snapshots, previews read bounded or full-dataset summaries as appropriate, and committed or rerun results are published as new snapshots. SQL expressions used by supported steps are validated against an allow-list and are intended to remain deterministic; the workflow compiler and recipe validator reject unsupported operations or malformed configurations before execution.

## Typical data flow

1. A user drops a file or chooses an import in the React UI. The UI calls an API wrapper, which invokes the Tauri `invoke_backend` command.
2. Tauri forwards the request over loopback with the current launch token. The Go server authenticates it and dispatches the import handler.
3. The importer reads the source as text and DuckDB writes an immutable Parquet snapshot, typing each column from all of its values with one set of rules for every format (`duckdb.Store.TypedProjection`: exact decimals, and text wherever conversion would change a value). SQLite receives dataset metadata, including each column's stored type, and project associations; source files are not modified.
4. The UI requests profiles, rows, charts, or a workflow preview. The server reads the snapshot through DuckDB and returns bounded pages, summaries, or preview metadata.
5. Workflow edits are saved as metadata. When a preview or run is requested, contracts are resolved, the workflow is compiled, and enabled steps execute in order through DuckDB.
6. A run records its inputs, mappings, recipe/provenance, per-step metrics, drift, checks, and status in SQLite. Live progress and log lines are broadcast through the event hub; the run record is the durable account.
7. Successful output is published as a new immutable snapshot or exported to the selected file/database destination. Failed or rejected runs do not replace the prior published output.
8. For headless operation, the Go CLI reads a `workflow.v1` recipe and explicit `--input` files, uses a separate CLI data directory by default, and follows the same binding and execution path.
9. A `compare` step keeps the current dataset as expected, binds one named reference as actual, prepares that reference through bounded ordered steps, and publishes deterministic findings plus bounded summary metadata. Desktop HTTP execution and the headless runner call this same backend boundary; the UI does not recalculate classifications.

## Boundaries and invariants

- **Process boundary:** React runs in the Tauri webview; Go owns data access and execution; Rust owns OS integration and sidecar lifecycle.
- **IPC boundary:** Frontend HTTP calls go through Tauri. The backend uses a per-launch token and loopback-only binding; the event stream uses an authenticated WebSocket subprotocol.
- **Storage boundary:** SQLite stores metadata and provenance; Parquet stores immutable table snapshots; DuckDB reads and transforms snapshots.
- **Mutation boundary:** source inputs and dataset snapshots are immutable. Workflow changes create metadata/version changes, while transforms publish new derived snapshots.
- **Resource boundary:** preview and grid APIs return bounded data; DuckDB uses a host-derived memory, CPU, and spill budget. The UI must not load an entire large file.
- **Execution boundary:** only validated saved steps are supported in the shipped runner. The former experimental graph execution path is not part of the current product.
- **Compare boundary:** compare is an ordered transform, not a second workflow or DAG. It emits findings for later steps and keeps summary counts attached to the compare step; this phase does not add persisted finding query/report APIs or CI failure policy.
- **Optional assistance boundary:** model assistance is off by default and only proposes recipe steps; validation, preview, user acceptance, and normal workflow execution remain authoritative.

## Shipped and planned

### Shipped

The repository currently contains the desktop shell, Go sidecar, snapshot-backed DuckDB execution, SQLite metadata store, workflow contracts and binding, recipe files in project folders, deterministic runs, run history and events, watched-folder automation, backup/restore, HTML run reports, headless commands, and sample projects. Linux `.deb` packaging is configured, and the CI/build configuration also produces macOS ARM64 and Windows x64 bundle candidates.

See the [project README](../../README.md) for supported commands and examples, and the [roadmap](../ROADMAP.md) for feature-level delivery status.

### Planned or not yet release-complete

The main current release gate is clean-machine installation and installed-app verification for Linux, macOS ARM64, and Windows x64. Signed production releases and notarization are not yet available; auto-update and staged rollout are deferred (see the [release checks](../RELEASE-CHECKS.md#stable-release-gates)). The plugin architecture remains explicitly on hold, and JSON Lines import has a no-go decision pending a representative producer/workflow fixture. AI-assistance evaluation and quality thresholds remain incomplete even though the provider and refinement paths exist.

These items are deliberately outside the shipped execution boundary: they should not be treated as available architecture dependencies until their roadmap gates are met. See the [roadmap](../ROADMAP.md), including what is deliberately not being built.

## Source map

```text
src-tauri/src/                  Tauri application shell and sidecar bridge
src/backend/main.go             Desktop sidecar and headless CLI dispatch
src/backend/server/             Authenticated HTTP IPC API and orchestration
src/backend/domain/             Core persisted/exchanged types
src/backend/store/              SQLite metadata and schema migrations
src/backend/duckdb/             Snapshot queries, profiling, expressions, and execution
src/backend/workflow/            Deterministic workflow compilation
src/backend/recipe/              workflow.v1 YAML serialization
src/backend/importer/             File/database import to snapshots
src/backend/exporter/             File/database output
src/ui/src/api/                  Frontend backend boundary
src/ui/src/store/                Frontend state
src/ui/src/views/                Product screens
src/ui/src/components/           Shared UI components
```
