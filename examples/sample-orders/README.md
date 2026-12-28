# Sample: monthly orders

A small, deliberately messy dataset that exercises the whole recurring loop:
**import → profile → build steps → run → next month's file → review drift → export**.
For a larger run of the same workflow, [generate a synthetic million-row CSV](LARGE-DATA.md).

| File | Rows | What's wrong with it (on purpose) |
|------|------|-----------------------------------|
| `orders-2025-01.csv` | 39 | Padded names/emails, upper-case and invalid emails (`carol@example`, `ines@@example.pt`), region codes `N`/`north`/`W`/`west `, amounts as `$1,080.00`, `$ 95.00`, `85.50 USD`, three date formats, `test` orders, 3 re-exported duplicate rows |
| `orders-2025-02.csv` | 43 | The vendor renamed `email` → `customer_email` and `qty` → `quantity`, added a `coupon_code` column, and a new region `Central` appears |
| `orders-2025-03-missing-sku.csv` | 23 | The required `sku` column is missing, so the run can't start |
| `price-list.csv` | 6 | Reference input joined on `sku` |
| `price-list-2025-02.csv` | 8 | Hardware prices up 10% and two new SKUs |

Recipes:

- `monthly-orders.recipe.yaml` has 12 steps: trim, lowercase, validate email, `map_enum` regions, strip the `USD` suffix,
  parse the currency, parse dates, remove test orders, dedupe on `order_id`, check `order_id` is unique, join the price list, and sort.
- `regional-summary.recipe.yaml` keeps paid orders and uses a SQL step to roll revenue up by region and category.
  Feed it the output of the first recipe.

## 1. Headless walkthrough (works today)

```bash
go build -o /tmp/datamancer-backend ./src/backend
cd examples/sample-orders
R="/tmp/datamancer-backend run --data-dir /tmp/datamancer-demo"

# January: first run, which records the drift baseline.          → exit 0, 39 rows in → 30 out
$R --recipe monthly-orders.recipe.yaml --input orders-2025-01.csv \
   --input prices=price-list.csv --out /tmp/orders-2025-01.clean.csv

# Roll it up.                                                    → 11 region × category rows
$R --recipe regional-summary.recipe.yaml --input /tmp/orders-2025-01.clean.csv \
   --out /tmp/summary-2025-01.csv

# February with the drift gate on. The renamed columns match through contract aliases,
# but the new coupon_code column and the new region value Central count as drift.
#                                                                → exit 3, nothing written
$R --recipe monthly-orders.recipe.yaml --input orders-2025-02.csv \
   --input prices=price-list-2025-02.csv --out /tmp/orders-2025-02.clean.csv --fail-on-drift

# Accept the drift by running without the gate.                  → exit 0, new baseline
$R --recipe monthly-orders.recipe.yaml --input orders-2025-02.csv \
   --input prices=price-list-2025-02.csv --out /tmp/orders-2025-02.clean.csv

# March: a broken export.                                        → exit 2: required column "sku" is not mapped
$R --recipe monthly-orders.recipe.yaml --input orders-2025-03-missing-sku.csv \
   --input prices=price-list.csv --out /tmp/orders-2025-03.clean.csv
```

Things to notice:

- **Aliases.** February's `customer_email`/`quantity` never needed a mapping review. The contract lists them as aliases.
- **Emptied values are reported.** Each run prints lines like
  `datamancer: step "Blank out invalid emails": 11 value(s) became empty in email`. Delete the `strip-currency-code`
  step and rerun January: the runner reports that `Parse amount as currency` emptied 8 amounts (the `"… USD"` rows).
- **Drift is trimmed.** Values are compared after trimming whitespace, so padded customer names are not "new". February
  reports the real changes: the new `coupon_code` column and the region values `Central` and `west`. To stop tracking
  a free-text column's values, set `drift: stats` on it in the recipe (or `drift: ignore` to skip it).

## 2. In-app walkthrough

On the home screen, choose **Monthly orders** under **Samples**. Datamancer creates a *Sample: monthly orders* project, imports these
files, and opens the *Monthly orders* workflow with January and the price list already selected. A checklist in the
left panel guides you through the loop, ticking off each step as you do it:

1. **Profile the input:** the Profile tab shows invalid emails, region codes and `"USD"` amounts.
2. **Step through the workflow:** click a step to see its preview on the data as it arrives there (for example,
   *Parse amount* sees `85.50` because the previous step stripped `USD`).
3. **Run it** (Ctrl+Enter). The first run becomes the baseline. The run bar shows rows in → out and emptied values.
4. **Run next month's file:** set the input to `orders-2025-02.csv` and the prices to `price-list-2025-02.csv`.
   Check both files in **Next run uses** beneath the toolbar; clicking either filename focuses its selector. Then run again.
   The renamed columns map through the contract's aliases.
5. **Review what changed:** **Runs** lists the drift and what each step did. **Contract** shows the aliases and
   per-column drift settings.
6. **Schedule it:** the workflow is already a recipe file in the project's `workflows/` folder; **Recipe** shows its path and builds the headless command from section 1.

Then try `orders-2025-03-missing-sku.csv`: the column review names the file and the missing `sku`. No run starts.
Click **Choose another input** to return to the primary selector without changing the reference file.
