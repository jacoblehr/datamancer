# Invoice migration

An end-to-end rehearsal for moving open invoices to a new system: 240 synthetic legacy invoices and the new system's
export. The two systems format the same data differently:

| Value | Legacy | New system |
|---|---|---|
| Company | `au01` | `AU01` |
| Invoice number | `INV-001001` | `1001` |
| Invoice date | `04/03/2024` (day/month/year) | `2024-03-04` |
| Customer | `c-0042` | `C0042` |

Invoice numbers repeat across companies, so the key is company **and** invoice number. The recipe reformats the legacy
side, then compares date, customer and amount.

Expected findings:

- `AU01` 1094: customer differs (`C0057` became `C0058`).
- `NZ01` 1029: date differs (day and month swapped, 4 March became 3 April).
- `NZ01` 1052: amount differs (`1268.50` became `1286.50`).
- `AU01` 1106 and `NZ01` 1021: missing from the new system.
- `AU01` 9001: unexpected in the new system.

In the app, choose **Try the invoice migration sample** on Home (**Open sample** in v0.1.1), run the workflow and open
**Compare**.

## CLI

From the repository root, with the [backend built](../../docs/guides/getting-started.md):

```bash
target/bin/datamancer-backend run \
  --recipe examples/sample-invoice-migration/invoices.recipe.yaml \
  --input examples/sample-invoice-migration/legacy-invoices.csv \
  --input migrated=examples/sample-invoice-migration/migrated-invoices.csv \
  --data-dir target/invoice-rehearsal --out target/invoices.csv \
  --report target/invoice-rehearsal.html
```

Exit `3` is expected. No output CSV is published, but the report is written.
