# Refinery

> *Clean messy data once. Replay it forever.*

Refinery is a **local-first data workbench** for exploring, cleaning, and transforming tabular data.
Import files or database tables, inspect data quality, and save repeatable steps as a **Workflow**. Work interactively in the desktop app, process matching files in a watched folder, or run a recipe from a terminal or CI job.

[Features](#features) · [Try a sample](#try-it) · [Automation](#automate-recurring-runs) · [Headless runs](#headless-runs) · [Build from source](#quick-start) · [Roadmap](#roadmap)

> Workflows are ordered lists of saved steps. Imports become immutable Parquet
> snapshots; DuckDB runs transforms, profiles and exports against them. The runner
> checks each input's schema and reports drift on rerun. See [resource limits](#resource-limits)
> for data sizes and the [roadmap](docs/ROADMAP.md) for what's next.

---

## Try it

Open **Refinery → Open sample** to try the guided [monthly orders workflow](examples/sample-orders/README.md).
The sample comes with a 12-step cleanup, a price list to join, and next month's export. The home screen also offers
[contact list cleanup](examples/sample-contacts/README.md), a [stock reorder report](examples/sample-inventory/README.md)
and a [bank statement reconciliation](examples/sample-reconciliation/README.md).

![Refinery home screen with the built-in sample projects](docs/screenshots/sample-gallery.png)

Run the orders workflow, then switch to **Result** to see its output. The first export goes from 39 rows to 30.
Use **Runs** to compare it with the next month's run or save a self-contained HTML report. In **Recipe → Versions**,
compare an earlier YAML recipe with the current one or restore it as a new version.

![Monthly orders workflow with all 12 steps applied and the 30-row result](docs/screenshots/workflow.png)

[Screenshot: YAML version comparison and restore](docs/screenshots/recipe-versions.png)

## Automate recurring runs

In a workflow, open **Automate** and choose an inbox folder and filename pattern, such as `incoming-*.{csv,json,parquet}`. Run when
new files arrive, or check the folder on a schedule using a preset or a five-field cron expression in local time.
Existing files are skipped when you set up the inbox. **Run now** checks for new, settled files; use **Inbox jobs** to retry a specific attempt or approve a column mapping. An interrupted job never retries on its own. Check whether its output was published before retrying.

Refinery identifies a file version by its path, size, and modification time. It waits at least three seconds after the last modification. For reliable hand-off, write elsewhere on the same filesystem and rename the finished file into the inbox. After downtime, missed schedule times produce one catch-up scan, not separate runs at each missed time. Nonexistent local times are skipped at the spring clock change; repeated local times can each trigger a check in autumn, but a file version is not processed twice.

Automations use the workflow's selected reference datasets. Optionally write CSV, XLSX, or Parquet to a separate directory, with `{input}` or a date in the filename. Existing output is never overwritten: select a different destination or move the existing file before retrying. Publishing without replacement requires a destination filesystem that supports hard links.

![Automate inspector with a saved daily inbox schedule and a Run now button](docs/screenshots/automation.png)

The desktop checks while the app is open. To use those same settings without a window, close the app and run
`refinery-backend automate` against its data directory (`REFINERY_DATA_DIR`, default `~/.refinery`). Each data
directory allows one writer: the desktop, automation worker, headless run, and restore command refuse to open a
directory that's already in use. Stop the other process or use a different directory. Don't remove the internal
`.refinery-writer.lock` file; its presence doesn't mean a writer is active. For an independently managed job,
export a recipe and run it from your OS scheduler or CI.

## Headless runs

`workflow.v1` is the only supported recipe format. These YAML recipes run without the desktop app, using the same engine and column-matching rules:

```bash
refinery-backend run --recipe examples/monthly-customers.recipe.yaml \
  --input examples/monthly-customers-next.csv --out clean.csv --fail-on-drift
```

It keeps its own data directory (`~/.refinery-cli`, or `--data-dir`) so contracts, drift baselines and the step cache persist between runs. Supply the primary file as `--input FILE` and each named reference as `--input NAME=FILE`, for example `--input prices=prices.csv`.

If the recipe omits `inputs:` or leaves the primary input's columns unspecified, the first run captures its schema. Use a representative first file: later runs with the same recipe name, input key and data directory reuse that contract. Renaming a required column can then exit `2` rather than failing inside a step. Explicit recipe columns override the captured schema.

For a database destination, use `--target-file target.json` instead of `--out`. For example,
`{"type":"sqlite","filePath":"clean.db","table":"customers"}` creates or replaces the `customers` table.
Use `type: "postgres"` or `"mysql"` with a `dsn` and `table` for a server database; keep files containing credentials private.
`--report run-{yyyy-mm-dd}.html` writes a run report, including for rejected runs.

Exit codes: `0` success, `1` failure, `2` needs a column mapping decision, `3` rejected by a data check or by
`--fail-on-drift`, `64` invalid CLI arguments. Exit `3` leaves the destination and previous baseline untouched.
Drift is advisory without `--fail-on-drift`. In **Contract**, set an emptied-values limit (`max_emptied` on a recipe
column) to fail when the run reports more newly emptied values than allowed. This uses per-step net null increases,
not a count of distinct rows affected.

### Resource limits

Refinery processes snapshot-backed data in DuckDB, which can spill to disk for supported operations. At startup the
backend sizes its engine from the host and logs the result (`engine budget: …`): a quarter of physical memory
(256 MiB–8 GiB), half the CPUs (2–8 threads) and half the free disk space under the data directory for spill files
(1–64 GiB). These are cooperative limits, not an OS-level cap. Override them with `REFINERY_DUCKDB_MEMORY` (e.g.
`4GB`), `REFINERY_DUCKDB_THREADS` and `REFINERY_DUCKDB_SPILL`.

Reference measurement (Linux, 16 CPUs, 27 GB RAM, NVMe): a 1.3 GB, 20M-row CSV ran import, trim, lowercase, a full sort,
deduplication, group-by and export headlessly in about 34 s. On that snapshot, the first grid page took about 0.9 s
for a numeric sort or filter and 2.2 s for free-text search across all columns. These are measurements, not size or
speed guarantees. Reproduce them with `make bench-large` (`REFINERY_BENCH_ROWS` changes the size). Allow disk
space for snapshots, intermediate results and spill; the amount depends on the recipe and data.

Back up and restore: `refinery-backend restore <archive>` restores a backup from the app's sidebar into an empty data directory (`REFINERY_DATA_DIR`, default `~/.refinery`) while the app is closed. If the restore process is interrupted before it finishes publishing, rerun the restore against the same data directory; it rolls back the unfinished attempt before retrying. Do not remove the restore files manually.

`refinery-backend restore --verify <archive>` checks archive integrity, SQLite integrity and the presence of archived snapshots referenced by the database. It does not scan Parquet contents or verify snapshots outside the data directory. Invalid archives are rejected before publishing restored data.

## Architecture

```
src/
  ui/          TypeScript + React (Tauri frontend)
  backend/     Go — business logic, file I/O, ordered step execution
src-tauri/     Tauri (Rust) — OS shell, IPC bridge, native windows
```

> **Note:** Tauri requires its Rust crate at `src-tauri/` (CLI convention).  
> Architecture docs refer to this layer as `src/tauri/`.

### IPC flow

```
React UI  ──invoke()──▶  Tauri command  ──HTTP──▶  Go sidecar (localhost)
```

The Go backend binds to a random loopback port and hands the Tauri shell the port and a fresh per-launch token. The shell proxies backend calls with that token; the frontend also authenticates its live event stream. SQLite holds workflow, run, and dataset metadata; tabular snapshots live in Parquet.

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
make test-db         # Database exporter tests against MySQL and Postgres (needs Docker)
make bench-large     # Opt-in large-data benchmark (see Resource limits)
```

### Production build

```bash
npm run build        # Rebuilds the Go sidecar, then bundles the Tauri app
```

Linux produces a `.deb`. The [native bundle workflow](.github/workflows/desktop-bundles.yml) is configured for
macOS ARM64 DMG and Windows x64 NSIS candidates; see [release checks](docs/RELEASE-CHECKS.md) for build requirements.
These candidates are not signed production releases and do not auto-update.

---

## Project Structure

```
src/
  backend/
    domain/      Core types: Dataset, Workflow, Step, Run, Binding, Issue, Artifact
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
    automation/  Inbox matching and cron schedules
    backup/      Data-directory archives and restore
    report/      Standalone HTML run reports
    samples/     Embedded projects and data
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
| **Dataset** | Immutable snapshot of tabular data |
| **Step** | A single transformation (filter, rename, parse, …) |
| **Workflow** | Ordered steps and their input contracts |
| **Run** | One execution of a Workflow against its bound inputs |
| **Schema Binding** | Mapping that reconciles a new file's columns to a saved Workflow's schema |
| **Issue** | Auto-detected data quality problem with a suggested fix |
| **Artifact** | A result attached to a run, such as its output dataset |
| **Recipe** | YAML serialisation of a Workflow for sharing or version control |

---

## Features

| Area | Available today |
|---|---|
| **Import** | CSV, TSV, XLSX, JSON, and Parquet; SQLite, MySQL, and PostgreSQL tables or queries. Preview worksheet selection and delimited-file options before saving a snapshot in a project or workflow. |
| **Export** | CSV, XLSX, Parquet, or a table in SQLite, MySQL, or PostgreSQL. A database export creates or replaces the named table. The headless runner also supports dated file and report names. |
| **Profile and visualize** | Column types and patterns, null and distinct rates, numeric summaries and percentiles, top values, string lengths, duplicate rows, candidate keys, and suggested fixes. Charts include histograms, categorical counts, and date distributions. |
| **Explore data** | Paged grid with search, filters, sorting, column pinning, arrow-key navigation, full cell values (including JSON), and compact rows. Turn grid filters or sorting into reusable steps. |
| **Build workflows** | Save ordered steps, insert or drag to reorder them, and inspect data before or after a step. Preview a step's edits and check the final row count and schema before toggling it. The original data stays unchanged. |
| **Rerun safely** | Remember one primary input and named reference inputs. Contracts define column types, required fields, and aliases; uncertain mappings require review. Compare schema, values, and statistics against prior successful runs and configure drift handling per column. |
| **Inspect runs** | Live progress, check results, input mappings, step counts, and side-by-side comparisons. Replay a successful run with its captured recipe and input snapshots. Reusable report templates render inline or export to HTML. |
| **Share and version** | Import and export `workflow.v1` YAML recipes. Compare saved recipe revisions and restore one as a new revision without rewriting run history. Revision numbers track edits, not the recipe file format. Use named references to make recipes portable. |
| **Automate** | Watch an inbox pattern or use presets and five-field cron schedules in local time. Review recent activity, write templated output files, and run with no window via `refinery-backend automate`. Run standalone recipes from a shell, an OS scheduler, or CI. |
| **Manage projects and storage** | Project and run overviews, samples, themes, disk-usage warnings, cleanup previews, backup archives, and CLI restore. Cleanup keeps run inputs, outputs, and check evidence; deleted intermediates are recoverable only from an earlier backup. |

### Step catalog

- **Text cleanup:** trim, lowercase, uppercase, title case, find/replace, fill blanks, and map values with suggested groups for similar spellings.
- **Parsing and extraction:** parse dates, numbers, currency, booleans, and JSON; extract domains or regex matches; split text; validate email addresses, URLs, or regex patterns.
- **Reshape:** filter, deduplicate, sort, slice, select/drop/reorder columns, rename, and cast. Join on keys (inner or left) or union by column name.
- **Summarize:** group and calculate counts, distinct counts, sums, averages, minima, and maxima. Pivot explicit categories into named columns so missing categories don't change the schema.
- **Compute:** build derived columns with the expression language, or write a SQL step against `input` in an isolated DuckDB sandbox without file or network access.
- **Enforce quality:** stop a run on duplicate keys, insufficient fill rate, row-count bounds, or an exceeded emptied-values limit. Headless runs can also refuse to publish on input drift.

## Roadmap

The core cleanup and rerun features from phases 1–9 are shipped. Distribution is the unfinished item: Linux `.deb` packaging is smoke-tested, but macOS ARM64 and Windows x64 bundle candidates still need on-platform verification. Signing, macOS notarization, and auto-update require release credentials and an update endpoint.

| Status | Roadmap item | Scope |
|---|---|---|
| Next | [10. Release readiness](docs/ROADMAP.md#phase-10--release-readiness) | Clean-machine installation checks and signed, verifiable upgrades. |
| Implemented | [11. Reliable unattended runs](docs/ROADMAP.md#phase-11--reliable-unattended-runs) | Single-writer protection, durable inbox jobs, explicit retry, and collision-safe publishing. |
| Implemented | [12. Reproducibility and retention](docs/ROADMAP.md#phase-12--reproducibility-and-retention) | Recorded recipes and snapshots, replay, and confirmed cleanup previews. |
| Implemented | [13. Better imports and review](docs/ROADMAP.md#phase-13--better-imports-and-review) | Import previews, an inbox mapping review, and check diagnostics. |
| Implemented | [14. Report templates and inline reports](docs/ROADMAP.md#phase-14--report-templates-and-inline-reports) | Reusable reports for exact snapshots and completed runs, inline and standalone. |
| Implemented | [15. Suggested fixes and cleanup presets](docs/ROADMAP.md#phase-15--suggested-fixes-and-cleanup-presets) | Engine-backed previews and explicitly mapped presets that become editable workflow steps. |
| On hold | [16. Plugin architecture](docs/ROADMAP.md#phase-16--plugin-architecture-on-hold) | Pilot one isolated, versioned extension with explicit permissions and desktop/CLI parity. |
| Implemented | [17. Reconciliation walkthrough](docs/ROADMAP.md#phase-17--reconciliation-walkthrough) | A bank statement and ledger sample with known exceptions, on desktop and CLI. |
| Implemented | [18. Repeatable keyed corrections](docs/ROADMAP.md#phase-18--repeatable-keyed-corrections) | An `apply_corrections` step driven by a bound corrections snapshot. |
| No-go | [19. JSON Lines import](docs/ROADMAP.md#phase-19--json-lines-import) | Deferred until a representative producer and fixture exist. |
| In progress | [Audit shortlist](docs/ROADMAP.md#audit-shortlist-2026-12) | Hardening from the 2026-12 code and UX review. |

The [reviewed backlog](docs/ROADMAP.md#reviewed-backlog-not-scheduled) and [new ideas](docs/ROADMAP.md#new-ideas-to-explore) are not yet scheduled: new import/export adapters, recipe chaining, and regression and Monte Carlo steps.

See the [detailed roadmap](docs/ROADMAP.md) for completed phases, dependencies, and acceptance criteria, and [release checks](docs/RELEASE-CHECKS.md) for package and recipe parity verification.
