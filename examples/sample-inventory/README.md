# Sample: reorder report

A stock export from two warehouses and a supplier list. The workflow finds
items at or below their reorder point and lists them by supplier, ready to
send purchase orders.

| File | What it shows |
|------|---------------|
| `stock-2025-05.csv` | 24 rows; counts like `18 pcs`, ` 63 ` and `n/a`, warehouse names in mixed case |
| `stock-2025-06.csv` | Next month: `on_hand` is renamed `qty_on_hand`, more unreadable counts, and a new item from supplier `SUP-9`, which is not in the supplier list |
| `suppliers.csv` | The reference input joined by `supplier_id` |
| `reorder.recipe.yaml` | 8 steps: tidy warehouse names, strip units, read counts as numbers, keep low stock, label urgency, join suppliers, check every item has a supplier, sort |

In the app: **Home → More samples → Reorder report**.

From a terminal:

```bash
datamancer-backend run --recipe examples/sample-inventory/reorder.recipe.yaml \
  --input examples/sample-inventory/stock-2025-05.csv \
  --input suppliers=examples/sample-inventory/suppliers.csv \
  --out reorder-2025-05.csv --data-dir /tmp/datamancer-inventory
# datamancer: step "Read counts as numbers (blank if unreadable)": 1 value(s) became empty in on_hand
# datamancer: 24 rows in → 9 rows out → reorder-2025-05.csv

datamancer-backend run --recipe examples/sample-inventory/reorder.recipe.yaml \
  --input examples/sample-inventory/stock-2025-06.csv \
  --input suppliers=examples/sample-inventory/suppliers.csv \
  --out reorder-2025-06.csv --data-dir /tmp/datamancer-inventory
# datamancer: drift: supplier_id: 1 new value(s): SUP-9
# datamancer: … check failed: supplier_name is 90.0% filled in, below the required 100%
# exit code 3; reorder-2025-06.csv is not written
```

June stops at the check step: an item without a supplier would be silently
left off every purchase order. Add `SUP-9` to `suppliers.csv` and rerun.
June also has three unreadable counts; `on_hand` allows at most two
(`max_emptied: 2`), so fixing the supplier alone still stops the run until the
counts are corrected.
