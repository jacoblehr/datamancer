# Sample: contact list cleanup

A CRM contact export with the usual problems: names in mixed case, emails with
stray spaces and capitals, two unusable emails, three ways of writing each
country, and the same person exported twice with different details.

| File | What it shows |
|------|---------------|
| `contacts-2025-q1.csv` | 24 rows; Ada Lovelace, Grace Hopper and Alan Turing appear twice |
| `contacts-2025-q2.csv` | Next quarter: the export renames `email` → `E-mail` and `company` → `organisation`, and adds three new countries |
| `contacts.recipe.yaml` | 10 steps: trim, capitalise names, lowercase and validate emails, standardise countries, keep the newest record per person, check that 80% have an email, drop notes |

In the app: **Home → More samples → Contact list cleanup**.

From a terminal:

```bash
datamancer-backend run --recipe examples/sample-contacts/contacts.recipe.yaml \
  --input examples/sample-contacts/contacts-2025-q1.csv \
  --out contacts-clean.csv --data-dir /tmp/datamancer-contacts
# datamancer: step "Blank out invalid emails": 2 value(s) became empty in email
# datamancer: 24 rows in → 21 rows out → contacts-clean.csv

datamancer-backend run --recipe examples/sample-contacts/contacts.recipe.yaml \
  --input examples/sample-contacts/contacts-2025-q2.csv \
  --out contacts-clean.csv --data-dir /tmp/datamancer-contacts
# datamancer: drift: country: 3 new value(s): Germany, Japan, Switzerland
# datamancer: 20 rows in → 18 rows out → contacts-clean.csv
```

The renamed columns bind through the contract's aliases, so Q2 needs no
review. The `email` column has `max_emptied: 3`: an export with more than
three unusable emails stops the run (exit 3) instead of writing a list with
holes in it.
