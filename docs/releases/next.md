# Unreleased

## Compare honours the configured timezone

A compare field's `timezone` now accepts IANA zone names such as `Europe/Berlin` as well as `UTC`. Version 0.1.1 refused every other value. A recipe written for 0.1.0, which accepted and ignored other zones, will now convert times and can report different findings.

- `timezone: UTC` gives the same results as before.
- With another zone, findings show each value with its zone, for example `2025-01-15 10:00:00 Europe/Paris = 2025-01-15 09:00:00 UTC`.
- With another zone, times without a zone are read as local times in it. Times the clocks skipped or showed twice fail the compare.
- **Reimport your data before using another zone.** Datasets imported by earlier versions do not record whether their times had a zone, and are refused. Nothing stored is rewritten.
- Declared date/time columns of a SQLite import that uses a custom query are unknown; import the table to compare them in another zone.
- Custom SQL and computed columns are unknown unless they yield `TIMESTAMP WITH TIME ZONE`.

See [comparing in the headless guide](../guides/headless.md).

## Imports

Imported values are unchanged from 0.1.1. CSV, Excel and JSON times with an offset or `Z` but no seconds (`10:00+02:00`) still import as text, so a compare in a zone other than UTC refuses them by name: write the seconds (`10:00:00+02:00`) and reimport. SQLite `DATE`, `TIMESTAMP` and `DATETIME` columns still import as UTC timestamps; a column that mixes values with and without a zone is recorded as unknown.
