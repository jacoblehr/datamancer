---
last_mapped_commit: a5f8fe050a6d71823e4e6bc631a66f9074c1ba8d
last_mapped_at: 2026-12-14
---
# Codebase Concerns

**Analysis Date:** 2026-12-14

## Tech Debt

**Large UI components:**
- Issue: Core views remain large and mix orchestration, state, and presentation, increasing regression risk and making accessibility changes difficult.
- Files: `src/ui/src/views/TransformView.tsx`, `src/ui/src/views/GridView.tsx`, `src/ui/src/views/WorkflowView.tsx`, `src/ui/src/views/ChartView.tsx`, `src/ui/src/views/WorkspaceView.tsx`
- Impact: Changes require broad browser coverage; pure logic and UI behavior are harder to test independently.
- Fix approach: Extract only cohesive operation, toolbar, grid-control, and chart seams; preserve public props and add focused tests for extracted logic.

**Duplicated execution engines:**
- Issue: The in-memory transform/profiler implementation remains alongside the DuckDB execution path as a parity oracle.
- Files: `src/backend/transform/transform.go`, `src/backend/profiler/profiler.go`, `src/backend/duckdb/transform.go`, `src/backend/duckdb/profile.go`
- Impact: Every semantic change can require synchronized implementations and increases maintenance and drift cost.
- Fix approach: Keep the oracle while SQL forms evolve, but expand parity tests and remove it only after a deliberate compatibility decision.

**Complex command and orchestration paths:**
- Issue: Several backend and UI workflows still have high branching and responsibility density despite earlier extractions.
- Files: `src/backend/main.go`, `src/backend/transform/transform.go`, `src/backend/store/store.go`, `src/backend/server/handlers_runs.go`, `src/ui/src/views/TransformView.tsx`
- Impact: Error paths, cancellation, and platform-specific behavior are easy to miss during modifications.
- Fix approach: Prefer small helpers around command dispatch, validation, and rendering modes; use existing contract, race, and end-to-end tests as safety nets.

## Known Bugs

**Backup verification is metadata-level for Parquet snapshots:**
- Symptoms: `Verify` checks SQLite integrity and snapshot path existence, but does not read each referenced Parquet file.
- Files: `src/backend/backup/backup.go`
- Trigger: A backup can contain a present but unreadable or semantically damaged snapshot.
- Workaround: Use the normal import/run or restore path to exercise snapshots; keep deep Parquet verification as an opt-in follow-up.

**Background refresh failures can be represented as empty data:**
- Symptoms: Some UI refresh failures replace previously loaded collections with `[]`, while other stores retain stale data silently.
- Files: `src/ui/src/store/datasetStore.ts`, `src/ui/src/store/projectStore.ts`, `src/ui/src/store/workflowStore.ts`
- Trigger: A background API request rejects during refresh.
- Workaround: Retry the operation or reload the workspace; distinguish error, stale, and genuinely empty states in the stores.

## Security Considerations

**Assistant CLI isolation is weaker for Codex:**
- Risk: The assistant can send user-provided workflow context to an external CLI, and the Codex invocation retains a shell-capable read-only sandbox.
- Files: `src/backend/assist/provider.go`, `src/backend/server/handlers_assist_ai.go`, `docs/ROADMAP.md`
- Current mitigation: Requests are time-bounded, executed in an empty temporary directory, Claude tools are disabled, Codex uses read-only/ephemeral mode, and API errors scrub keys and bound length.
- Recommendations: Make the trust boundary explicit in UI/docs, minimize sensitive prompt data, and validate the exact CLI sandbox behavior on supported platforms before enabling it by default.

**Loopback IPC security depends on launch-token handling:**
- Risk: Any local process that obtains the per-launch token can call the backend; WebSocket authentication uses a subprotocol because browsers cannot set headers.
- Files: `src/backend/server/auth.go`, `src/backend/server/main.go`, `src-tauri/src/sidecar.rs`, `src-tauri/src/commands.rs`
- Current mitigation: Cryptographically random tokens, constant-time comparison, exact loopback Host checks, bearer authentication, and restricted release CSP.
- Recommendations: Keep the token out of logs and crash reports, retain exact-host validation, and include packaged-platform IPC checks in release testing.

**Archive restore accepts external snapshot references without validating them:**
- Risk: Database records with absolute snapshot paths are skipped during archive verification, so a restored archive may not contain all data the metadata references.
- Files: `src/backend/backup/backup.go`, `src/backend/domain/dataset.go`
- Current mitigation: Normal relative snapshot paths must exist; archive entries are restricted to the database and top-level Parquet files; restore is staged and marker-protected.
- Recommendations: Report external references explicitly during verification and offer an opt-in policy to reject incomplete backups.

## Performance Bottlenecks

**Fixed resource budgets can be unsuitable for constrained deployments:**
- Problem: DuckDB memory, thread, and spill limits are derived from host probes and configured defaults rather than consistently from container or process limits.
- Files: `src/backend/duckdb/budget.go`, `src/backend/sysinfo/sysinfo.go`, `src/backend/sysinfo/memory_linux.go`, `src/backend/sysinfo/memory_darwin.go`, `src/backend/sysinfo/windows.go`
- Cause: Host-visible RAM and disk may differ from the resources available to the application.
- Improvement path: Detect cgroup/process limits where available, expose effective budgets in diagnostics, and benchmark representative large imports, joins, sorts, and exports.

