# Datamancer — Workspace Instructions

Datamancer is a **local-first data workbench** for messy, recurring data workflows.
Users import raw data (CSV/XLSX/JSON), clean and transform it step-by-step, compose those steps into a reusable **Workflow**, and re-run it on new data.

## Architecture

```
src/
  ui/          # TypeScript + React (Tauri frontend)
  backend/     # Go — business logic, file I/O, DAG execution
  tauri/       # Tauri (Rust) — shell, IPC bridge, native OS integration
```

**Core internal abstraction:** an async reactive DAG of compute nodes.
**User-facing abstraction:** `Workflow → Steps → Results → Run again`

IPC between the React UI and Go backend flows through the Tauri command layer.
Keep UI concerns in `src/ui/`, data-processing concerns in `src/backend/`.

## Build & Test

```bash
# Install deps
npm install              # JS deps
go mod download          # Go deps

# Dev
npm run tauri dev        # Start Tauri dev shell (launches UI + Go backend)

# Test
go test ./...            # Go unit tests
npm test                 # Frontend tests (Vitest / Jest)

# Build
npm run tauri build      # Production Tauri bundle
```

## Code Conventions

### TypeScript / React
- Prefer functional components and hooks; avoid class components.
- State that crosses more than one component lives in a store (Zustand or Context — follow the pattern already in `src/ui/store/`).
- DAG node state is read-only from the UI; mutations go through IPC commands.
- Keep IPC calls in `src/ui/api/` — one file per backend domain, no raw `invoke()` calls scattered in components.

### Go Backend
- Each pipeline step is a pure function: `func(input Dataset) (Dataset, error)`.
- Avoid global state; pass dependencies explicitly.
- Return structured errors with enough context for the UI to display a user-friendly message.
- Table/dataset types live in `src/backend/domain/`; transformations in `src/backend/transform/`.

### Tauri / Rust
- Rust code is **glue only**: OS integration, file dialogs, window management.
- Heavy logic belongs in Go (called via sidecar) or TypeScript, not Rust.

## Data Model Glossary

| Term | Meaning |
|------|---------|
| **Dataset** | Immutable snapshot of tabular data at a point in the DAG |
| **Step** | A single transformation node (filter, rename, join, …) |
| **Workflow** | Ordered, serializable DAG of Steps |
| **Run** | One execution of a Workflow against a specific input |
| **Schema Binding** | Mapping that reconciles a new input's columns to a saved Workflow's expected schema |

## Key Pitfalls

- **DAG cycles**: The DAG must remain acyclic. Validate on every graph mutation, not only at run time.
- **Lazy vs eager evaluation**: Steps are evaluated lazily for preview (first N rows) and eagerly on full Run. Don't conflate the two paths.
- **Large file handling**: Never load an entire file into memory in the UI process. Stream through Go; send only paged/summarised data to the frontend.
- **Schema drift**: When re-running a Workflow on new data, columns may be missing or renamed. Always go through Schema Binding rather than assuming column positions.
