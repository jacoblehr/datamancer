# Headless runs

Release packages include `datamancer-backend`; see
[where it is installed](../../README.md#automate-recurring-runs) on each system.

`workflow.v1` is the only supported recipe format. These YAML recipes run without the desktop app, using the same engine and column-matching rules:

```bash
datamancer-backend run --recipe examples/monthly-customers.recipe.yaml \
  --input examples/monthly-customers-next.csv --out clean.csv --fail-on-drift
```

It keeps its own data directory (`~/.datamancer-cli`, or `--data-dir`) so contracts, drift baselines and the step cache persist between runs. Supply the primary file as `--input FILE` and each named reference as `--input NAME=FILE`, for example `--input prices=prices.csv`.

If the recipe omits `inputs:` or leaves the primary input's columns unspecified, the first run captures its schema. Use a representative first file: later runs with the same recipe name, input key and data directory reuse that contract. Renaming a column that a step uses can then exit `2` rather than failing inside a step. Explicit recipe columns override the captured schema.

For a SQLite destination, use `--target-file target.json` instead of `--out`. For example,
`{"type":"sqlite","filePath":"clean.db","table":"customers"}` creates or replaces the `customers` table. `filePath` is
only a file name; SQLite options go in `dsn` instead, where each `_pragma` must be a single statement. Add
`"mode":"append"` to add the rows to an existing table, or `"mode":"upsert","keys":["customer_id"]` to insert new
keys and update existing ones. Both write in one transaction, create the table if it is missing, and refuse a table
that lacks an exported column. An upsert keeps a unique index on the keys and is refused when the output repeats a
key. Columns are declared with their stored types (`DATE`, `TIMESTAMP`, `DECIMAL(10,2)` …); dates are ISO text.

`--report run-{yyyy-mm-dd}.html` writes a run report and `--lineage run.json` an
[OpenLineage](https://openlineage.io) run event (the recipe as the job; input files and the output with their schemas
and the output row count), both including for rejected runs. Lineage has no cell values except where a failed run's
error message quotes them.

`--readiness-report ready.html` writes the desktop's shareable readiness report, also for rejected runs and alongside `--report`. It holds verdicts, counts, the tolerances and blocking policy, counts of values emptied by `reference_steps`, column names, step IDs and fingerprints, but no cell values, key values or file paths. This applies to that file only, not to `--report`, `--lineage`, `--json` or the terminal output. The file is readable by its owner only; check the column names before sharing it.

Exit codes: `0` success, `1` failure, `2` needs a column mapping decision, `3` rejected by a data check (an `assert`
step, a join whose reference repeats a key, an emptied-values limit, or a [compare findings gate](#compare-steps))
or by `--fail-on-drift`, `64` invalid CLI arguments. Exit `3` leaves the destination and previous baseline untouched. With `--json`, a failed run's `reason` field tells the causes apart: `gate`, `check` or `drift` (exit 3), `needs-review` (exit 2) or `failed` (exit 1). Drift is advisory without
`--fail-on-drift`. In **Contract**, set an emptied-values limit (`max_emptied` on a recipe column) to fail when the
run reports more newly emptied values than allowed. Steps that keep every row in place (cleaning, parsing and
validation steps, `cast`, and a `derived` expression that replaces a column) are counted row by row, so values a step
fills cannot hide values it empties; other steps report their net increase in empty values. A column a join or rename adds is not
counted, since nothing was there to empty. A new `derived` column counts the rows left empty although every column its
expression reads had content (a row with a blank source is not counted). `sql` steps cannot warn this way: their
result rows cannot be matched to input rows by what produced them, so only a rise in empty values in an existing
column with an unchanged row count is reported. Use a `derived` step or an `assert` check where lost values matter.

`run` replaces existing `--out`, `--report`, `--readiness-report` and `--lineage` files without asking, except an
input: when any of these paths (after `{input}` and date placeholders are filled in) is the same file as any `--input`
(also through a relative path, symlink, hard link, different letter case on a case-insensitive filesystem, or a
CSV or Parquet `--input` pattern such as `*.csv` that matches it), the run
is refused before it starts, names both paths, exits `64` and leaves the input unchanged. The same applies when
`--report`, `--readiness-report` or `--lineage` is the recipe file or the `--out` file, or when one of them would
replace another (devices such as `/dev/null` may be shared). `run` also refuses, with exit `64` and before anything
is created or changed, a `--report`, `--readiness-report` or `--lineage` path that is the `--target-file` JSON, the
database it targets or that database's `-wal`, `-shm` or `-journal` file, or that lies inside the data directory
(`--data-dir`, default `~/.datamancer-cli`), so write reports outside it. Only the desktop and
`automate` inbox refuses to replace any existing output.

## Scheduling

Give each scheduled job:

- **Absolute paths** for the binary, `--recipe`, `--input`, `--out`, `--report` and `--data-dir`. Relative paths
  resolve against the scheduler's working directory.
- **Its own `--data-dir`**, and keep it the same between runs: it holds the job's contracts and drift baselines.
  `run` defaults to `~/.datamancer-cli` and ignores `DATAMANCER_DATA_DIR`. Do not point it at the desktop's
  `~/.datamancer`; only one process may write to a data directory at a time.
- **Dated file names.** `--out`, `--report`, `--readiness-report` and `--lineage` expand `{yyyy-mm-dd}`, `{yyyy-mm}`,
  `{yyyy}`, `{mm}`, `{dd}` (today's local date) and `{input}` (the primary input's file name without extension).
  `--input` expands no placeholders, so let a shell build a dated input name, such as `export-$(date +%F).csv`.
  A second run on the same day replaces that day's `--out` file.

With cron (`crontab -e`), each job is one line, and `%` must be written `\%`. Create the log directory first:

```cron
0 6 * * * /usr/local/bin/datamancer-backend run --recipe /home/you/orders/monthly.recipe.yaml --input "/home/you/orders/export-$(date +\%F).csv" --out "/home/you/orders/clean-{yyyy-mm-dd}.csv" --data-dir /home/you/orders/state --fail-on-drift >>/home/you/orders/logs/monthly.log 2>&1
```

With launchd on macOS (**untested**), save this as `~/Library/LaunchAgents/com.example.orders.plist`, replace
`you`, create the log directory, and load it with `launchctl bootstrap gui/$(id -u) <plist path>`. launchd does not
expand `~` or `$HOME` in these values and does not run a shell, so the dated input needs `/bin/sh -c`:

```xml
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key><string>com.example.orders</string>
  <key>ProgramArguments</key>
  <array>
    <string>/bin/sh</string>
    <string>-c</string>
    <string>exec /usr/local/bin/datamancer-backend run --recipe /Users/you/orders/monthly.recipe.yaml --input "/Users/you/orders/export-$(date +%F).csv" --out "/Users/you/orders/clean-{yyyy-mm-dd}.csv" --data-dir /Users/you/orders/state --fail-on-drift</string>
  </array>
  <key>StartCalendarInterval</key>
  <dict><key>Hour</key><integer>6</integer><key>Minute</key><integer>0</integer></dict>
  <key>StandardOutPath</key><string>/Users/you/orders/logs/monthly.log</string>
  <key>StandardErrorPath</key><string>/Users/you/orders/logs/monthly.log</string>
</dict>
</plist>
```

A failed run writes no new output, so an earlier file (with a fixed `--out` name, the previous run's) stays in place.
Downstream jobs must check the exit code, not only that the file exists.

## Logs, stopping and the lock file

The backend logs to stderr. Close the desktop app to stop its backend, or stop the headless watcher with Ctrl+C
(`SIGTERM` also works on Linux and macOS). Only one process can write to a data directory at a time. The
`.datamancer-writer.lock` file stays on disk after exit; the OS releases the lock. Don’t delete the file.

## Missing columns

A missing column stops a run only if a step or rule uses it. Other missing columns are listed with the run. This is the
same for runs in the app, from the command line, on a schedule and from a watched folder. A step counts if it is
enabled; an emptied-values limit counts as a rule. When Datamancer cannot tell what a step reads (custom SQL, for
example), it treats every column as used. Reference inputs follow the same rule: a compare reads its keys, its fields
and what its `reference_steps` name, and a replacement reads its key and replacement columns. A join or union carries
every reference column into the output, so it uses them all. A missing reference column is listed as `input.column`.

**The one exception:** a contract column with **Required** unticked (`required: false`) never stops a run, even when a
step uses it or it has an emptied-values limit. It is filled with empty values, also when no step uses it, and listed as
filled with empty values.

**An unattended run that used to stop can now succeed, with an output that no longer has the column.** If something
downstream needs a column that no step uses, check for it there, or keep the drift gate on. Where it shows:

| Route | Where the missing column is listed |
|---|---|
| App | The run bar counts it (`1 left out`); **Details** and run history name it. |
| `run`, including from cron or another scheduler | Standard error: `Not in this file (not used): notes`, `New in this file: score` and `The output no longer includes: notes`. Filled columns read `Not in this file (filled with empty values): …`. With `--json` (and `--dry-run`): `notInFile` (every missing column), `filledEmpty` (those of them filled), `newColumns`, `droppedColumns`. The exit code is unchanged, so a script that checks only the exit code will not notice. |
| Watched folder, in the app or `automate` | Recent activity reads `Succeeded · left out: notes` (or `filled empty: notes`), run history names the column, and the worker logs it. |

`The output no longer includes` compares with the previous successful run, so it appears on the first run without the
column. The drift gate (`--fail-on-drift`, or **Don't write output when an input drifts**, which is on by default) is
separate: a column the previous run had and this one lacks is an input change, so the output is held back, still with
these lines.

## Column types

Every import reads its values as text and picks each column's type from all of its values, not a sample: `BIGINT`,
exact `DECIMAL(p,s)` for plain decimals such as amounts, `DOUBLE` for other numbers, `BOOLEAN` (true/false), `DATE`,
and `TIMESTAMP` (values with a UTC offset are converted to UTC). Anything that would change in conversion stays text:
leading zeros (`00123`), integers too long for 64 bits (long identifiers), and decimals of more than 38 digits. XLSX
cells are read as stored, not as formatted, so a number format never rounds a value. A UTF-8 file with invalid bytes is
refused instead of altered; choose its encoding in the import options. A contract column declared `type: string`
accepts whatever type was inferred and binds it as text. `inspect` reports each column's `storedType`.

## Resource limits

Datamancer processes snapshot-backed data in DuckDB, which can spill to disk for supported operations. At startup the
backend sizes its engine from the host and logs the result (`engine budget: …`): a quarter of physical memory
(256 MiB–8 GiB), half the CPUs (2–8 threads) and half the free disk space under the data directory for spill files
(1–64 GiB). These are cooperative limits, not an OS-level cap. Override them with `DATAMANCER_DUCKDB_MEMORY` (e.g.
`4GB`), `DATAMANCER_DUCKDB_THREADS` and `DATAMANCER_DUCKDB_SPILL`.

Reference measurement (Linux, 16 CPUs, 27 GB RAM, NVMe): a 1.3 GB, 20M-row CSV ran import, trim, lowercase, a full sort,
deduplication, group-by and export headlessly in about 34 s. On that snapshot, the first grid page took about 0.9 s
for a numeric sort or filter and 2.2 s for free-text search across all columns. These are measurements, not size or
speed guarantees. Reproduce them with `make bench-large` (`DATAMANCER_BENCH_ROWS` changes the size). Allow disk
space for snapshots, intermediate results and spill; the amount depends on the recipe and data.

## Back up and restore

 `datamancer-backend restore <archive>` restores a backup made in the app (Settings → Back up…) into an empty data directory (`DATAMANCER_DATA_DIR`, default `~/.datamancer`) while the app is closed. If the restore process is interrupted before it finishes publishing, rerun the restore against the same data directory; it rolls back the unfinished attempt before retrying. Do not remove the restore files manually.

`datamancer-backend restore --verify <archive>` checks archive integrity, SQLite integrity and the presence of archived snapshots referenced by the database. It does not scan Parquet contents or verify snapshots outside the data directory. Invalid archives are rejected before publishing restored data.

## Commands for scripts and agents

Machine-readable commands let scripts, CI jobs and coding agents write and check recipes without guessing. None needs the desktop app, and none writes anywhere except standard output and a throwaway scratch directory.

| Command | What it does |
|---|---|
| `datamancer-backend steps [--json]` | Lists every step with its parameters, an example and the [expression language](expressions.md). |
| `datamancer-backend steps --schema` | Prints a JSON Schema for `workflow.v1` recipes, generated from the same catalog. |
| `datamancer-backend test --recipe FILE [--json]` | Checks a recipe without data and reports errors by step number, step ID and field. Exit `0` valid, `1` invalid. Add `--cases DIR` to also run [regression cases](#recipe-regression-cases). |
| `datamancer-backend inspect --input FILE [--samples]` | Prints row count, inferred column types, null rates, blank counts (null, empty or spaces; issue type `blank_values`), unique rates, patterns, detected issues and suggested steps as JSON. **No cell values** unless you add `--samples`. |
| `datamancer-backend inspect --input FILE --draft [--out FILE] [--json]` | Drafts a recipe from an issue scan of the file: trim, lowercase, email validation, duplicate removal, plus a disabled date-parsing step where formats are mixed. Reads no cell values and never runs the recipe. Problems it can't fix safely (mostly empty columns, mixed types, outliers) are listed for review. `--out` refuses to overwrite a file. The desktop app offers the same draft as **Suggest steps**. |
| `datamancer-backend run --dry-run --recipe FILE --input FILE [--limit N]` | Runs the recipe on a scratch copy and prints JSON: rows in and out for every step, values emptied, drift, and the first `N` result rows (default 10, at most 100). Exit codes match `run`; nothing is written or remembered. |
| `run … --json`, `test … --json` | Add a JSON summary on stdout. Exit codes and stderr messages are unchanged. |

`run --dry-run` and `inspect` use a temporary data directory, so they never change a contract, baseline or step cache. `run --dry-run` returns result rows, so use it only with data you are willing to show the caller. The catalog is checked by tests against the engine's operation list and against every shipped example recipe.

## Compare steps

A `compare` step is an ordinary ordered workflow step. The current pipeline dataset is the expected side; `params.input` names the reference (actual) input. The reference can be prepared with a bounded, ordered `reference_steps` list, which runs only against that named input. The step replaces the pipeline dataset with findings, so later `filter_rows`, `sort_rows`, or `select` steps consume findings rather than the original rows.

### Ignoring spacing or case in a field

Compared fields are exact by default, and only keys have a `normalization` setting. To ignore spaces or case in a value, set an expression on **both** sides of the field. Each expression names that side's own column:

```yaml
fields:
  - expected: phone
    actual: phone_number
    expected_expression: "replace(phone, ' ', '')"        # ignore spaces
    actual_expression: "replace(phone_number, ' ', '')"
  - expected: email
    actual: email
    expected_expression: "lower(email)"                   # ignore case
    actual_expression: "lower(email)"
```

Findings then show the expression results, not the original text.

### Dates written in different formats

To compare dates that the two files write differently, read each side with `strptime` and its own format:

```yaml
fields:
  - expected: order_date      # 31/12/2025
    actual: order_date        # 12/31/2025
    expected_expression: "CAST(strptime(NULLIF(TRIM(order_date), ''), '%d/%m/%Y') AS DATE)"
    actual_expression: "CAST(strptime(NULLIF(TRIM(order_date), ''), '%m/%d/%Y') AS DATE)"
```

Use `strptime`, not `try_strptime`: `strptime` fails the run on a value it cannot read, while `try_strptime` turns it into an empty value, and two empty values compare as equal. If one side is already imported as a date (`2025-12-31`), set the expression on the text side only.

### Cleaning the reference

Steps placed before the `compare` step clean only the expected side. To clean the reference dataset, list the transforms in the compare step's `reference_steps`; a second workflow pipeline for it does not exist. (A field's `actual_expression` can convert that one compared value, but not a key and not the dataset.)

```yaml
params:
  input: replacement
  reference_steps:
    - {op: parse_currency, column: balance}
```

A value a parse or cast step cannot read becomes empty, and two empty values compare as equal. The run counts values that had content and were emptied by a `reference_steps` entry which keeps every row in place (parsing, validation, `cast`, or a `derived` expression that replaces a column; not row filters or dedup) in the compare step's metrics (`referenceEmptied` in `--json`) and warns about them; they do not count towards `max_emptied` limits. Check that warning before trusting a pass.

To require a minimum reference size, for example so a truncated replacement export fails, put a row-count check in `reference_steps`:

```yaml
params:
  input: replacement
  reference_steps:
    - {op: assert, params: {check: row_count, min: 1000}}
```

An `assert` step placed before or after `compare` in the workflow does not count the reference: before, it counts the expected dataset; after, it counts findings. A failed check rejects the run with exit `3`.

The desktop app lists these steps but edits to them are made in the recipe. **Compare with…** starts a new comparison of the original input: the current workflow's cleaning steps are not carried into it.

Compare keys are positional mappings and may declare explicit normalization such as `trim` or `lowercase`. Fields may map renamed columns and use the existing typed expression language with `expected_expression` and `actual_expression`; numeric fields can declare absolute and/or relative tolerance. Values remain typed for comparison, while findings expose typed display/value metadata and stable side-qualified source row IDs. Null keys and duplicate keys are findings, not an implicit first-row match. A tolerance on a field with an expression needs both sides to be numbers, or the run is rejected. A field with an expression that has a number on either side is compared as exact decimals: a floating point value is rounded to 18 decimal places, and any other value that is not a number, or has more than 18 decimal places, fails the run.

The guided setup's **Read as a number** follows the same rule. It accepts digits with an optional sign, decimal point and exponent, and ignores underscores between digits, so `1_000` and `1e3` both read as 1000. Commas are refused. Blank stays empty. A number column that was already imported as floating point keeps the precision it was imported with.

Tolerances are flat keys on the field mapping, written as YAML numbers. There is no nested `tolerance` block:

```yaml
fields:
  - {expected: balance, actual: balance, absolute: 0.05}   # differ by at most 0.05
  - {expected: rate, actual: rate, relative: 0.001}        # differ by at most 0.1%
```

A key mapping accepts `expected`, `actual`, `normalization` and `cast`; a field mapping accepts `expected`, `actual`, `absolute`, `relative`, `expected_expression`, `actual_expression` and `timezone`. `left` and `right` are older spellings of `expected` and `actual`. Any other key is an error, so a misspelt setting cannot silently leave a comparison exact.

A field needs `timezone` when either side is a date and time, including the result of an expression. It takes `UTC` or an IANA zone name such as `Europe/Berlin`; offsets (`+02:00`), `Local` and misspelt names are refused.

**With `timezone: UTC`, times without a zone are read as UTC.** A time with an offset (`10:00+02:00`) is converted to UTC on import, so it equals `08:00` written without one.

**With any other zone, times without a zone are read as local times in that zone**, and times that had an offset stay the instant they were. To do this safely, each compared column must record which kind it is:

- Imports of CSV, Excel, JSON, Parquet and SQLite record it for every timestamp column. A CSV, Excel or JSON column that mixes times with and without offsets, or writes an offset without seconds (`10:00+02:00` or `10:00Z`), stays text and is refused. A SQLite date/time column that mixes them imports as before but is unknown, as is any declared date/time column read by a custom import query.
- Built-in steps keep the record for values they do not rewrite. A rewritten column, a computed column, a pivot column, and a union of different kinds are unknown.
- Custom SQL and computed columns are unknown unless they yield `TIMESTAMP WITH TIME ZONE`, for example `strptime(text, '%Y-%m-%d %H:%M%z')`. An expression that is only a column name keeps that column's record. There is no way to declare a computed zone-less time as local.
- Datasets imported by an earlier version are unknown. Reimport the source; stored data is never rewritten or guessed.

The compare fails, naming the field, when a column is unknown or not a timestamp, or when any row holds a local time the clocks skipped (spring forward) or showed twice (autumn). Keys are matched as stored and are never converted, so a timestamp key must record the same kind on both sides. Findings show the zone: a time without one as `2025-01-15 10:00:00 Europe/Berlin = 2025-01-15 09:00:00 UTC`, one with an offset as its UTC value. No DuckDB extension is needed.

Desktop and headless runs use the same comparison engine. By default, findings other than matches and tolerated
numeric differences reject the run. A compare step can set `params.fail_on` to the categories that should reject it;
use `fail_on: []` to make the findings advisory. On rejection, `run` exits `3` without publishing the destination.
With `--report`, it still writes an HTML report with counts, the policy, and a bounded selection of findings.

**The run report contains cell values.** Its finding samples show keys and expected and actual values, and it also
names input files, the output path and columns, and quotes any error message. Error messages, and therefore logs,
stored run history and lineage files, can contain cell values too. Treat all of these like the data itself; share
the `--readiness-report` file instead.
See the [customer comparison quickstart](../../README.md#compare-two-customer-exports-from-the-cli) for a runnable example.

## Recipe regression cases

`datamancer-backend test --recipe FILE --cases DIR` runs a recipe against case folders, each with a `case.json` (inputs, expected exit code, expected output CSV), and prints a row diff on failure. See `examples/sample-reconciliation/cases`.
