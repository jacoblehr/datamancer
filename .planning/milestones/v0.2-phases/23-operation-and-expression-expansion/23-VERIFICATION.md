# Phase 23 verification

**Status:** Passed for the scoped SQL expression work (2026-12-14).

- `derived` and `filter_rows` require `params.lang: sql`. Tests cover missing declarations, input binding, NULL behavior, and unsupported expression rejection.
- The editor previews and saves typed expressions and provides tested cookbook examples. No migration tool was needed.
- The [standard-depth code review](23-REVIEW.md) covered `27d3bc9^..5b7ff00` and found two warnings, both addressed: the expression timing test now uses SQL, and the line-totals example describes the current contract.
- Passed: `go test ./...`, the 182 UI unit tests, and the Playwright SQL expression test.
- `DATAMANCER_BENCH_ROWS=20000000 go test ./src/backend/server -run '^TestSQLExpressionCost$' -count=1 -v -timeout 10m` passed all six cases. In this run, dedicated and derived trim took 25.94 s and 25.80 s, respectively, including import and export; these are observations, not CI thresholds.

New operations and assistant quality experiments remain follow-ups, not part of this closeout.
