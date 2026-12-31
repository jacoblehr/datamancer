# Datamancer

**Clean up this month’s export without starting over next month.** Datamancer is a local-first desktop app and command-line runner for preparing recurring exports and checking that two datasets agree. It’s for analysts, operations teams and engineers who clean up regular reports, reconcile records or verify a migration.

Inspect a file, preview a fix, and save the cleanup and checks as a YAML recipe for the next export. Processing happens locally; you don’t need to upload your files to a service.

[Quick start](#prepare-a-recurring-export) · [Install v0.1.2](#install) · [Compare two exports](#compare-datasets) · [Documentation](#documentation)

![Datamancer previews trimming whitespace from 3 of 12 customer IDs, with before and after values](docs/screenshots/fix-preview.png)

*Fix preview on `main`, using the synthetic customer export. The source file is unchanged.*

## Prepare a recurring export

[Install Datamancer](#install), then choose **Open sample** on Home to try the [customer export](examples/sample-customer-export/README.md). You don’t need your own data to follow along.

1. Open **Profile** and find the whitespace observation for `customer_id`. Choose **View affected rows** to see the rows behind it.
2. Return to **Profile**, choose **Review fix**, then **Apply and create workflow**. The preview shows what would change before you commit to the step.
3. Click **Run**, then **Publish output** to save the result as CSV, XLSX or Parquet.
4. When the next export arrives, use **Run on a new file…** (the upload button in the workflow), then click **Run** to repeat the saved steps.

**Try a failing check:** Choose **Add step → Checks**, add **Values are not blank** on `email`, and run the sample again. Three blank email values block publishing; **View affected rows** shows which records failed.

For your own data, choose **Open file** on Home. You can open CSV, TSV, XLSX, JSON and Parquet files.

## Install

The [v0.1.2 release](https://github.com/jacoblehr/datamancer/releases/tag/v0.1.2) is an **unsigned prerelease**, not a stable build.

| Platform | Installer | What was verified |
| --- | --- | --- |
| Linux x64 | [`.deb`](https://github.com/jacoblehr/datamancer/releases/download/v0.1.2/Datamancer_0.1.2_amd64.deb) | Installation and upgrade from v0.1.1 in a Debian 13 x64 container |
| macOS 15+ (Apple silicon) | [`.dmg`](https://github.com/jacoblehr/datamancer/releases/download/v0.1.2/Datamancer_0.1.2_aarch64.dmg) | CI smoke check only; no hands-on testing |
| Windows x64 | [`.exe`](https://github.com/jacoblehr/datamancer/releases/download/v0.1.2/Datamancer_0.1.2_x64-setup.exe) | CI smoke check only; no hands-on testing |

The smoke checks installed the package, ran a small CLI job and opened an app window. Verify your download against `SHA256SUMS` on the release page. Read the [v0.1.2 release notes](docs/releases/v0.1.2.md) for upgrade guidance and Gatekeeper or SmartScreen warnings. The v0.1.2 Mac package needs macOS 15 even though its metadata says 10.13. Upgrades from v0.1.0 have not been verified.

## Compare datasets

Use **Compare two exports** on Home to reconcile records or check a migration. Map the keys and fields, then add numeric tolerances in the workflow editor if needed. See what’s different, missing or unexpected, even when a check blocks publishing. Try **Samples → Migration rehearsal** for a comparison with deliberate discrepancies.

### Compare two customer exports from the CLI

From the repository root in Bash, with [Go and a CGO-capable C/C++ toolchain](docs/guides/development.md#prerequisites):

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

**Exit `3` is expected.** The sample has one changed balance, one missing customer and one unexpected customer. The run writes `comparison.html` in `$workdir` but does not publish `findings.csv`. The HTML report can include cell values; use a [readiness report](docs/guides/headless.md#compare-steps) when sharing counts and policy without keys or compared values.

## Automate recurring runs

Run a saved recipe from your scheduler or CI, or use a watched inbox folder for incoming files. The [headless guide](docs/guides/headless.md) covers commands, exit codes and scheduling. Every v0.1.2 package includes the CLI:

| Platform | CLI location |
| --- | --- |
| Linux | `/usr/bin/datamancer-backend` (on `PATH`) |
| macOS (app copied to Applications) | `/Applications/Datamancer.app/Contents/MacOS/datamancer-backend` |
| Windows (current-user install) | `%LOCALAPPDATA%\Datamancer\datamancer-backend.exe` |

### Logs, stopping and the lock file

The backend logs to stderr. Close the desktop app or stop the headless watcher with Ctrl+C (`SIGTERM` also works on Linux and macOS). Only one process can write to a data directory at a time. The `.datamancer-writer.lock` file stays on disk after exit; the OS releases the lock. Don’t delete the file.

## Before using it on your data

- **Local isn’t encrypted.** Imports make local snapshots rather than editing the source files. Snapshots and run history are not encrypted at rest. See [what’s stored and how to remove it](docs/data-privacy-security.md).
- **A passing run isn’t a clean bill of health.** Publishing checks the rules you added, not every issue Profile reports. On `main`, successful runs can also show what Profile still finds in the output; that summary isn’t in v0.1.2 and doesn’t block publishing.
- **Check the output when columns change.** In v0.1.2, desktop reruns can leave an unused missing column out of the output; CLI, scheduled and watched-folder runs still stop on missing required columns. On `main`, unattended runs can also leave out unused missing columns. The drift gate can still hold back output. See [missing columns](docs/guides/headless.md#missing-columns) and the [unreleased notes](docs/releases/next.md).
- **Choose output paths deliberately.** A watched inbox won’t replace an existing output file, but `run --out` can. Keep output separate from your source files.

## Documentation

- [Getting started](docs/guides/getting-started.md) — desktop and command-line walkthroughs.
- [Headless runs](docs/guides/headless.md) — recipes, scheduling, resource limits, backups and [commands for scripts and agents](docs/guides/headless.md#commands-for-scripts-and-agents).
- [Repeatable fixes](docs/REPEATABLE-FIXES.md) and [Step Lab](examples/step-lab/README.md) — cleanup patterns and runnable examples.
- [Roadmap](docs/ROADMAP.md), [released changes](docs/releases/v0.1.2.md) and [unreleased changes](docs/releases/next.md).

### Build from source

The [development guide](docs/guides/development.md) covers desktop prerequisites, build and test commands. The [architecture overview](docs/architecture/overview.md) explains how the React UI, Tauri shell and Go/DuckDB backend fit together.

## Licence

Datamancer is free software under the [GNU Affero General Public License, version 3 only](LICENSE) (`AGPL-3.0-only`). Copyright (c) 2026 Jake Lehr. The Datamancer name is not licensed for use on modified versions. See the [licensing notes](docs/LICENSING.md) for third-party licences.
