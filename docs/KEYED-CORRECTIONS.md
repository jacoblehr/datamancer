# Repeatable data fixes

Add each fix as its own operation in the workflow. The step editor's **Cleanup** group lists the individual operations;
there is no Corrections step to add. Each operation can be previewed, disabled, or reordered independently.
The source data is never edited.

| Fix | Operation | Recipe fields in addition to `op` |
|---|---|---|
| Replace text | Find and replace (`replace`) | `column`, `params.from`, `params.to`, optional `params.mode` |
| Fill null or empty cells | Fill empty values (`fill_null`) | `column`, `params.value` |
| Standardize a value | Map values (`map_enum`) | `column`, `params.mapping` (for one fix, supply one pair) |
| Remove surrounding whitespace | Trim whitespace (`trim`) | `column` |
| Normalize case | `lowercase`, `uppercase`, or `titlecase` | `column` |

Parsing, validation, and column-type conversion also have their own operations in the step picker. Select multiple
columns (or use `columns: [first, second]` in YAML) to apply the same cell operation and settings to each column in
one pass. Use separate steps for different settings or when one operation depends on another's output.

For example, choose **Find and replace**, select `label` and `alternate_label`, and set **Match mode** to **Whole cell only**.
Enter `ha` in **Find** and `HA` in **Replace with**. In a recipe, the step looks like this:

```yaml
steps:
  - id: normalize-label
    op: replace
    columns: [label, alternate_label]
    params: {from: 'ha', to: 'HA', mode: exact}
```

This changes cells equal to `ha` in either selected column; it does not change `haha`, `Ha`, nulls, or unselected
columns. Omit `mode` to replace matching text anywhere in the cell. If a fix must target a particular row key instead of every matching value, use a
[conditional expression](guides/expressions.md) that checks the key.

## Replace from a reference input

For a lookup table of reviewed values, add **Replace from input** (`replace_from_input`) from **Cleanup**. Select the
reference dataset, shared key, target column, and replacement column. Preview the result before saving. This operation
replaces one target column; add a separate step for a different target or a different transformation.

Existing recipes using `apply_corrections` are read as `replace_from_input`. When updating YAML by hand, change `op`;
the input, key, and replacement parameters stay the same.

### Example

`customers.csv`:

```csv
customer_id,label
C-02,East
C-01,Old label
```

`reviewed.csv`:

```csv
customer_id,replacement
C-01,New label
```

`correct-label.recipe.yaml` (a user-created recipe file):

```yaml
version: workflow.v1
name: Correct customer label
inputs:
  - id: main
  - id: corrections
    required: true
steps:
  - id: correct-label
    name: Correct label
    op: replace_from_input
    column: label
    params: {input: corrections, key: customer_id, value: replacement}
```

```bash
datamancer-backend run --recipe correct-label.recipe.yaml \
  --input customers.csv --input corrections=reviewed.csv \
  --out corrected.csv --data-dir ./datamancer-data
```

`corrected.csv`:

```csv
customer_id,label
C-02,East
C-01,New label
```

Keys match exactly: no trimming, case folding or type coercion. A correction key must be nonblank, appear only once in the correction table, and match exactly one main row. Unrelated main rows pass through unchanged, even if their keys repeat. Replacement values must be non-null text; clearing a field or changing the key is not supported. A rejected run leaves an existing export unchanged.
