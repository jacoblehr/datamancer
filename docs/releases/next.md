# Unreleased

## Compare honours the configured timezone

A compare field's `timezone` now accepts IANA zone names such as `Europe/Berlin` as well as `UTC`. Version 0.1.1 refused every other value. A recipe written for 0.1.0, which accepted and ignored other zones, will now convert times and can report different findings.

- `timezone: UTC` gives the same results as before.
- With another zone, times without a zone are read as local times in it. Times the clocks skipped or showed twice fail the compare.
- **Reimport your data before using another zone.** Datasets imported by earlier versions do not record whether their times had a zone, and are refused. Nothing stored is rewritten.
- Custom SQL and computed columns are unknown unless they yield `TIMESTAMP WITH TIME ZONE`.

See [comparing in the headless guide](../guides/headless.md).

## Import changes

- CSV, Excel and JSON times with an offset and no seconds (`2025-01-01 10:00+02:00`) are now read as times, converted to UTC. They previously stayed text.
- SQLite `DATE` columns now import as dates, not as midnight timestamps. SQLite `TIMESTAMP` and `DATETIME` text is read as written, so a column that mixes values with and without an offset, or uses a format a CSV import would not read as a time (for example `2025-01-01 10:00:00 +0000 UTC`), now stays text.
