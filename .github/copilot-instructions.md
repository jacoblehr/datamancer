# Datamancer — Workspace Instructions

Datamancer is a **local-first data workbench**: import tabular data (CSV, XLSX, JSON, Parquet, SQLite), clean and
transform it step by step, compare datasets, and save the workflow as a `workflow.v1` YAML recipe that reruns in the
desktop app, headlessly from the CLI, or from a watched folder.

See [docs/architecture/overview.md](../docs/architecture/overview.md) for the full picture.

## Layout

```text
src/backend/   Go sidecar and CLI — HTTP IPC server, DuckDB execution, SQLite metadata, recipes, runs
src/ui/        React + TypeScript UI (Vite, Zustand, Vitest, Playwright)
src-tauri/     Rust shell — launches the sidecar, proxies authenticated HTTP, native dialogs
```

The UI reaches the backend only through the Tauri `invoke_backend` proxy (HTTP) and the authenticated `/events`
WebSocket. Keep UI concerns in `src/ui/`, data processing in `src/backend/`, and Rust as glue.

## Build & test

```bash
npm install && go mod download   # dependencies
npm run dev                      # desktop app (builds the Go sidecar first)
make test                        # go test ./... and the UI unit tests
make lint                        # tsc, oxlint, go vet, staticcheck
```

## Conventions

### Go backend
- Every dataset is an immutable Parquet snapshot; SQLite holds metadata only. The server keeps no dataset state in
  memory.
- Steps compile to DuckDB SQL; cell operations without a native SQL form run through one shared Go implementation
  (`transform.Cell`) called as a DuckDB UDF.
- A step's params are read by one parser per operation, shared by its SQL compiler and `duckdb.CheckStep`, which
  `workflow.Compile` and the recipe validator call. Put a new param rule in that parser, never beside it; compare's
  is `domain.ParseCompareSpec`.
- Runs execute one at a time on the scheduler; the runner records every outcome (success, failure, cancellation).
- Pass dependencies explicitly; no global state. Never return `err.Error()` from internal failures to HTTP clients —
  use `internalError`.

### TypeScript / React
- Functional components and hooks. Shared state lives in the Zustand stores in `src/ui/src/store/`.
- Backend calls live in `src/ui/src/api/` — one module per backend domain; no raw `invoke()` in components.

## Glossary

| Term | Meaning |
|------|---------|
| **Dataset** | Immutable snapshot of tabular data |
| **Step** | One operation in a workflow (transform, compare, check, …) |
| **Workflow** | Ordered list of steps with named inputs, saved as a recipe |
| **Run** | One execution of a workflow against specific inputs |
| **Binding** | Mapping that reconciles a new input's columns to the workflow's contract |

## Pitfalls

- **Large files:** never load an entire dataset into Go or the UI; read bounded pages from snapshots.
- **Schema drift:** reruns go through binding rather than assuming column positions.
