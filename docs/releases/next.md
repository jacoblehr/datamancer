# Unreleased

## Unattended runs no longer require unused columns

Command-line, scheduled and watched-folder runs now follow the same rule as runs in the app: a missing column stops a
run only if a step or rule uses it. Before, they stopped on any missing required column (exit `2`, or **Needs review**
in the inbox). Reference inputs follow it too: a compare no longer stops because its reference lacks a column it does
not read.

**The one exception:** a column with **Required** unticked (`required: false`) never stops a run, even when a step uses
it. As before, it is filled with empty values; it is now listed wherever a run lists missing columns.

**This changes what automation writes: a run that used to stop can now succeed, and its output no longer has the
column.** Check anything downstream that expects a column your steps never use.

- `run` prints `Not in this file (not used): …`, `New in this file: …` and `The output no longer includes: …` on standard
  error; `Not in this file (filled with empty values): …` names filled columns; `--json` has `notInFile`, `filledEmpty`,
  `newColumns` and `droppedColumns`. The exit code of a passing run is still `0`.
- A watched folder's recent activity reads `Succeeded · left out: …`; run history names the columns.
- The drift gate (`--fail-on-drift`, or **Don't write output when an input drifts**, on by default) still holds output
  back when the previous run had the column.

See [missing columns](../guides/headless.md#missing-columns).

## Also changed

- The column review says in plain words which column is missing; **Copy details** keeps the full technical text.
- The run bar and publish row take at most two lines each. The bar counts column changes; **Details** names them.

## Blank values

- Profile counts blank values: null, empty text, or only spaces, control or zero-width characters. A column over 20%
  blank, or an identifier column (`id`, `uuid`, `guid`, `key`) with any blank, raises an observation whose rows you can
  open. The grid and previews show `null` and `empty` as words and draw hidden characters as marks.
- **Changed output of `inspect`:** the issue type `high_null_rate` is now `blank_values`, and its `affectedRows` counts
  all blank values, not only nulls. Each column also reports `blankCount`. `nullRate` is unchanged. Update scripts that
  match on `high_null_rate`.
- Profiles saved by an earlier version are recomputed from their snapshot the next time they are read.
- Saved checks behave as before. "A column is filled in" is now named "Share of values that are not null": it counts
  empty text and spaces as filled. Use "Values are not blank" to reject them.

## Still in the output

- After a successful run, the workflow lists what is still wrong in the output, whether each line is new, more, fewer or
  the same as in the previous run, and what your steps fixed. Each remaining line opens its rows. Observations never
  block publishing.
