<!-- generated-by: gsd-doc-writer -->
# @datamancer/ui

The Datamancer UI is the React frontend for the local-first data workbench, rendered in the Tauri desktop application.

Part of the [Datamancer](../../README.md) monorepo.

## Installation

This workspace is private and is installed through the repository root workspace:

```bash
npm install
```

## Usage

From the repository root, start the complete Tauri desktop application (including the Go sidecar):

```bash
npm run dev
```

For UI-only development, start Vite directly for this workspace:

```bash
npm run dev --workspace=src/ui
```

This serves the React application with hot reload, without the Tauri shell. The application mounts from [`src/ui/src/main.tsx`](src/main.tsx) and opens on the home screen before transitioning to a project workspace.

## Workspace scripts

Run these commands from the repository root with `--workspace=src/ui`, or change into `src/ui` and omit the workspace flag.

| Command | Result |
|---|---|
| `npm run build --workspace=src/ui` | Type-checks and creates the Vite production bundle. |
| `npm run preview --workspace=src/ui` | Serves the built Vite bundle for local inspection. |
| `npm run test --workspace=src/ui` | Runs the Vitest unit test suite. |
| `npm run e2e --workspace=src/ui` | Runs the Playwright end-to-end suite. |
| `npm run lint --workspace=src/ui` | Runs TypeScript checks and Oxlint against the UI and E2E sources. |

The corresponding root commands are `npm test` and `npm run lint`; both delegate to this workspace. The root `npm run build` and `npm run dev` commands build and run the complete Tauri application rather than only the UI.

## API and module map

The UI is an application workspace rather than a published package, so it does not expose a consumer-facing npm API. Its main boundaries are:

- [`src/App.tsx`](src/App.tsx) — top-level home/workspace navigation and global providers.
- [`src/views/`](src/views/) — primary screens, including workflows, datasets, profiles, charts, and transforms.
- [`src/components/`](src/components/) — reusable interface components.
- [`src/api/`](src/api/) — typed calls to backend operations.
- [`src/store/`](src/store/) — Zustand client state stores.
- [`src/hooks/`](src/hooks/) and [`src/lib/`](src/lib/) — reusable hooks and utilities.

See [`docs/frontend/overview.md`](../../docs/frontend/overview.md) for the detailed relationships between these modules.

## Development

See [`docs/guides/development.md`](../../docs/guides/development.md) for prerequisites, desktop-vs-UI run modes, and repository-wide development commands.
