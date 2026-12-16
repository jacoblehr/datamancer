# Sample: statement reconciliation

Compare synthetic bank statement rows with a ledger by **exact transaction ID**. Amounts are signed integer minor units (for example, `-1250` is a debit of 12.50). This is a statement-side report: it does not detect ledger-only transactions (such as `TX-Z`), do fuzzy matching, or perform full accounting reconciliation. The sample assumes a single currency and non-null ledger amounts, so a blank joined ledger amount means no match. Neither input is edited.

## Desktop

1. Open **Home → More samples → Statement reconciliation**. Open the installed workflow. Confirm the statement is `statement-2025-01.csv` and the `ledger` reference is `ledger.csv`.
2. Run the workflow. Open the result from the run history and export it as CSV. January produces the three rows below, sorted by transaction ID.
3. Select the installed `statement-2025-02.csv` as the primary input and keep the same ledger. The recipe already recognizes `bank_txn_id` as an alias for `transaction_id`. Run again and expect the two February rows below.
4. Import `statement-duplicate.csv` from this directory and select it as the primary input. Run again. In the failed run details, look for **Statement IDs must be unique after matching**. The run has no result to export. This fixture is not installed by the gallery.

## CLI

From the repository root, with `datamancer-backend` on `PATH`:

```bash
sample=examples/sample-reconciliation
work=$(mktemp -d)
run_statement() {
  datamancer-backend run --recipe "$sample/reconciliation.recipe.yaml" \
    --input "$sample/$1" --input "ledger=$sample/ledger.csv" \
    --out "$work/$2" --data-dir "$work/data"
}

run_statement statement-2025-01.csv jan.csv
run_statement statement-2025-02.csv feb.csv
cp "$work/feb.csv" "$work/accepted.csv"
rc=0
run_statement statement-duplicate.csv accepted.csv || rc=$?
test "$rc" -eq 3
cmp "$work/feb.csv" "$work/accepted.csv"
```

`jan.csv`:

```csv
transaction_id,statement_minor,ledger_minor,status
TX-A,-1250,-1250,matched
TX-B,200,,missing_in_ledger
TX-C,450,400,amount_mismatch
```

`feb.csv`:

```csv
transaction_id,statement_minor,ledger_minor,status
TX-C,400,400,matched
TX-D,500,,missing_in_ledger
```

The left join keeps every statement row. The join itself refuses a ledger that repeats a transaction ID (it would multiply a statement row), and a uniqueness check after the join rejects duplicate statement IDs; both exit `3`. The duplicate fixture exits `3` and leaves the previously accepted CSV unchanged. Remove the temporary directory after reviewing the outputs: `rm -r -- "$work"`.

## Regression cases

`cases/` holds three regression cases (January, February, duplicate IDs). Each folder has a `case.json` naming the inputs, the expected exit code and, when the run should export, an expected CSV. Run them after changing the recipe:

```bash
datamancer-backend test --recipe reconciliation.recipe.yaml --cases cases
```

Each case runs in a fresh data directory. A mismatch prints the exit code or the rows only in the expected (`-`) or actual (`+`) output, and the command exits `1`.
