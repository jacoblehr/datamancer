# Large, messy orders CSV

Generate a repeatable synthetic data set for the existing [monthly orders workflow](README.md). The default is **1,000,000 data rows** (roughly 100 MiB of CSV); use `--rows 10000` for a quick trial or `--rows 5000000` for a larger one. The generator uses Python 3's standard library, streams rows to disk, and refuses to overwrite an existing file. No real customer data or download is needed.

The export includes duplicate order rows, test orders, invalid and padded emails, inconsistent region codes, three date formats, and three currency formats. Some names include commas, quotes, or accented characters. Product codes match the sample's price list. There is no randomness: the same row count produces the same file.

## Generate and open it

From the repository root:

```bash
mkdir -p target/examples
python3 examples/sample-orders/generate-large.py target/examples/orders-1000000.csv
```

`target/` is ignored by Git. Allow additional disk space for Datamancer's snapshots, intermediate results, and exports; the CSV size is not the total disk usage.

In the desktop app, open the **Monthly orders** sample, then import the generated CSV as its **primary** input. Leave the `prices` reference set to `price-list.csv`. Check both under **Next run uses**, then run the workflow. For a controlled test, use a fresh sample project rather than changing the inputs of an existing project you rely on.

## Run from the terminal

With `datamancer-backend` on `PATH`, run from the repository root:

```bash
sample=examples/sample-orders
work=$(mktemp -d)
datamancer-backend run --recipe "$sample/monthly-orders.recipe.yaml" \
  --input target/examples/orders-1000000.csv --input "prices=$sample/price-list.csv" \
  --out "$work/clean.csv" --data-dir "$work/data"
```

For the default million-row input, expect **980,000 clean rows**: 10,000 test orders are filtered out and 10,000 re-exported rows are deduplicated. The accepted result has 20,000 invalid email values blanked, no blank parsed dates or amounts, and no unmatched price-list rows. Removing the `Strip "USD" suffix` step makes the corresponding amounts fail to parse; try that on a smaller generated file first to see the effect in **Runs**.

This is a messy-data example, not a benchmark or a memory guarantee. Use `make bench-large` for the separate repeatable performance test.
