---
last_mapped_commit: a5f8fe050a6d71823e4e6bc631a66f9074c1ba8d
last_mapped_at: 2026-12-14
---
# Codebase Structure

**Analysis Date:** 2026-12-14

## Directory Layout

```text
datamancer/
├── src/backend/             # Go backend, CLI, HTTP server, domain and data services
│   ├── domain/              # Core persisted/application types
│   ├── server/              # HTTP handlers, orchestration, events, runs, automation
│   ├── store/               # SQLite metadata persistence and migrations
│   ├── duckdb/              # Tabular engine, snapshots, queries, transforms and profiles
│   ├── importer/            # File and external database import
│   ├── exporter/            # File/database export
│   ├── workflow/            # Workflow planning and execution model
│   ├── transform/           # Transform operations
│   ├── binding/             # Input/output contract matching and resolution
│   ├── assist/              # Optional AI/provider assistance
│   ├── scheduler/           # Scheduled and queued jobs
│   └── events/              # Live event hub
├── src/ui/                  # React/Vite frontend workspace
│   ├── src/api/              # Feature API adapters over Tauri IPC
│   ├── src/components/      # Reusable UI components
│   ├── src/views/           # Screens and feature views
│   ├── src/store/            # Zustand client state
│   ├── src/hooks/            # Backend events and reusable interaction hooks
│   ├── src/lib/              # Formatting, errors, theme, diffs and utilities
│   └── e2e/                  # Playwright browser tests and fixtures
├── src-tauri/               # Rust Tauri desktop shell and sidecar packaging
│   ├── src/                  # Tauri entry, commands and sidecar supervisor
│   ├── capabilities/         # Tauri permissions
│   ├── icons/                # Desktop icons
│   └── binaries/             # Built sidecar placement, usually generated
├── scripts/                  # Build, smoke, discovery, benchmark and notice scripts
├── examples/                 # Recipes, sample datasets and scenario fixtures
├── docs/                     # Product, workflow, release and design documentation
├── .github/workflows/        # CI, discovery and desktop bundle workflows
├── .planning/                # GSD project state, requirements, phases and codebase maps
├── go.mod                    # Go module and backend dependencies
├── package.json              # Root npm workspace/tooling configuration
├── Cargo.toml                # Repository-level Rust manifest if applicable
├── Makefile                  # Common build/test/lint/benchmark commands
└── README.md                 # Product and development entry documentation
```

## Directory Purposes

**`src/backend/`:**
- Purpose: Contains the complete Go application and reusable backend packages.
- Contains: CLI dispatch, HTTP IPC server, domain models, SQLite persistence, DuckDB processing, imports/exports, workflow execution, automation, assistance, and tests.
- Key files: `src/backend/main.go`, `src/backend/server/server.go`, `src/backend/store/store.go`, `src/backend/duckdb/store.go`.

**`src/backend/server/`:**
- Purpose: Owns the authenticated HTTP API and application-level orchestration.
- Contains: `handlers_*.go` resource handlers, `server.go` lifecycle/auth/error handling, run/automation helpers, and extensive integration tests.
- Key files: `src/backend/server/handlers.go`, `src/backend/server/handlers_datasets.go`, `src/backend/server/handlers_workflows.go`, `src/backend/server/handlers_runs.go`.

**`src/backend/domain/`:**
- Purpose: Defines serializable business entities shared across backend packages.
- Contains: Project, dataset, workflow, step, run, artifact, issue, binding, correction, and automation types.
- Key files: `src/backend/domain/project.go`, `src/backend/domain/dataset.go`, `src/backend/domain/workflow.go`, `src/backend/domain/run.go`.

**`src/backend/store/`:**
- Purpose: Provides the SQLite metadata/control plane.
- Contains: schema initialization/migrations, CRUD, version history, workflow edits, automation records, and event/run persistence.
- Key files: `src/backend/store/store.go`, `src/backend/store/contracts.go`, `src/backend/store/versions.go`, `src/backend/store/automation_jobs.go`.

