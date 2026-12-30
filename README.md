# Datamancer: understand, prepare and check recurring exports

Profile an export, see what needs attention, and preview fixes before applying them. Save the cleanup and checks to run
again on the next file.

Datamancer is a local-first workbench for the export you receive again and again:

**Open one file → profile it → preview fixes → add checks → publish → run on the next file**
([walk through it](#prepare-a-recurring-export))

Migrating or reconciling? That is a separate job: [compare two datasets](#compare-datasets).

Data is processed where Datamancer runs and doesn't need to be uploaded to a service. Workflow runs don't modify source
data. A workflow is saved as a YAML recipe that you can also run from a terminal or CI, with exit codes for failed
checks.

**Download Datamancer** (unsigned prereleases, not stable releases):

- [Linux x64 `.deb` — v0.1.2](https://github.com/jacoblehr/datamancer/releases/download/v0.1.2/Datamancer_0.1.2_amd64.deb)
- [macOS `.dmg` (Apple silicon only, macOS 15 or later) — v0.1.2, untested](https://github.com/jacoblehr/datamancer/releases/download/v0.1.2/Datamancer_0.1.2_aarch64.dmg)
- [Windows x64 `.exe` — v0.1.2, untested](https://github.com/jacoblehr/datamancer/releases/download/v0.1.2/Datamancer_0.1.2_x64-setup.exe)

Verify your download against `SHA256SUMS` on the [v0.1.2 release page](https://github.com/jacoblehr/datamancer/releases/tag/v0.1.2),
which also has the steps for the macOS Gatekeeper and Windows SmartScreen warnings. On Linux, installation and an
upgrade from v0.1.1 were verified only in a Debian 13 (trixie) x64 container. The macOS and Windows installers are
**untested and unsigned**: nobody has installed or tested them by hand, and the macOS one needs an Apple silicon Mac with
macOS 15 or later. CI only checked that each installs, runs the CLI and opens a window.
Upgrading from v0.1.0 has not been verified on any platform. CI installer downloads are [switched off](docs/RELEASE-CHECKS.md#installer-distribution-is-off) for now; for a development build,
[build from source](#build-from-source).

Upgrading? Read the
[v0.1.2 notes](docs/releases/v0.1.2.md) first.

[Prepare an export](#prepare-a-recurring-export) · [Compare](#compare-datasets) · [Features](#features) · [Automation](#automate-recurring-runs) · [Headless runs](docs/guides/headless.md) · [Build from source](#build-from-source) · [Roadmap](docs/ROADMAP.md)

## Prepare a recurring export

To follow along with synthetic data, choose **Open sample**
on Home to open a [customer export](examples/sample-customer-export/README.md).

![Datamancer home screen with Open file, Compare two exports, the invoice migration sample link and the sample gallery](docs/screenshots/sample-gallery.png)

1. **Open one file.** Choose **Open file**, or drop a CSV, TSV, XLSX, JSON or Parquet file on Home. Datamancer stores a
   snapshot in a new project and shows **Data** and **Profile**. No workflow is created yet.
2. **Profile and inspect.** **Profile** shows blank values, potential issues and distributions. **View affected rows**
   lists the rows behind a whitespace, high-blank-rate or exact-duplicate observation; it is available here, on the opened
   file, not on a saved workflow's Profile.

   ![Three customer rows with surrounding spaces in customer_id, listed as affected rows](docs/screenshots/affected-rows.png)

3. **Preview fixes.** **Review fix** shows how many rows the step would change or remove, with a sample, before you apply
   it. Applying the first fix creates a workflow; **New workflow from this data** creates an empty one. The source file
   is left as it was.

   ![Fix preview showing that trimming customer_id will change 3 of 12 rows, with before and after values](docs/screenshots/fix-preview.png)

4. **Add checks.** Add a rule for unique keys, not-null or nonblank values, or row counts. You can add a rule that fails
   now. A run that fails it is a rejected candidate and is not published; for row-level rules, **View affected rows**
   shows why.

   ![Run rejected because three email values are blank, with Publish output off and a link to the affected rows](docs/screenshots/check-failed.png)

5. **Publish.** After a passing run, **Publish output** writes that run's recorded output to CSV, XLSX or Parquet. It is
   off while the latest run failed, or once the input or steps change. A failed write leaves the previous file in place.
   The grid's **Export** is separate: it saves a copy of the data you are viewing.

   ![Passing run whose output was published to customers-clean.csv](docs/screenshots/publish.png)

6. **Run on the next file.** Choose **Run on a new file…** (the upload button under **Next run uses**), import it, and
   run. A missing column that no step reads is left out of the output and listed with the run, as are new columns. A
   missing column that a step needs asks for a mapping. Command-line, scheduled and watched-folder runs follow the same
   rule, so their output can lose a column: see [missing columns](docs/guides/headless.md#missing-columns).

   ![Run on a new file listing the unused missing column, the new column and the change to the output](docs/screenshots/new-file.png)

### Other samples and cleanup steps

**Monthly orders** under **Samples** is a guided [workflow](examples/sample-orders/README.md): a 12-step cleanup, a price
list to join, and next month's export. Run it, switch to **Result**, then use **Runs** to compare it with the next
month's run. Home also offers [contact cleanup](examples/sample-contacts/README.md),
[stock reorder](examples/sample-inventory/README.md), [bank reconciliation](examples/sample-reconciliation/README.md)
and [support triage](examples/sample-support/README.md). The [Step Lab](examples/step-lab/README.md) has a runnable
lesson for every step. Select a saved step to see what it changes; the preview follows its settings as you edit them.

![Monthly orders workflow with all 12 steps applied and the 30-row result](docs/screenshots/workflow.png)

![Monthly orders profile with a dataset summary, column cards, and the email value distribution](docs/screenshots/profile.png)

![Trim step with customer, email, and region selected and a before-and-after preview of changed rows](docs/screenshots/step-preview.png)

To apply reviewed values from a second dataset by an exact key, add a step and choose **Replace from input** under
**Cleanup**. The preview counts every row that would change; blank, duplicate or unmatched keys stop the step. Try the
[Step Lab lesson](examples/step-lab/replace-from-input.recipe.yaml), or see [repeatable fixes](docs/REPEATABLE-FIXES.md).

![Replace from input step matching products to reviewed labels by SKU, with one row changed in the preview](docs/screenshots/replace-from-input.png)

## Compare datasets

Compare a legacy export with its replacement, or two files that should agree, even when column names and formats differ.
Map keys and fields, set numeric tolerances, and check which records match, differ, are missing or are unexpected.

![Compare tab showing a rejected migration run and its balance, missing-record, and unexpected-record findings](docs/screenshots/compare-finding.png)

### Compare two customer exports from the CLI

From a fresh clone, install Go and a CGO-capable C/C++ toolchain (see [prerequisites](docs/guides/development.md#prerequisites)).
Run this from the repository root in a Bash shell. You don't need Node.js, Rust, or the desktop app.

```bash
mkdir -p target/bin
CGO_ENABLED=1 go build -o target/bin/datamancer-backend ./src/backend
workdir=$(mktemp -d)
target/bin/datamancer-backend run \
  --recipe examples/sample-compare/customers.recipe.yaml \
  --input examples/sample-compare/legacy-customers.csv \
  --input replacement=examples/sample-compare/replacement-customers.csv \
  --data-dir "$workdir/state" --out "$workdir/findings.csv" \
  --report "$workdir/comparison.html"
```

**Exit `3` is expected.** The [sample](examples/sample-compare/README.md) deliberately contains these differences:

- `C-001`: match.
- `C-002`: balance differs (expected `250.00`, got `275.00`).
- `C-003`: missing from the replacement export.
- `C-004`: unexpected in the replacement export.

The check prevents `findings.csv` from being published but still writes the report. Run `echo "$workdir/comparison.html"`
to get its path, then open it in a browser.

The `--report` file **contains cell values**: keys and compared values from a sample of findings, as well as file
names, column names and any error message. Treat it like the data itself. Error messages and logs can contain cell
values too. To share results, use `--readiness-report`, which has no cell values, keys or file paths.

### Compare from an installed package

No clone or compiler needed. This downloads the three sample files from the `v0.1.2` tag and runs the packaged CLI. It
is for a POSIX shell (Linux, macOS); on macOS, set `datamancer` to the path in
[the table below](#automate-recurring-runs).

```bash
datamancer=datamancer-backend
workdir=$(mktemp -d)
cd "$workdir"
base=https://raw.githubusercontent.com/jacoblehr/datamancer/v0.1.2/examples/sample-compare
for f in customers.recipe.yaml legacy-customers.csv replacement-customers.csv; do
  curl -fsSLO "$base/$f"
done
"$datamancer" run \
  --recipe customers.recipe.yaml \
  --input legacy-customers.csv \
  --input replacement=replacement-customers.csv \
  --data-dir "$workdir/state" --out findings.csv --report comparison.html
```

As above, **exit `3` is expected**: open `comparison.html` in `$workdir` to see the findings.

### Compare in the desktop app

1. From a workflow's data grid, choose **Compare with…** and select or import another dataset. Datamancer proposes
   field mappings across case and common spellings (`e_mail`, `qty`/`quantity`) and flags pairs whose types differ.
   Differently worded names (such as `Member No` and `member_id`) stay **Not compared**; choose them yourself.
   Confirm the key and field mappings. Datamancer creates a separate comparison workflow without changing the original. It compares the original input, so
   the current workflow's cleaning steps are not applied; to clean the replacement side, add
   [`reference_steps`](docs/guides/headless.md#cleaning-the-reference) to the recipe. If you're starting
   from files, choose **Compare two exports** from Home instead.
2. Run the workflow, then select **Compare** or **Open findings**. A run marked **Verified with blockers** keeps its
   findings available without publishing normal output. Open a finding to inspect both original records and the recorded
   comparison rule.
3. Choose **Save readiness report** to share coverage, counts, and policy without source rows or finding values. Use
   **Export findings** when the recipient needs record keys and compared values.

To try it with synthetic data, open **Migration rehearsal** under **Samples**. It uses the same files as the CLI
quickstart above and is expected to report blockers. Select fresh exports and rerun the saved workflow for the next
rehearsal; if the mapping or policy changed, absence of an old finding is not proof it was fixed.

![Comparison setup launched from the Data grid, with order IDs selected as keys and explicit field mappings](docs/screenshots/compare-setup.png)

The home screen also has larger [invoice migration](examples/sample-invoice-migration/README.md) and
[balance migration](examples/sample-balance-migration/README.md) rehearsals. They are not in v0.1.0. For the invoice
rehearsal, choose **Try the invoice migration sample**.

## Features

| Area | Available today |
|---|---|
| **Import** | CSV, TSV, XLSX, JSON and Parquet files, and SQLite tables or queries. Each import becomes an immutable Parquet snapshot, with column types read from every row: amounts become exact decimals, and leading zeros and long IDs stay text. |
| **Explore** | Paged grid with search, filters, sorting and pinning; turn a filter or sort into a step. Right-click a cell (or press Shift+F10) to show or hide its value, or make that a step. **Profile** shows types, null and distinct rates, patterns, issues with suggested fixes, and distribution charts. Open one file without a workflow and view the rows behind whitespace, high-blank-rate and duplicate observations. |
| **Build workflows** | Ordered steps you can preview, toggle and reorder. **Suggest steps** proposes steps, with columns chosen, from the issues found in the data. **Ctrl+K** runs the workflow, switches views, jumps to a column, or adds a step: type "trim email". |
| **Rerun safely** | Named inputs with contracts (types, required columns, aliases). A renamed column that a step uses asks for a mapping instead of failing; every run, attended or not, leaves out a missing column no step or rule uses and lists it; drift against earlier runs is reported per column. |
| **Check and explain** | Checks for duplicate keys, fill rate, nonblank values, row counts and emptied values stop a run before publishing, and a join refuses a reference that repeats a key instead of multiplying rows. **Suggest a fix** explains a failed run from its record and proposes a step. |
| **Compare datasets** | Match two inputs by mapped keys and fields and apply numeric tolerances. The optional **Compare** tab retains findings and source rows even when the gate rejects output. Export full findings as CSV or JSON lines, or share a readiness report without raw values. |
| **Runs** | Live progress, comparison across runs of the same workflow, replay from captured snapshots, and a self-contained HTML run report. Every run keeps the recipe it ran, and the run bar and Home say when the recipe has changed since; track recipe changes in git. |
| **Export** | CSV, XLSX, Parquet, or a SQLite table (replace, append or upsert by key). **Publish output** writes only the latest passing, current run. Existing output files are never overwritten by automation. Headless runs can also write an OpenLineage event. |
| **Automate** | Watch an inbox folder and run each new, settled file. For schedules, run the workflow's recipe file from cron, Task Scheduler or CI. |

**Steps:** trim, case, find/replace (anywhere in a cell or whole-cell only), fill blanks, map values, replace from a
reviewed input by key; parse dates, numbers, currency, booleans and JSON;
extract and validate; filter, deduplicate, sort, slice, select, rename, cast; join and union; group and pivot;
typed [SQL expressions](docs/guides/expressions.md) and a sandboxed SQL step; and quality checks.
Each fix is its own step; see [repeatable fixes](docs/REPEATABLE-FIXES.md).

## Projects are folders

A project is a folder you choose (or one Datamancer makes under `~/Datamancer`). It holds two folders:

- `workflows/`: one recipe file (`*.recipe.yaml`) per workflow. The file is the workflow: changes in the app are saved
  to it, and changes made to it in an editor or pulled from git are what runs. Track the folder in git for history.
- `datasets/`: the project's data files. Import dialogs open here.

Choosing a folder that already has recipes in `workflows/`, such as a git clone, opens them as the project's workflows.
Datamancer ignores symlinked recipe files; `workflows/` and `datasets/` must be real directories.
Removing a project from Datamancer deletes its run history but leaves the folder alone. Datamancer's own copies of imported
data (Parquet snapshots) stay in its data directory (`~/.datamancer`). To delete everything, see
[removing your data](docs/data-privacy-security.md#removing-your-data).

## Automate recurring runs

In a workflow, open **Automate**, choose an inbox folder and a filename pattern such as `incoming-*.{csv,json,parquet}`.
Files already in the folder are skipped. A file runs once it has not changed for three seconds; write elsewhere and
rename into the inbox for a reliable hand-off. Output goes to a fixed directory outside the inbox. Use `{input}` or a
date placeholder in the filename, not the directory. The inbox never replaces an existing output file.
**Inbox jobs** lets you retry an attempt or approve a column mapping.
A missing column stops a run only if a step or rule uses it (a column with **Required** unticked is the one exception:
it never stops a run and is filled with empty values). Other missing columns are listed with the run, and the
output no longer has them: recent activity reads `Succeeded · left out: notes`. With **Don't write output when an input
drifts** on (the default), a column the previous run had still holds the output back. See
[missing columns](docs/guides/headless.md#missing-columns).

![Workflow automation panel with settings for a watched inbox, file matching, and output](docs/screenshots/automation.png)

The desktop watches while it is open. To watch without a window, close the app and run `datamancer-backend automate`
against the same data directory (`DATAMANCER_DATA_DIR`, default `~/.datamancer`). One process may write to a data
directory at a time.

To run on a schedule, call the workflow's recipe file from your scheduler (**Recipe** shows the recipe, opens it in
your editor, and gives the full command).
The command-line program `datamancer-backend` ships inside every release package, so you do not need to build it:

| Installed from | Location |
| --- | --- |
| Linux `.deb` | `/usr/bin/datamancer-backend` (on `PATH`) |
| macOS `.dmg`, copied to Applications | `/Applications/Datamancer.app/Contents/MacOS/datamancer-backend` |
| Windows installer (current user) | `%LOCALAPPDATA%\Datamancer\datamancer-backend.exe` |

The copied command starts with the bare name `datamancer-backend`; where that is not on your `PATH`, replace it with the
full path. It is written for a POSIX shell, so adjust the quoting and `\` line breaks for Windows. The CLI keeps its own
data directory (`~/.datamancer-cli`), so it does not see contracts or drift baselines that exist only in the app's data;
columns declared in the recipe apply to both. From a source checkout, use the
[CLI build above](#compare-two-customer-exports-from-the-cli).

```bash
datamancer-backend run --recipe ~/Datamancer/Orders/workflows/monthly.recipe.yaml \
  --input ~/Datamancer/Orders/datasets/incoming.csv --out clean.csv --fail-on-drift
```

Unlike the inbox, `run --out` replaces an existing file without asking. It refuses to run only when `--out` is the same
file as an `--input`. See [scheduling](docs/guides/headless.md#scheduling) for cron and launchd examples.

### Logs, stopping and the lock file

- **Version:** `datamancer-backend --version` (0.1.1 and later). A plain `go build` prints `devel`.
- **Logs:** Datamancer writes no log file. The backend logs to stderr, so redirect it in your scheduler or service to
  keep it. The desktop app passes the backend's log to its own stderr; on Linux and macOS, start the app from a terminal
  to see it.
- **Stopping:** close the desktop app to stop its backend. Stop `automate` with Ctrl+C, or on Linux and macOS with
  `kill <pid>` (SIGTERM); it logs `stopped` once it has shut down.
- **Lock file:** `.datamancer-writer.lock` stays in the data directory after a stop. This is expected: the operating
  system releases the lock itself when the process ends, even after a crash. Do not delete the file.

See [headless runs](docs/guides/headless.md) for inputs, exit codes, regression cases, resource limits, backups, and
the machine-readable commands (`steps`, `test`, `inspect`, `run --dry-run`) that scripts and coding
agents use to write and check recipes.

## Build from source

| Tool | Version |
|------|---------|
| Node.js | 20.19+ or 22.12+ |
| Go | ≥ 1.26.12 |
| Rust | stable (via `rustup`) |

Before running the desktop app, install a CGO-capable C/C++ compiler for DuckDB and the
[platform-specific Tauri dependencies](docs/guides/development.md#prerequisites). A graphical session is required.

```bash
npm ci && go mod download
npm run dev   # builds the Go sidecar, then starts Tauri with hot reload
```

To bundle the desktop app, run `npm run build` (see the [release checks](docs/RELEASE-CHECKS.md)).
To run tests, use `go test ./...` and `npm test`.

The [development guide](docs/guides/development.md) covers project layout, linting, end-to-end and property tests.
The [architecture overview](docs/architecture/overview.md) explains how the React UI, Tauri shell and Go/DuckDB sidecar
fit together.

## Data, privacy and security

Data is processed locally and is not encrypted at rest. See [data, privacy and security](docs/data-privacy-security.md)
for what is stored, where, and how to remove it.

## Licence

Datamancer is free software under the [Apache License, Version 2.0](LICENSE) (`Apache-2.0`).
Copyright 2026 Jake Lehr. The published v0.1.x releases (v0.1.0, v0.1.1 and v0.1.2) were released under `AGPL-3.0-only`
and stay under it. The licence does not cover the "Datamancer" name (see the [trademark note](TRADEMARKS.md)).
Third-party components keep their own licences; see [licensing notes](docs/LICENSING.md).
