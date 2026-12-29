# Unreleased

## Unattended runs no longer require unused columns

Command-line, scheduled and watched-folder runs now follow the same rule as runs in the app: a missing column stops a
run only if a step or rule uses it. Before, they stopped on any missing required column (exit `2`, or **Needs review**
in the inbox).

**This changes what automation writes: a run that used to stop can now succeed, and its output no longer has the
column.** Check anything downstream that expects a column your steps never use.

- `run` prints `Not in this file (not used): …`, `New in this file: …` and `The output no longer includes: …` on standard
  error; `--json` has `notInFile`, `newColumns` and `droppedColumns`. The exit code of a passing run is still `0`.
- A watched folder's recent activity reads `Succeeded · left out: …`; run history names the columns.
- The drift gate (`--fail-on-drift`, or **Don't write output when an input drifts**, on by default) still holds output
  back when the previous run had the column.

See [missing columns](../guides/headless.md#missing-columns).

## Also changed

- The column review says in plain words which column is missing; **Copy details** keeps the full technical text.
- The run bar and publish row take at most two lines each. The bar counts column changes; **Details** names them.
