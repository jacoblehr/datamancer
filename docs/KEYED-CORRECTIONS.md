# Repeatable keyed corrections

Use keyed corrections to replace **one text field** in a workflow. The original data is never edited. A correction table identifies each row to change by a shared text key and supplies its replacement value.

## Quick add in the workflow editor

1. Import the correction file into the project. Open the workflow, choose its main dataset, and select **Quick add corrections…** below the step list.
2. Select the correction dataset. The editor prefills a clear mapping from shared text headers when it can. Review the shared key, target field and replacement field. If there are several suggested fields, choose one independently. Other suggestions aren't applied; repeat Quick add for any other field you want to correct.
3. Choose **Preview corrections**. The count is for the full snapshot and excludes replacements identical to the original value. The grid pages through the result. If validation fails, the editor shows why and offers no corrected grid or step to add.
4. Choose **Add configured step**. The workflow appends a ready-to-run step and remembers its reference dataset. To rerun on a later correction file, replace that named input in the workflow's Inputs panel. Replaying a prior run uses the original recorded snapshots instead.

Cleanup presets are separate from keyed corrections. You can deselect any suggestion in a preset and preview and add just the step(s) you want.

## Data and recipe example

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
    type: transform
    name: Correct label
    op: apply_corrections
    column: label
    params: {input: corrections, key: customer_id, value: replacement}
```

```bash
refinery-backend run --recipe correct-label.recipe.yaml \
  --input customers.csv --input corrections=reviewed.csv \
  --out corrected.csv --data-dir ./refinery-data
```

`corrected.csv`:

```csv
customer_id,label
C-02,East
C-01,New label
```

Keys match exactly: no trimming, case folding or type coercion. A correction key must be nonblank, appear only once in the correction table, and match exactly one main row. Unrelated main rows pass through unchanged, even if their keys repeat. Replacement values must be non-null text; clearing a field or changing the key is not supported. A rejected run leaves an existing export unchanged.
