# SQL expressions

`derived` and `filter_rows` steps take a **SQL expression**, written with `lang: sql`:

```yaml
- {id: total, type: transform, op: derived, outputColumn: line_total,
   params: {lang: sql, expression: "round(quantity * unit_price, 2)"}}
- {id: billable, type: transform, op: filter_rows,
   params: {lang: sql, expression: "status IN ('paid', 'shipped') AND unit_price > 0"}}
```

It is typed: arithmetic (`+ - * /`, `//` for integer division, `%`), `AND` / `OR` / `NOT`, comparisons, `IN`, `BETWEEN`, `LIKE`, `CASE`, `coalesce`, `CAST` / `TRY_CAST`, and string, number and date functions such as `lower(trim(name))`, `year(d)` or `date_diff('day', a, b)`. Text goes in single quotes and `=` tests equality; double quotes name a column. An empty value is NULL and propagates (`NULL * 2` is NULL, and `qty <= 5` is not true when `qty` is empty); use `coalesce(qty, 0)` to say what an empty value should mean. In a filter, an empty result counts as not true, so *keep* drops those rows and *remove* keeps them. See `examples/line-totals.recipe.yaml`.

**Common cleaning as one step.** Most cleaning that might call for its own step is a single `derived` expression, and the editor's **Insert an example** picker (and `refinery-backend steps --json`, under `cookbook`) lists 18 tested ones: keep only digits, collapse repeated spaces, first characters, join columns, fill from another column, round an amount, number from text with a currency symbol, divide without failing on zero, parse a day/month/year date, year and month, days between dates, label by threshold, strip accents, domain of an email, treat empty text as missing, and filters for a date window, a list of values and "present". Each is run against the engine by a test. What an expression cannot do is work across rows (fill down, rank, running totals, unpivot); those would be new steps, added when a real workflow needs one.

A SQL expression is parsed by DuckDB and accepted only if every part is on an allow-list, so it cannot read files or the environment, run subqueries, aggregates or window functions, or use anything that changes between runs (`random`, `now`, `current_date`, `uuid`): a replayed run must reproduce the original. Use a fixed date instead of today's. `refinery-backend steps --json` lists the allowed functions, and `refinery-backend test` checks an expression before any data is read; a misspelled column is reported when the step previews or runs, with DuckDB's suggestion.

Every `derived` and `filter_rows` step must set `params.lang: sql`. The earlier classic language is no longer supported. Rewrite old expressions before adding the flag: use `=` instead of `==`, `CASE` instead of `if(a, x, y)`, and `coalesce` when a missing value should count as empty text or zero.
