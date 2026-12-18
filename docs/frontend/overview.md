<!-- generated-by: gsd-doc-writer -->
# Frontend component and view map

The Datamancer frontend is a React 19 application in [`src/ui`](../../src/ui), rendered inside the Tauri desktop shell. It is organized around a home screen, project workspaces, workflow workbenches, and standalone dataset exploration. Zustand stores hold client state, while typed API modules call the Go backend through Tauri IPC.

## Entry and application shell

- [`main.tsx`](../../src/ui/src/main.tsx) applies the saved theme and mounts `<App />` under `React.StrictMode`.
- [`App.tsx`](../../src/ui/src/App.tsx) owns the top-level `home`/`workspace` screen transition, project creation/import/sample flows, and global providers.
- [`ToastProvider.tsx`](../../src/ui/src/components/ToastProvider.tsx) supplies success/error/info notifications throughout the UI.
- [`BackendStatusBanner.tsx`](../../src/ui/src/components/BackendStatusBanner.tsx) surfaces backend restart/failure events from the Tauri shell.
- `App` also calls [`useBackendEvents`](../../src/ui/src/hooks/useBackendEvents.ts), which maintains the backend WebSocket event subscription used by run-related UI.

```text
Tauri webview
    │
    ▼
main.tsx ──► App.tsx ──► HomeView
                  │
                  └────► WorkspaceView
                              ├── ProjectSidebar
                              └── active tab
                                  ├── WorkflowView
                                  └── DatasetExplorer
```

## Main screens and navigation

### Home screen

[`HomeView.tsx`](../../src/ui/src/views/HomeView.tsx) lists saved projects and their overview data. Users can:

- create a new project;
- import a file by picker or drag-and-drop, creating a project and initial workflow;
- open a built-in sample project;
- search projects and delete projects;
- select Dark, Light, or system theme preferences.

`App` receives the screen-level callbacks and opens the selected project in `WorkspaceView`.

### Project workspace

[`WorkspaceView.tsx`](../../src/ui/src/views/WorkspaceView.tsx) is the project-level shell. It loads the active project, restores project-specific tabs, and provides:

- a resizable/collapsible project sidebar;
- tabs for workflows and datasets, with overflow handling;
- project rename and keyboard navigation (`Ctrl/Cmd+W`, `Ctrl/Cmd+K`/`P`, and `Ctrl/Cmd+Tab`);
- imports for data files, SQL sources, and YAML workflow recipes;
- tab-level dirty-state confirmation before closing unsaved workflow edits.

The workspace loads the project’s workflows and datasets whether or not the sidebar is visible. It shares those lists with the command palette and [`ProjectSidebar.tsx`](../../src/ui/src/components/ProjectSidebar.tsx), and uses the successful workflow list to discard restored tabs for deleted workflows. A failed request does not discard tabs. The sidebar filters the same lists and provides create, delete, import, and open actions.

### Workflow workbench

[`WorkflowView.tsx`](../../src/ui/src/views/WorkflowView.tsx) is the main pipeline editor. It coordinates workflow inputs, step selection/mutation, cursor-based materialization, runs, binding review, automation, and the current display mode.

Its primary areas are:

- **Pipeline/navigation:** [`StepStack.tsx`](../../src/ui/src/components/StepStack.tsx), workflow inputs, cursor bar, and run controls.
- **Data modes:** [`GridView.tsx`](../../src/ui/src/views/GridView.tsx) and [`ProfileView.tsx`](../../src/ui/src/views/ProfileView.tsx), which includes the distribution charts.
- **Editing:** [`TransformView.tsx`](../../src/ui/src/views/TransformView.tsx), replace-from-input editing, and step preview helpers under [`views/transform`](../../src/ui/src/views/transform).
- **Inspection and operations:** workflow inspector, binding review, run history/summary, automation panels, and sample checklist components.
- **Panel layout:** [`Layout.tsx`](../../src/ui/src/components/Layout.tsx) provides the reusable top-bar/left-center-right/bottom resizable workbench frame.

The transform editor keeps a local draft, reports dirty state to the tab store, and uses the workflow store/API to persist step changes. The preview hook scopes results to the current step, input dataset, and transform specification; a result from a different draft cannot enable Save. Clicking Preview replaces the pending automatic preview.

The Runs panel initially shows the 20 newest runs. **Load older runs** continues from the last displayed run, even if newer runs arrive, and makes comparisons available across the loaded pages. Active runs refresh individually without reloading history; starting or replaying a run refreshes the list from the newest page.

### Dataset explorer

[`DatasetExplorer.tsx`](../../src/ui/src/views/DatasetExplorer.tsx) is the standalone analysis surface for a raw dataset. Its tabs are:

