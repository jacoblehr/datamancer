---
last_mapped_commit: a5f8fe050a6d71823e4e6bc631a66f9074c1ba8d
last_mapped_at: 2026-12-14
---
<!-- refreshed: 2026-12-14 -->
# Architecture

**Analysis Date:** 2026-12-14

## System Overview

```text
┌─────────────────────────────────────────────────────────────┐
│                 Desktop presentation layer                  │
├──────────────────┬──────────────────┬───────────────────────┤
│ React/Vite UI    │ Tauri Rust shell │ CLI/scripts           │
│ `src/ui/src/`    │ `src-tauri/src/` │ `src/backend/main.go` │
└────────┬─────────┴────────┬─────────┴──────────┬────────────┘
         │ Tauri invoke     │ sidecar + proxy     │ direct commands
         ▼                  ▼                    ▼
┌─────────────────────────────────────────────────────────────┐
│                 Go application/server layer                  │
│                 `src/backend/server/`                        │
│ HTTP IPC routes, orchestration, runs, imports, automation   │
└───────────────┬──────────────────────┬──────────────────────┘
                │                      │
                ▼                      ▼
┌──────────────────────────┐  ┌───────────────────────────────┐
│ Domain/application libs  │  │ Persistence and data engines   │
│ `domain/`, `workflow/`,  │  │ SQLite `store/`; DuckDB         │
│ `importer/`, `transform/`│  │ `duckdb/`; Parquet snapshots  │
└──────────────────────────┘  └───────────────────────────────┘
```

Datamancer is a local-first desktop data workflow application. The React UI runs inside a Tauri webview, while the Go backend runs as a supervised sidecar. The UI uses Tauri commands for authenticated HTTP proxying and for obtaining the backend event-stream connection. The Go backend owns workflow orchestration, metadata persistence, tabular processing, imports, exports, profiling, automation, and headless CLI behavior.

## Component Responsibilities

| Component | Responsibility | File |
|-----------|----------------|------|
| React UI | Screens, editors, grids, workflow interaction, client state, API adapters | `src/ui/src/App.tsx`, `src/ui/src/views/`, `src/ui/src/components/` |
| UI API/state | Typed calls and Zustand stores for projects, datasets, workflows, tabs, and runs | `src/ui/src/api/`, `src/ui/src/store/` |
| Tauri shell | Desktop lifecycle, native dialogs, backend sidecar startup, IPC proxy, restart supervision | `src-tauri/src/lib.rs`, `src-tauri/src/sidecar.rs`, `src-tauri/src/commands.rs` |
| Go command dispatcher | Desktop server mode plus headless run, validation, preview, inspection, generation, automation, and backup commands | `src/backend/main.go`, `src/backend/agent_cmds.go` |
| HTTP server | Authenticated loopback API, route registration, request admission, handler orchestration, WebSocket events | `src/backend/server/server.go`, `src/backend/server/handlers.go` |
| Domain model | Projects, datasets, workflows, steps, runs, artifacts, contracts, corrections, and automation types | `src/backend/domain/` |
| Metadata store | SQLite schema, migrations, CRUD, workflow versions, run/event metadata, automation metadata | `src/backend/store/` |
| Analytical engine | DuckDB views, CSV/Parquet snapshots, transforms, profiles, grid queries, checks, SQL expressions | `src/backend/duckdb/` |
| Supporting services | Import/export, scheduling, events, assistance, backups, catalog, binding, diagnostics | `src/backend/importer/`, `src/backend/exporter/`, `src/backend/scheduler/`, `src/backend/events/`, `src/backend/assist/` |

## Pattern Overview

**Overall:** Layered desktop application with a Tauri shell, Go sidecar service, HTTP IPC boundary, SQLite metadata store, and DuckDB snapshot-processing engine.

**Key Characteristics:**
- The UI does not call Go directly; normal API traffic goes through the Rust `invoke_backend` command, which adds the sidecar bearer token.
- The backend is local-only and binds to a random loopback port. It authenticates every request and separately authenticates WebSocket events with a subprotocol token.
- SQLite stores metadata and relationships; immutable Parquet snapshots store dataset contents and are queried by DuckDB without loading full tables into Go memory.
- Server handlers coordinate application behavior while reusable packages implement import, transform, binding, profiling, scheduling, export, and storage behavior.
- The same Go binary supports the desktop sidecar and machine-readable/headless CLI workflows.

## Layers

**Presentation/UI:**
- Purpose: Render the desktop product and maintain user-facing state.
- Location: `src/ui/src/`
- Contains: `App.tsx`, `views/`, `components/`, `api/`, `store/`, `hooks/`, `types/`.
- Depends on: Tauri API, backend API adapters, typed domain responses.
- Used by: Tauri webview and Playwright E2E tests.

