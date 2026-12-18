# Step lab: runnable Datamancer examples

Six short recipes isolate capabilities that can be hard to spot in a longer workflow. All inputs are synthetic. Start with a lesson here, or use the coverage map to find a larger sample. Every catalogued step appears in at least one shipped recipe; this is not meant to enumerate every SQL function or parameter combination.

## Pick a lesson

| Recipe | Primary input | What to inspect |
| --- | --- | --- |
| [Text cleanup and extraction](text.recipe.yaml) | `vendors.csv` | Whitespace and case normalization, regex and URL validation, splitting SKU prefixes, extracting numeric suffixes without losing leading zeros, and extracting domains from email addresses. `V-02`'s invalid fields go blank; the row stays. |
| [Parsing and shaping](types.recipe.yaml) | `survey.csv` | Rename vendor headers, parse numbers and booleans, extract a JSON key, select columns, sort, and then take a slice. `S-03` keeps its ID but the unparseable fields are blank. The sort runs **before** the slice. |
| [Replace from a reviewed input](replace-from-input.recipe.yaml) | `products.csv` | Bind `approved.csv` as `approved`. Replace one text field by exact key and leave the other rows untouched. Binding `ambiguous.csv` instead fails with exit `1` and publishes nothing. |
| [Stable pivot and row check](pivot.recipe.yaml) | `tickets.csv` | Count explicit priority buckets per team. `low_tickets` stays in the output with zeros even though no input row has that priority. The sample expects two team rows; the one-team case fails with check exit `3`. |
| [Scalar SQL expression tour](expressions.recipe.yaml) | `invoices.csv` | Filter invoice rows and derive review columns from text, numbers, dates and missing values. `INV-01` has two complete packs and three leftover units; `INV-02` keeps blank division results, and `INV-03` stays visible even when parsing fails. |
| [Window query in a SQL step](rank.recipe.yaml) | `tickets.csv` | Find the top two tickets per team with `row_number() OVER (...)`. Explicit priority ordering and a ticket-ID tie breaker keep the result stable. Window functions belong in a SQL step, not in a scalar expression. |

### Run the lessons

On desktop, open a project and use the command palette's **Import workflow recipe** action. Import the required CSV as the primary input and select any named reference in **Inputs**. Click individual steps to examine intermediate results, or click **Run** to see the final output. These lessons are importable examples, not additional gallery cards.

From the repository root, with `datamancer-backend` on `PATH`:

```bash
lab=examples/step-lab
work=$(mktemp -d)

# Run one lesson and keep its output.
datamancer-backend run --recipe "$lab/expressions.recipe.yaml" \
  --input "$lab/invoices.csv" --out "$work/expressions.csv" --data-dir "$work/data"

# Or run all lesson cases in scratch data directories.
for lesson in text types replace-from-input pivot expressions rank; do
  datamancer-backend test --recipe "$lab/$lesson.recipe.yaml" --cases "$lab/cases/$lesson" || break
done
```

For the replace-from-input recipe, pass `--input "$lab/products.csv" --input "approved=$lab/approved.csv"`. The [case folders](cases/) show complete expected CSVs, including intentional blanks, and two failures that must not publish output. The Go suite runs all the lesson cases and checks that the full example collection covers the step catalog.

The pivot's failure fixture contains tickets for only one team. Don't rely on its row-count check to reject a header-only CSV: in the CLI walkthrough, a completely empty import produced an empty export instead.

## Operation coverage map

| Capability | Examples |
| --- | --- |
| `trim`, `uppercase`, `validate_url`, `validate_regex`, `extract_domain`, `extract_regex`, `split` | [Text lab](text.recipe.yaml) |
| `lowercase`, `titlecase`, `validate_email`, `map_enum`, `dedup_rows` | [Contact list cleanup](../sample-contacts/contacts.recipe.yaml) |
| `replace`, `parse_currency`, `parse_date`, `join` | [Monthly orders](../sample-orders/monthly-orders.recipe.yaml) |
| `fill_null`, `aggregate` | [Regional revenue](../sample-orders/regional-summary.recipe.yaml); [explicit pivot](pivot.recipe.yaml) is a variant of `aggregate` |
| `cast` | [Stock reorder report](../sample-inventory/reorder.recipe.yaml) |
| `rename_columns`, `parse_number`, `parse_boolean`, `parse_json`, `select_columns`, `sort_rows`, `slice_rows` | [Parsing and shaping lab](types.recipe.yaml) |
| `union`, `assert` (unique and fill rate) | [Support response triage](../sample-support/triage.recipe.yaml); [pivot lab](pivot.recipe.yaml) shows row-count bounds |
| `replace_from_input` | [Replace-from-input lab](replace-from-input.recipe.yaml) and [repeatable fixes guide](../../docs/REPEATABLE-FIXES.md) |
| `derived`, `filter_rows` | [Expression tour](expressions.recipe.yaml) and [line totals](../line-totals.recipe.yaml) |
| `sql` | [Window query lab](rank.recipe.yaml) |

## Expression patterns to try

- **Boolean logic:** `LIKE`, `IN`, `AND`, and `NOT` choose the input rows; `BETWEEN`, `OR`, and `IS NULL` appear in the review `CASE`.
- **Text:** normalize whitespace and accents, split an email, and combine fields with `concat_ws`. `nullif` turns empty text into NULL before `coalesce` supplies a fallback.
- **Numbers:** extract currency-like text with regex, use `TRY_CAST` for unreliable input, and round computed unit price. `//` gives whole packs and `%` gives leftovers. `nullif` on a zero denominator deliberately yields blank results.
- **Dates:** parse with `try_strptime` and an explicit format; use `CAST`, `strftime`, and `date_diff` to derive a month and elapsed days. The examples rely on input dates, not today's date.
- **Missing values and filtering:** compare the excluded draft with the retained `needs_review` rows. A syntactically valid predicate that evaluates to NULL is not true; don't rely on it to retain an incomplete record.

For more small, tested expressions, use **Insert an example** in the workflow editor or `datamancer-backend steps --json` and see [SQL expressions](../../docs/guides/expressions.md). Use the dedicated step where it reads clearly; use a SQL step when the operation genuinely needs to work across rows.
