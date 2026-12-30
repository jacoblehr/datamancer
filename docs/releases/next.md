# Unreleased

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
