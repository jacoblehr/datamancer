# Sample: monthly orders

A small, deliberately messy dataset that exercises the whole recurring loop:
**import → profile → build steps → run → next month's file → review drift → export**.

| File | Rows | What's wrong with it (on purpose) |
|------|------|-----------------------------------|
| `orders-2025-01.csv` | 39 | Padded names/emails, upper-case and invalid emails (`carol@example`, `ines@@example.pt`), region codes `N`/`north`/`W`/`west `, amounts as `$1,080.00`, `$ 95.00`, `85.50 USD`, three date formats, `test` orders, 3 re-exported duplicate rows |
| `orders-2025-02.csv` | 43 | The vendor renamed `email` → `customer_email` and `qty` → `quantity`, added a `coupon_code` column, and a new region `Central` appears |
| `orders-2025-03-missing-sku.csv` | 23 | The required `sku` column is missing, so the run can't start |
| `price-list.csv` | 6 | Reference input joined on `sku` |
| `price-list-2025-02.csv` | 8 | Hardware prices up 10% and two new SKUs |

Recipes:

- `monthly-orders.recipe.yaml` has 12 steps: trim, lowercase, validate email, `map_enum` regions, strip the `USD` suffix,
  parse the currency, parse dates, remove test orders, dedupe on `order_id`, join the price list, and sort.
- `regional-summary.recipe.yaml` keeps paid orders and uses a SQL step to roll revenue up by region and category.
  Feed it the output of the first recipe.

## 1. Headless walkthrough (works today)

```bash
go build -o /tmp/refinery-backend ./src/backend
cd examples/sample-orders
R="/tmp/refinery-backend run --data-dir /tmp/refinery-demo"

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
- **The `USD` suffix trap.** Delete the `strip-currency-code` step and rerun January. Six amounts come out blank, yet the
  run still "succeeds". This is gap UX-14 in [`docs/DESIGN-AUDIT.md`](../../docs/DESIGN-AUDIT.md): parse failures should
  show in the run summary.
- **Noisy drift.** February also reports `customer: 5 new value(s)` from the raw, untrimmed names. Free-text columns need
  a per-column drift policy (roadmap item F-6).

## 2. In-app walkthrough (manual until the sample project ships)

The app can't import YAML recipes yet (audit item UX-3), so build the workflow by hand. The process takes about 10 minutes and
touches every screen:

1. **Home** → drop `orders-2025-01.csv`. A project named after the file opens on the dataset tab.
2. **Dataset → Profile.** Look for the issue cards on `email` and `amount`, and the region values in the top-values chart.
3. Sidebar → **New workflow** → "Monthly orders". Choose **Import file** → project dataset `orders-2025-01`.
4. Add the steps from the recipe in order. For each step: pick the operation group, select the column, **Preview**, then
   **Apply**. Useful previews:
   - `parse_currency` on `amount` *before* adding the replace step: the diff shows the parse failures.
   - `dedup_rows` on `order_id`: the full-dataset summary reports 3 rows removed.
   - `join`: set **Or: a new file on every run** to `prices`. The left panel then shows a *Reference inputs* picker.
     Import `price-list.csv` there.
5. **Run** (Ctrl+Enter). The first run captures the input contract and reports "First run — nothing to compare yet".
6. **Contract.** Add `customer_email` as an alias of `email` and `quantity` as an alias of `qty`.
7. **Replace data** → import `orders-2025-02.csv`, set the `prices` reference to `price-list-2025-02.csv`, and run again.
   The run summary lists the drift (new column, `Central`).
8. **History.** Compare the two runs, reopen January's output, and re-export it.
9. Replace data with `orders-2025-03-missing-sku.csv` and run. The binding review blocks on `sku`.