**`src/backend/duckdb/`:**
- Purpose: Provides disk-backed tabular execution and query primitives.
- Contains: import views, Parquet snapshotting, transforms, checks, profiles, grid queries, SQL expressions, resource budgets, UDFs, and tests.
- Key files: `src/backend/duckdb/store.go`, `src/backend/duckdb/transform.go`, `src/backend/duckdb/grid_query.go`, `src/backend/duckdb/budget.go`.

**`src/ui/src/`:**
- Purpose: Implements the interactive desktop frontend.
- Contains: application composition, views, reusable components, feature API modules, stores, hooks, types, and utility libraries.
- Key files: `src/ui/src/main.tsx`, `src/ui/src/App.tsx`, `src/ui/src/views/WorkspaceView.tsx`, `src/ui/src/api/index.ts`.

**`src/ui/src/views/`:**
- Purpose: Holds screen-level and feature-level UI.
- Contains: home/workspace screens, workflow editor, dataset explorer, profiling, transforms, charts, grids, runs, automation, recipes, and corrections.
- Key files: `src/ui/src/views/HomeView.tsx`, `src/ui/src/views/WorkspaceView.tsx`, `src/ui/src/views/WorkflowView.tsx`, `src/ui/src/views/DatasetExplorer.tsx`.

**`src/ui/src/components/`:**
- Purpose: Holds reusable presentation and interaction components shared across views.
- Contains: layout, sidebar, dialogs, import UI, run summaries, contract editors, health/status, notifications, and workflow building blocks.
- Key files: `src/ui/src/components/Layout.tsx`, `src/ui/src/components/ProjectSidebar.tsx`, `src/ui/src/components/ToastProvider.tsx`.

**`src/ui/src/store/`:**
- Purpose: Holds client-side resource state and API-backed actions.
- Contains: project, dataset, workflow, and tab stores plus unit tests.
- Key files: `src/ui/src/store/projectStore.ts`, `src/ui/src/store/datasetStore.ts`, `src/ui/src/store/workflowStore.ts`, `src/ui/src/store/tabStore.ts`.

**`src-tauri/`:**
- Purpose: Provides the native desktop host and packages the Go backend sidecar.
- Contains: Tauri lifecycle, shell supervision, commands, permissions, platform configuration, icons, and generated schemas.
- Key files: `src-tauri/src/lib.rs`, `src-tauri/src/sidecar.rs`, `src-tauri/src/commands.rs`, `src-tauri/tauri.conf.json`.

**`examples/`:**
- Purpose: Provides reproducible sample inputs, recipes, expected outputs, and scenario cases.
- Contains: contacts, inventory, orders, reconciliation, support, and step-lab fixtures.
- Key files: `examples/monthly-customers.recipe.yaml`, `examples/sample-reconciliation/reconciliation.recipe.yaml`, `examples/step-lab/`.

**`.planning/`:**
- Purpose: Stores GSD project context and generated planning artifacts.
- Contains: project requirements/state, roadmap, phase plans/summaries/verifications, and codebase analysis documents.
- Key files: `.planning/PROJECT.md`, `.planning/ROADMAP.md`, `.planning/codebase/ARCHITECTURE.md`, `.planning/codebase/STACK.md`.

## Key File Locations

**Entry Points:**
- `src/backend/main.go`: Go desktop sidecar and headless CLI dispatcher.
- `src/ui/src/main.tsx`: React/Vite frontend entry.
- `src-tauri/src/main.rs`: Native executable entry.
- `src-tauri/src/lib.rs`: Tauri builder, plugin setup, sidecar startup, and command registration.

**Configuration:**
- `go.mod`: Go version and backend dependencies.
- `src/ui/package.json`: Frontend scripts and dependencies.
- `src/ui/vite.config.ts`: Vite configuration.
- `src/ui/tsconfig.json` and `src/ui/tsconfig.node.json`: TypeScript configuration.
- `src-tauri/Cargo.toml`: Rust/Tauri dependencies.
- `src-tauri/tauri.conf.json`: Desktop, sidecar, CSP, and bundle configuration.
- `Makefile`: Repository build, test, lint, database, and benchmark commands.