- **Data:** [`GridView`](../../src/ui/src/views/GridView.tsx) renders the backend’s paged, sorted, and filtered rows directly in a native HTML table. The row and column virtualizers limit what is mounted, and cell selection uses the source row index and literal column name.
- **Profile:** progressive column cards and issue-focused filtering in [`ProfileView`](../../src/ui/src/views/ProfileView.tsx);
- **Charts:** distributions, missingness, patterns, and cardinality in [`ProfileCharts`](../../src/ui/src/views/charts/ProfileCharts.tsx) and [`views/charts`](../../src/ui/src/views/charts);

Changing the effective search, column filters, or sort resets to the first page before a request is sent. Search edits are debounced. While the grid fetches a new page, it keeps the previous page of the same dataset visible and reports the pending or failed request instead of labeling those rows as the new page. The loading indicator does not render placeholder cells for each column.

The explorer can create a cleaning workflow from the current dataset, or create one from a suggested profile fix.

## Reusable component layer

The shared components under [`src/ui/src/components`](../../src/ui/src/components) provide cross-screen behavior rather than owning a route:

- **Workspace structure:** `Layout`, `ProjectSidebar`, dialogs, import options, and storage status.
- **Workflow building blocks:** `StepStack`, `BindingReview`, `ContractEditor`, `WorkflowInspector`-adjacent panels, run summaries, health, and history components.
- **Data quality:** `IssueList`, `ColumnInspector`, `FixSuggestions`, and `SnapshotReport`.
- **Feedback and resilience:** `ToastProvider`, `BackendStatusBanner`, and `AutomationNotifier`.

Focused view-specific component groups live alongside their views, especially [`views/workflow`](../../src/ui/src/views/workflow), [`views/grid`](../../src/ui/src/views/grid), [`views/transform`](../../src/ui/src/views/transform), and [`views/charts`](../../src/ui/src/views/charts).

## State and API boundaries

```text
Views/components
      │
      ├── Zustand stores ──► cached UI/domain state
      │       ├── projectStore
      │       ├── datasetStore
      │       ├── workflowStore
      │       └── tabStore
      │
      └── typed API modules ──► api/index.ts ──► Tauri invoke_backend
                                                  │
                                                  ▼
                                             Go backend

Go backend events ──► useBackendEvents ──► subscribed run/automation UI
```

- [`projectStore.ts`](../../src/ui/src/store/projectStore.ts) owns project lists, the active project, and project workflow/dataset lists. It delegates persistence to `projectApi`, `workflowApi`, and `importApi`.
- [`datasetStore.ts`](../../src/ui/src/store/datasetStore.ts) caches dataset metadata and profiles by dataset ID and shares concurrent profile requests for the same dataset. Failed profile requests can be retried. Grid pages and loading/error state belong to the consuming views. The column inspector carries the dataset ID with the column name, so switching datasets never reuses a same-named column by accident.
- [`workflowStore.ts`](../../src/ui/src/store/workflowStore.ts) caches workflows by ID and wraps step load/add/update/remove/reorder operations.
- [`tabStore.ts`](../../src/ui/src/store/tabStore.ts) persists per-project open-tab sessions in local storage. Dirty flags remain transient and are used to guard tab closure/navigation.
- [`api/index.ts`](../../src/ui/src/api/index.ts) is the only low-level backend request boundary. `api()` invokes the Tauri `invoke_backend` command and normalizes failures as `ApiError`.
- [`api/project.ts`](../../src/ui/src/api/project.ts), [`api/workflow.ts`](../../src/ui/src/api/workflow.ts), and sibling modules expose typed domain operations. Workflow APIs cover materialization, runs, binding, automation, import/export, and dataset export.
- [`types/index.ts`](../../src/ui/src/types/index.ts) defines the shared frontend domain model, including projects, datasets, workflow steps, contracts, cursors, runs, and profiles.

## Tests and verification points

The UI uses Vitest for unit/component tests and Playwright for end-to-end coverage. Commands are defined in [`src/ui/package.json`](../../src/ui/package.json):

```bash
npm run test --workspace=src/ui
npm run e2e --workspace=src/ui
npm run lint --workspace=src/ui
```

Test locations mirror the component boundaries:

- Store behavior: [`src/ui/src/store/__tests__`](../../src/ui/src/store/__tests__).
- API error and workflow behavior: [`src/ui/src/api/__tests__`](../../src/ui/src/api/__tests__).
- Shared components: [`src/ui/src/components/__tests__`](../../src/ui/src/components/__tests__).
- Hooks and data utilities: [`src/ui/src/hooks/__tests__`](../../src/ui/src/hooks/__tests__) and [`src/ui/src/lib`](../../src/ui/src/lib).
- View logic: [`src/ui/src/views`](../../src/ui/src/views), including grid, chart, transform, workflow, and profile tests.
- User journeys: [`src/ui/e2e`](../../src/ui/e2e), covering layout, sample setup, audit, assistance, scan drafts, fixes, CSP, and SQL-expression flows.

When changing a view, start with its local tests and the relevant store/API tests; use the Playwright specs when the change affects navigation, importing, tab layout, or an end-to-end workflow.

Open UX findings (defects, friction and proposed redesigns) are tracked in the [desktop UX backlog](ux-backlog.md).
