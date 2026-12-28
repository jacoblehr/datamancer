# Balance migration

Check that account balances survived a migration. The new system prefixes account numbers with `GL-`, and the recipe
allows a difference of `0.05` for rounding.

Expected findings:

- `GL-1100` and `GL-4000`: within tolerance, listed but not a blocker.
- `GL-2100`: balance differs (`-845.20` became `-854.20`).
- `GL-5000`: two rows in the new system (duplicate key). A duplicated key is not matched, so the legacy account is
  also reported missing.
- `GL-6000`: missing from the new system.

In the app: **Home → Samples → Balance migration**.

## CLI

From the repository root, with the [backend built](../../docs/guides/getting-started.md):

```bash
target/bin/datamancer-backend run \
  --recipe examples/sample-balance-migration/balances.recipe.yaml \
  --input examples/sample-balance-migration/legacy-balances.csv \
  --input migrated=examples/sample-balance-migration/migrated-balances.csv \
  --data-dir target/balance-rehearsal --out target/balances.csv \
  --report target/balance-rehearsal.html
```

Exit `3` is expected. No output CSV is published, but the report is written.