**Repeated full-snapshot analytical scans:**
- Problem: Profiling, statistics, grid filtering, and some previews issue multiple DuckDB scans over immutable snapshots.
- Files: `src/backend/duckdb/profile.go`, `src/backend/duckdb/stats.go`, `src/backend/duckdb/grid_query.go`, `src/backend/duckdb/preview.go`
- Cause: Independent queries favor simple bounded responses but repeat work on large datasets.
- Improvement path: Measure real workloads first, then reuse prepared intermediate results or combine compatible aggregates without weakening cancellation and byte budgets.

## Fragile Areas

**Crash recovery and restore publication:**
- Files: `src/backend/backup/backup.go`, `src/backend/main.go`, `src/backend/datalock/lock.go`
- Why fragile: Publication uses filesystem renames and a marker across multiple paths; simulated interruptions are covered, but power-loss and native-filesystem behavior are not fully exercised.
- Safe modification: Preserve the writer lock, marker lifecycle, database-after-snapshots ordering, and retry semantics; add failure-injection tests before changing publication.
- Test coverage: Strong unit/process simulation in `src/backend/backup/backup_test.go`; missing packaged macOS/Windows and real power-loss coverage.

**Cross-platform desktop shell:**
- Files: `src-tauri/src/lib.rs`, `src-tauri/src/sidecar.rs`, `src-tauri/src/commands.rs`, `src-tauri/tauri.conf.json`, `.github/workflows/desktop-bundles.yml`
- Why fragile: CI and browser tests are Linux-first; the browser harness simulates the Tauri bridge and does not exercise installed WebViews, native dialogs, or OS notifications.
- Safe modification: Keep sidecar handshake and shutdown behavior bounded; validate release CSP, paths, dialogs, restore, and automation on macOS and Windows before changing shell integration.
- Test coverage: Linux package smoke coverage exists in `scripts/smoke-linux-package.sh`; release-machine coverage remains deferred.

**SQL expression and identifier construction:**
- Files: `src/backend/duckdb/sqlexpr.go`, `src/backend/duckdb/expression_steps.go`, `src/backend/duckdb/checks.go`, `src/backend/duckdb/sqlstep.go`, `src/backend/sqlident/sqlident.go`
- Why fragile: User expressions are intentionally constrained through parsing and sandbox settings, while generated SQL still combines validated expressions, identifiers, paths, and query fragments.
- Safe modification: Route identifiers and literals through the existing quoting helpers, preserve expression-shape validation and DuckDB sandbox settings, and add a regression test for each new expression form.
- Test coverage: Extensive SQL and sandbox tests exist in `src/backend/duckdb/*_test.go`; new operations should include malformed-input and external-access cases.

**Error-state handling in UI polling and cleanup:**
- Files: `src/ui/src/hooks/useBackendEvents.ts`, `src/ui/src/store/workflowStore.ts`, `src/ui/src/components/BackendStatusBanner.tsx`, `src/ui/src/views/workflow/AutomationPanel.tsx`
- Why fragile: Some malformed events, background refresh failures, and unlisten failures are deliberately ignored to preserve the last screen state.
- Safe modification: Preserve stale data where useful, but surface persistent failures with a bounded status and keep cleanup idempotent.
- Test coverage: Unit coverage exists for selected stores/hooks; native event failure and long-lived stale-state behavior are not comprehensively tested.

## Scaling Limits

**Desktop-oriented local architecture:**
- Current capacity: The backend uses local SQLite metadata, immutable Parquet snapshots, one writer lock, and bounded DuckDB resources.
- Limit: Concurrent writers, multi-gigabyte transforms, and shared/network data directories are not established as supported workloads.
- Scaling path: Document supported dataset and concurrency limits, benchmark on release hardware, and avoid presenting host-only measurements as deployment guarantees.

## Dependencies at Risk

**Platform and toolchain dependencies:**
- Risk: The project pins a rapidly moving Go toolchain, TypeScript/Vite stack, Tauri 2, DuckDB bindings, and platform WebViews; compatibility is not equally verified across targets.
- Impact: A dependency or WebView update can affect SQL behavior, bundling, CSP, or native IPC without Linux CI detecting it.
- Migration plan: Keep lockfiles and release artifacts reproducible, run `go vet`, `govulncheck`, `npm audit`, Rust tests, and packaged smoke tests, and validate upgrades on macOS and Windows before adoption.

## Missing Critical Features

**Native-platform release validation:**
- Problem: Installed macOS and Windows bundles are not exercised for sidecar startup, restore, automation, themes, dialogs, and resource limits.
- Blocks: Confidence in the supported desktop distribution beyond Linux.

**Deep backup verification:**
- Problem: There is no fast opt-in command that reads every archived Parquet snapshot and reports data-level corruption.
- Blocks: Strong assurance that a backup is usable when metadata and file presence checks pass.

## Test Coverage Gaps

**Power-loss and filesystem publication behavior:**
- What's not tested: Actual interruption or power loss across restore renames and cleanup on native filesystems.
- Files: `src/backend/backup/backup.go`, `src/backend/backup/backup_test.go`
- Risk: A platform-specific rename or durability behavior could leave recovery markers or data in an unexpected state.
- Priority: Medium

**Native shell and assistive technology behavior:**
- What's not tested: Installed WebView behavior, native dialogs/notifications, and screen-reader interaction with the complex editors.
- Files: `src-tauri/src/commands.rs`, `src/ui/src/views/TransformView.tsx`, `src/ui/src/views/ProfileView.tsx`, `src/ui/src/views/workflow/AutomationPanel.tsx`
- Risk: Browser smoke tests can pass while packaged or accessibility-critical flows regress.
- Priority: Medium

---

*Concerns audit: 2026-12-14*