**Native shell/IPC:**
- Purpose: Start and supervise the backend and provide secure native-to-local-service access.
- Location: `src-tauri/src/`
- Contains: Tauri entry point, sidecar supervisor, HTTP proxy commands.
- Depends on: Tauri, shell plugin, reqwest, Tokio.
- Used by: React API adapters and event hook.

**HTTP application/server:**
- Purpose: Expose use cases over authenticated loopback HTTP and WebSocket events.
- Location: `src/backend/server/`
- Contains: route registration, resource handlers, run orchestration, import/export endpoints, maintenance, automation, and event persistence.
- Depends on: domain types, store, DuckDB, scheduler, events, and supporting services.
- Used by: Tauri proxy, UI WebSocket, headless integration tests.

**Application/domain services:**
- Purpose: Represent business concepts and implement reusable data workflow operations.
- Location: `src/backend/domain/`, `src/backend/workflow/`, `src/backend/recipe/`, `src/backend/transform/`, `src/backend/binding/`, `src/backend/importer/`, `src/backend/exporter/`.
- Contains: domain structs, workflow planning, recipe serialization, transformations, contract binding, file/database import, and export.
- Depends on: domain definitions and data-engineering libraries; server code composes these services.
- Used by: server handlers and CLI commands.

**Persistence/data engine:**
- Purpose: Persist metadata and execute disk-backed tabular work.
- Location: `src/backend/store/`, `src/backend/duckdb/`.
- Contains: SQLite metadata, migrations, immutable dataset snapshots, DuckDB views/queries/transforms, and bounded execution.
- Depends on: filesystem, SQLite, DuckDB.
- Used by: server and backend services.

## Data Flow

### Primary Desktop Request Path

1. React component or store calls an adapter such as `src/ui/src/api/project.ts` through `src/ui/src/api/index.ts`.
2. `api()` invokes Tauri `invoke_backend`; `src-tauri/src/commands.rs` validates the relative path, obtains the current sidecar connection, adds bearer authentication, and proxies the request.
3. `src/backend/server/server.go` authenticates the loopback request, admits it under the operation budget, and dispatches through the mux registered in `src/backend/server/handlers.go`.
4. A handler loads or mutates metadata through `src/backend/store/`, and uses DuckDB via `src/backend/duckdb/` for dataset rows, snapshots, profiles, queries, transforms, or checks.
5. The handler returns JSON; the UI adapter updates a Zustand store such as `src/ui/src/store/projectStore.ts` or `src/ui/src/store/datasetStore.ts`.

### Dataset Import and Query Flow

1. The UI submits an import request through `src/ui/src/api/import.ts` to `/import`.
2. `src/backend/server/handlers_import.go` delegates source reading and validation to `src/backend/importer/` and materializes the source into an immutable Parquet snapshot through DuckDB.
3. Metadata and snapshot references are written to SQLite by `src/backend/store/`; the server caches metadata only, not rows.
4. Row pages and grid queries call `/datasets/{id}/rows` or `/datasets/{id}/query`; `src/backend/server/handlers_datasets.go` opens the snapshot as a DuckDB view and returns bounded pages.

### Workflow Run and Event Flow

1. The UI submits `/workflows/{id}/run`; run handlers in `src/backend/server/handlers_runs.go` validate inputs and create run metadata.
2. `src/backend/workflow/plan.go` and server run orchestration build and execute workflow steps using DuckDB and supporting transform/check packages.
3. `src/backend/scheduler/` manages scheduled or asynchronous jobs; `src/backend/events/hub.go` publishes progress and completion events.
4. `src/backend/server/server.go` persists execution events in SQLite and broadcasts them over `/events`.
5. `src/ui/src/hooks/useBackendEvents.ts` obtains the port/token through `get_backend_connection`, reconnects to the authenticated WebSocket, and dispatches events to subscribed UI features.

**State Management:**
- Durable project, workflow, dataset metadata, run records, versions, and execution events live in SQLite.
- Dataset contents and intermediate tabular results live in Parquet/DuckDB-backed files and views.
- UI state is held in Zustand stores and local component state; tabs persist per project through `src/ui/src/store/tabStore.ts`.
- The backend owns authoritative state; UI stores cache responses and update optimistically only where the store explicitly supports it.

## Key Abstractions

**Authenticated sidecar connection:**
- Purpose: Represent the current loopback port and per-launch token.
- Examples: `src-tauri/src/sidecar.rs`, `src-tauri/src/commands.rs`.
- Pattern: Tauri-managed state is replaced after restart; HTTP uses bearer auth and WebSocket uses a token subprotocol.

**Server application container:**
- Purpose: Hold shared store, event hub, scheduler, DuckDB engine, caches, and concurrency controls.
- Examples: `src/backend/server/server.go`.
- Pattern: `Server` is constructed by `New`, registers routes and scheduler callbacks, and is closed with the backend lifecycle.

**Immutable dataset snapshot:**
- Purpose: Make imported/committed data reproducible and queryable without retaining source files.
- Examples: `src/backend/store/store.go`, `src/backend/duckdb/store.go`, `src/backend/server/handlers_datasets.go`.
- Pattern: SQLite stores metadata and a snapshot path; DuckDB opens Parquet views for reads and transforms.

