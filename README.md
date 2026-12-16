# Datamancer

> *Clean messy data once. Replay it forever.*

Datamancer is a local-first desktop app and command-line runner for people who clean the same exports every week or month.
Save the cleanup steps once, rerun them on the next file, see what changed, and leave the source data untouched.
Operations and finance teams review and rerun workflows in the desktop app; analysts and data engineers version the same
YAML recipe and run it from a terminal or CI.

**Release status:** build from source. Linux `.deb` packaging has an automated smoke test; macOS ARM64 and Windows x64
bundles still need installed-app checks. There are no signed releases or automatic updates yet.

[Try a sample](#try-it) · [Features](#features) · [Automation](#automate-recurring-runs) · [Headless runs](docs/guides/headless.md) · [Build from source](#build-from-source) · [Roadmap](docs/ROADMAP.md)

## Try it

Open **Datamancer → Open sample** for the guided [monthly orders workflow](examples/sample-orders/README.md): a 12-step
cleanup, a price list to join, and next month's export. Run it, switch to **Result**, then use **Runs** to compare it
with the next month's run. The home screen also offers [contact cleanup](examples/sample-contacts/README.md),
[stock reorder](examples/sample-inventory/README.md), [bank reconciliation](examples/sample-reconciliation/README.md)
and [support triage](examples/sample-support/README.md). The [Step Lab](examples/step-lab/README.md) has a runnable
lesson for every step.

![Monthly orders workflow with all 12 steps applied and the 30-row result](docs/screenshots/workflow.png)

## Features

| Area | Available today |
|---|---|
| **Import** | CSV, TSV, XLSX, JSON and Parquet files, and SQLite tables or queries. Each import becomes an immutable Parquet snapshot, with column types read from every row: amounts become exact decimals, and leading zeros and long IDs stay text. |
| **Explore** | Paged grid with search, filters, sorting and pinning; turn a filter or sort into a step. **Profile** shows types, null and distinct rates, patterns, issues with suggested fixes, and distribution charts. |
| **Build workflows** | Ordered steps you can preview, toggle and reorder. **Suggest steps** proposes steps, with columns chosen, from the issues found in the data. |
| **Rerun safely** | Named inputs with contracts (types, required columns, aliases). A renamed column asks for a mapping instead of failing; drift against earlier runs is reported per column. |
| **Check and explain** | Checks for duplicate keys, fill rate, row counts and emptied values stop a run before publishing, and a join refuses a reference that repeats a key instead of multiplying rows. **Suggest a fix** explains a failed run from its record and proposes a step. |
| **Runs** | Live progress, run comparison, replay from captured snapshots, and a self-contained HTML run report. Every run keeps the recipe it ran; track recipe changes in git. |
| **Export** | CSV, XLSX, Parquet, or a SQLite table (replace, append or upsert by key). Existing output files are never overwritten by automation. Headless runs can also write an OpenLineage event. |
| **Automate** | Watch an inbox folder and run each new, settled file. For schedules, run the workflow's recipe file from cron, Task Scheduler or CI. |

**Steps:** trim, case, find/replace, fill blanks, map values; parse dates, numbers, currency, booleans and JSON;
extract and validate; filter, deduplicate, sort, slice, select, rename, cast; join and union; group and pivot; keyed
[corrections](docs/KEYED-CORRECTIONS.md); typed [SQL expressions](docs/guides/expressions.md) and a sandboxed SQL step;
and quality checks.

## Projects are folders

A project is a folder you choose (or one Datamancer makes under `~/Datamancer`). It holds two folders:

- `workflows/`: one recipe file (`*.recipe.yaml`) per workflow. The file is the workflow: changes in the app are saved
  to it, and changes made to it in an editor or pulled from git are what runs. Track the folder in git for history.
- `datasets/`: the project's data files. Import dialogs open here.

Choosing a folder that already has recipes in `workflows/`, such as a git clone, opens them as the project's workflows.
Removing a project from Datamancer deletes its run history but leaves the folder alone. Datamancer's own copies of imported
data (Parquet snapshots) and its run records stay in its data directory (`~/.datamancer`).

## Automate recurring runs

In a workflow, open **Automate**, choose an inbox folder and a filename pattern such as `incoming-*.{csv,json,parquet}`.
Files already in the folder are skipped. A file runs once it has not changed for three seconds; write elsewhere and
rename into the inbox for a reliable hand-off. Output can go to a separate directory with `{input}` or a date in the
name, and an existing file is never replaced. **Inbox jobs** lets you retry an attempt or approve a column mapping.

The desktop watches while it is open. To watch without a window, close the app and run `datamancer-backend automate`
against the same data directory (`DATAMANCER_DATA_DIR`, default `~/.datamancer`). One process may write to a data
directory at a time.

To run on a schedule, call the workflow's recipe file from your scheduler (**Recipe** shows the full command):

```bash
datamancer-backend run --recipe ~/Datamancer/Orders/workflows/monthly.recipe.yaml \
  --input ~/Datamancer/Orders/datasets/incoming.csv --out clean.csv --fail-on-drift
```

See [headless runs](docs/guides/headless.md) for inputs, exit codes, regression cases, resource limits, backups, and
the machine-readable commands (`steps`, `test`, `inspect`, `run --dry-run`) that scripts and coding
agents use to write and check recipes.

## Build from source

| Tool | Version |
|------|---------|
| Node.js | 20.19+ or 22.12+ |
| Go | ≥ 1.26.12 |
| Rust | stable (via `rustup`) |

```bash
npm install && go mod download
npm run dev          # rebuilds the Go sidecar, then starts Tauri with hot reload
npm run build        # bundles the desktop app (Linux .deb; see docs/RELEASE-CHECKS.md for macOS and Windows)
go test ./... && npm test
```

The [development guide](docs/guides/development.md) covers project layout, linting, end-to-end and property tests.
The [architecture overview](docs/architecture/overview.md) explains how the React UI, Tauri shell and Go/DuckDB sidecar
fit together.

## Licence

Datamancer is free software under the [GNU Affero General Public License, version 3 only](LICENSE) (`AGPL-3.0-only`).
Copyright (c) 2026 Jake Lehr. The "Datamancer" name is not licensed for use on modified versions. Third-party components
keep their own licences; see [licensing notes](docs/LICENSING.md).