**Core Logic:**
- `src/backend/server/`: API orchestration and use-case boundary.
- `src/backend/store/`: Metadata persistence.
- `src/backend/duckdb/`: Tabular data plane.
- `src/backend/workflow/` and `src/backend/transform/`: workflow/step execution logic.
- `src/ui/src/views/WorkflowView.tsx` and `src/ui/src/views/WorkspaceView.tsx`: primary frontend workbench composition.

**Testing:**
- `src/backend/**/*_test.go`: Go unit, integration, property, and scenario tests colocated with packages.
- `src/ui/src/**/*.test.ts` and `src/ui/src/**/*.test.tsx`: Vitest unit/component tests colocated with source.
- `src/ui/e2e/`: Playwright end-to-end tests and shared fixtures.
- `.github/workflows/ci.yml`: automated backend/frontend verification entry points.

## Naming Conventions

**Files:**
- Go production files use lowercase snake-like names such as `handlers_datasets.go`, `workflow_edits.go`, and `grid_query.go`; tests use `_test.go`.
- React/TypeScript components and views use PascalCase such as `WorkspaceView.tsx` and `ProjectSidebar.tsx`.
- TypeScript utility/API/store modules use camelCase such as `projectStore.ts`, `useRunStream.ts`, and `apiError.test.ts`.
- Feature-specific tests use the source name plus `.test.ts`/`.test.tsx`; E2E tests use `.spec.ts`.

**Directories:**
- Go packages are lowercase nouns by responsibility: `server`, `store`, `duckdb`, `importer`, `workflow`.
- UI feature subdirectories are lowercase, with `__tests__` for grouped tests and nested feature folders such as `views/workflow/`.
- Examples are grouped by sample domain and scenario.

## Where to Add New Code

**New Feature:**
- Backend API orchestration: add or extend a focused handler in `src/backend/server/`, register the route in `src/backend/server/handlers.go`, and place reusable logic in the appropriate package rather than embedding it in the handler.
- Backend tests: colocate package tests in `src/backend/<package>/*_test.go`; use `src/backend/server/` for endpoint and lifecycle integration tests.
- Frontend feature: add API calls under `src/ui/src/api/`, state actions under the relevant `src/ui/src/store/`, and screen/feature UI under `src/ui/src/views/` or `src/ui/src/components/`.

**New Component/Module:**
- Reusable UI: `src/ui/src/components/`.
- Screen-level UI: `src/ui/src/views/`.
- Workflow-specific UI: `src/ui/src/views/workflow/`.
- Backend domain type: `src/backend/domain/`.
- Backend reusable service: the closest existing package, such as `src/backend/importer/`, `src/backend/transform/`, `src/backend/duckdb/`, or `src/backend/store/`.

**Utilities:**
- Shared frontend helpers: `src/ui/src/lib/` or a feature-local utility beside its consumers.
- Shared backend helpers: the owning backend package; avoid creating a catch-all package when a domain-specific package exists.
- Build/release utilities: `scripts/` and, for common developer commands, `Makefile`.

## Special Directories

**`src-tauri/binaries/`:**
- Purpose: Holds platform-named compiled Go sidecars consumed by Tauri.
- Generated: Yes, by `scripts/build-sidecar.mjs`/desktop build workflows.
- Committed: Placeholder files may be committed; built binaries are build artifacts and should not be treated as source.

**`src-tauri/gen/`:**
- Purpose: Tauri-generated schemas and platform capability metadata.
- Generated: Yes.
- Committed: Present in the repository; update through the Tauri tooling rather than hand-editing generated output.

**`target/` and `node_modules/`:**
- Purpose: Rust/Go build outputs and npm-installed dependencies.
- Generated: Yes.
- Committed: No; do not add application source there.

**`.testing-results/`:**
- Purpose: Local logs and reports from fuzzing, mutation, property, and parity tests.
- Generated: Yes.
- Committed: Treat as generated test output; preserve source configuration and tests instead.

**`.planning/phases/`:**
- Purpose: Phase-specific plans, summaries, reviews, and verification artifacts.
- Generated: By GSD workflows.
- Committed: Yes as project planning artifacts; code changes belong under `src/`, not here.

---

*Structure analysis: 2026-12-14*