**Zustand resource stores:**
- Purpose: Cache and coordinate UI resource state around API calls.
- Examples: `src/ui/src/store/projectStore.ts`, `src/ui/src/store/datasetStore.ts`, `src/ui/src/store/workflowStore.ts`.
- Pattern: Store actions call feature-specific API modules and then update state or expose errors.

## Entry Points

**Desktop backend sidecar:**
- Location: `src/backend/main.go`
- Triggers: Tauri sidecar launch with the `serve` argument.
- Responsibilities: Resolve data directory, acquire writer lock, open SQLite/DuckDB/server, run automation and garbage collection, and serve authenticated IPC.

**Headless backend CLI:**
- Location: `src/backend/main.go`
- Triggers: `datamancer-backend run`, `test`, `validate`, `preview`, `inspect`, `generate`, `steps`, `schema`, `automate`, or `restore`.
- Responsibilities: Provide script/assistant-compatible commands without the desktop shell.

**Tauri application:**
- Location: `src-tauri/src/main.rs` and `src-tauri/src/lib.rs`
- Triggers: Desktop executable launch.
- Responsibilities: Initialize Tauri plugins, start the Go sidecar, expose commands, and create the desktop window.

**React application:**
- Location: `src/ui/src/main.tsx`
- Triggers: Vite/Tauri webview loading `src/ui/index.html`.
- Responsibilities: Apply theme and render `App` under React StrictMode.

## Architectural Constraints

- **Process ownership:** One backend writer is allowed per data directory; `src/backend/datalock/` and startup lifecycle enforce this.
- **Threading:** Go handlers and scheduler jobs may run concurrently, but SQLite is configured with one connection and backend locks coordinate snapshot/cleanup operations; DuckDB uses one active connection and bounded execution.
- **Global state:** The UI has module-level WebSocket event handlers in `src/ui/src/hooks/useBackendEvents.ts`; the backend has shared server caches, event hub, scheduler, and DuckDB engine in `src/backend/server/server.go`.
- **Storage boundary:** Do not put full dataset rows in SQLite metadata or UI global state; use Parquet snapshots and paged DuckDB queries.
- **IPC boundary:** Frontend backend traffic must use `src/ui/src/api/index.ts`; do not bypass Tauri authentication with direct browser HTTP calls.
- **Security boundary:** Backend error responses are sanitized in `src/backend/server/server.go`; secret values are kept out of metadata and optional AI keys use the OS keychain through `src/backend/assist/`.

## Anti-Patterns

### Direct UI-to-backend HTTP

**What happens:** A component or API module bypasses `invoke_backend` and calls the loopback server directly.
**Why it's wrong:** Browser requests do not carry the per-launch bearer token and violate the Tauri IPC security boundary.
**Do this instead:** Route all normal requests through `src/ui/src/api/index.ts` and `src-tauri/src/commands.rs`.

### Loading complete datasets into application memory

**What happens:** Code materializes large tables into Go or global UI state for display or transformation.
**Why it's wrong:** It defeats the disk-backed design and bounded resource behavior.
**Do this instead:** Use immutable Parquet snapshots and paged/query APIs backed by `src/backend/duckdb/`.

### Treating metadata as the data plane

**What happens:** Dataset rows or large intermediate results are stored in SQLite JSON metadata.
**Why it's wrong:** SQLite is the metadata/control plane and has serialized writer behavior.
**Do this instead:** Store references and lifecycle metadata in `src/backend/store/`; put tabular content in snapshots/engine files.

## Error Handling

**Strategy:** Return structured JSON errors from HTTP handlers, sanitize internal failures, preserve typed status information in the Rust proxy and TypeScript `ApiError`, and log server-side diagnostics.

**Patterns:**
- Handlers use `writeError`, `writeLookupError`, and `internalError` in `src/backend/server/server.go`.
- Resource handlers distinguish not-found, conflict/busy, invalid input, and internal errors.
- The Rust proxy returns `{status, message}`; `src/ui/src/api/index.ts` converts it to `ApiError` with retryability for backend restart/busy responses.
- Startup and restart failures are surfaced through Tauri events such as `backend://exited` and `backend://failed`.

## Cross-Cutting Concerns

**Logging:** Go `log.Printf` with backend-side diagnostics; Rust forwards sidecar stderr with `[backend]`; UI displays status/toasts rather than logging sensitive responses.
**Validation:** HTTP body limits and route/path validation in server/proxy layers; domain and recipe validation in `src/backend/catalog/`, `src/backend/recipe/`, and `src/backend/binding/`.
**Authentication:** Per-launch random token, bearer-authenticated HTTP, token-subprotocol-authenticated WebSocket, and OS keychain-backed optional provider credentials.

---

*Architecture analysis: 2026-12-14*
