# Datamancer

**Profile, validate and repair your data exports.**

Datamancer is a local-first desktop app for the recurring export that keeps arriving with the same little surprises: padded IDs, blank emails, a row pasted twice. Profile the export to spot issues and see the affected rows. Validate it against rules you choose to block bad output. Preview fixes before you apply them. Save the workflow and use it on the next file.

Repairs happen on Datamancer’s own snapshot, not in your source file. Processing is local, so there’s nothing to upload, and workflows are saved as YAML recipes that also run from the command line.

Migrating or reconciling? Compare two exports to [see what changed, what’s missing, and what’s new](#compare-datasets).

[Try the sample export](#try-the-sample-export) · [Install v0.1.2 (unsigned prerelease)](#install) · [Automate](#automate-recurring-runs) · [Compare two exports](#compare-datasets) · [Documentation](#documentation)

![Datamancer’s Profile issues for a customer export: blank IDs, blank emails, a duplicated row and padded customer IDs](docs/screenshots/profile-issues.png)

*Screenshots use synthetic sample data in an unreleased build of `main`. The released v0.1.2 differs a little: its Profile reports the blank emails as a null rate and doesn’t flag the two blank IDs.*

## Try the sample export

[Install v0.1.2 (unsigned prerelease)](#install), then choose **Open sample** on Home to open the [customer export](examples/sample-customer-export/README.md). It’s twelve rows of carefully arranged trouble, so you don’t need your own data yet.

### 1. Profile

Open **Profile** for column types, distributions and potential issues, including the padded `customer_id` values, the missing emails and the repeated row. **View affected rows** shows the records behind each of those three.

### 2. Validate

A check is a rule you choose: unique keys, filled or nonblank values, or a row count.

1. Choose **New workflow from this data**, then **Add step → Checks → Values are unique**.
2. Tick `customer_id` and `name`. The ID alone would also flag two different people who have none.
3. The draft warns that the rule fails on 2 rows. Choose **Add rule**, then **Run**.

The run is rejected and nothing is published. Open **Details** to see why.

![A rejected run: the uniqueness check failed, Publish output is off, and Datamancer suggests removing duplicates before the check](docs/screenshots/check-failed.png)

### 3. Repair

1. Choose **Suggest a fix**, then **Add this step before the failed step**. The preview shows the one row it would remove, Donald’s second copy. Choose **Apply step**.
2. For the padded IDs, open the workflow’s **Profile**, choose **Review fix** on the whitespace issue, check the before and after, then **Apply step**.
3. In the step list, select **Trim whitespace** and choose **Move step up** (the up arrow) once, so it sits above the uniqueness check.
4. Choose **Run**. With the check passing, **Publish output** saves the result as CSV, XLSX or Parquet.

The move matters because a check sees only the steps above it. With Trim left below, a later export could list the same customer twice, once with a padded ID, pass the check and publish both. And no, Datamancer can’t know what a missing email should have been. That one’s for whoever sends the export.

![A repair preview: trimming whitespace will change 3 of 12 customer IDs, shown before and after, with nothing applied yet](docs/screenshots/fix-preview.png)

*The same kind of preview, opened from the file’s Profile before any workflow exists.*

### Then run it on the next file

Choose **Run on a new file…** (the upload button beside **Next run uses**), then **Import snapshot** and **Run**. Same steps, same checks, same refusal to publish a run that breaks them.

For your own data, choose **Open file** on Home. You can open CSV, TSV, XLSX, JSON and Parquet files.

## Install

The [v0.1.2 release](https://github.com/jacoblehr/datamancer/releases/tag/v0.1.2) is an **unsigned prerelease**, not a stable build.

| Platform | Installer | What was verified |
| --- | --- | --- |
| Linux x64 | [`.deb`](https://github.com/jacoblehr/datamancer/releases/download/v0.1.2/Datamancer_0.1.2_amd64.deb) | Installation and upgrade from v0.1.1 in a Debian 13 x64 container |
| macOS 15+ (Apple silicon) | [`.dmg`](https://github.com/jacoblehr/datamancer/releases/download/v0.1.2/Datamancer_0.1.2_aarch64.dmg) | CI smoke check only; no hands-on testing |
| Windows x64 | [`.exe`](https://github.com/jacoblehr/datamancer/releases/download/v0.1.2/Datamancer_0.1.2_x64-setup.exe) | CI smoke check only; no hands-on testing |

The smoke checks installed the package, ran a small CLI job and opened an app window. Verify your download against `SHA256SUMS` on the release page. Read the [v0.1.2 release notes](docs/releases/v0.1.2.md) for upgrade guidance and Gatekeeper or SmartScreen warnings. The v0.1.2 Mac package needs macOS 15 even though its metadata says 10.13. Upgrades from v0.1.0 have not been verified.

## Automate recurring runs

Run a saved recipe from your scheduler or CI, or use a watched inbox folder for incoming files. The [headless guide](docs/guides/headless.md) covers commands, exit codes and scheduling. Every v0.1.2 package includes the CLI:

| Platform | CLI location |
| --- | --- |
| Linux | `/usr/bin/datamancer-backend` (on `PATH`) |
| macOS (app copied to Applications) | `/Applications/Datamancer.app/Contents/MacOS/datamancer-backend` |
| Windows (current-user install) | `%LOCALAPPDATA%\Datamancer\datamancer-backend.exe` |

See the headless guide for [logs, stopping and the lock file](docs/guides/headless.md#logs-stopping-and-the-lock-file).

## Compare datasets

For migration verification and reconciliation, use **Compare two exports** on Home. Map the keys and fields, then add numeric tolerances in the workflow editor if needed. See what’s different, missing or unexpected, even when a check blocks publishing. To see deliberate discrepancies, choose **Try the invoice migration sample** on Home.

![Comparison findings marked Verified with blockers: one balance differs, one customer is missing and one is unexpected](docs/screenshots/compare-finding.png)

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

## Before using it on your data

- **Local isn’t encrypted.** Imports make local snapshots rather than editing the source files. Snapshots and run history are not encrypted at rest. See [what’s stored and how to remove it](docs/data-privacy-security.md).
- **A passing run isn’t a clean bill of health.** Publishing checks the rules you added, not every issue Profile reports. On `main` (unreleased), a successful run can also show remaining issues in the output, such as repeated IDs. Those observations don’t block publishing.
- **Check the output when columns change.** In v0.1.2, desktop reruns can leave an unused missing column out of the output; CLI, scheduled and watched-folder runs still stop on missing required columns. On `main` (unreleased), unattended runs can also leave out unused missing columns. The drift gate can still hold back output. See [missing columns](docs/guides/headless.md#missing-columns) and the [unreleased notes](docs/releases/next.md).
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
