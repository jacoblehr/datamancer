---
phase: 26-desktop-compare-view-and-investigation-loop
review: 26-REVIEW.md
updated: 2026-12-18
review_round: 6
open: 0
---

# Phase 26 — Code Review Disposition

| ID | Severity | Finding | Disposition | Commit | Confirmed by |
|---|---|---|---|---|---|
| CR-01 | critical | Source-row lookup does not resolve the run's actual expected snapshot and can select the wrong reference input | fixed | `5f61a49` | Go source-row regression tests (mapped primary, two references) |
| WR-01 | warning | Clearing compare key/field options does not remove the persisted value | fixed | `8e3c4a0` | CompareOptions clear-value regression tests |
| WR-02 | warning | Rerun status says "Cleared" when discrepancy findings disappear but other findings remain | fixed | `9d1af0b` | CompareView rerun-status regression tests |
| R2-WR-01 | warning | Stale findings/detail responses can overwrite the selected run, filter, or drawer state | fixed | `d2b211b` | CompareView request-ownership regression; full UI suite (216 tests) |
| R2-WR-02 | warning | A new successful unmatched run can leave an older historical run selected | fixed | `44225ec` | CompareView/CompareEntryPoints tests; compare Playwright scenario |
| R2-WR-03 | warning | Obsolete run completion can clear the busy state for a newer input context | fixed | `d2b211b` | useWorkflowRun context-ownership regression; full UI suite (216 tests) |
| R2-WR-04 | warning | The primary `Run comparison` button is not wired to run anything | fixed | `44225ec` | CompareView CTA test; compare Playwright scenario |
| R3-WR-01 | warning | Originating-finding status is not limited to the rerun it originated from (no previousRunId === originRunId check; origin kept across step changes) | fixed | `c1842b5`, `7151ac8` | `npm run test --workspace=src/ui -- compareInvestigation CompareView`; `npm run e2e --workspace=src/ui -- compare` |
| R3-WR-02 | warning | Historical run selection lost on step navigation; selected run/origin not invalidated on input-context change | fixed | `7151ac8` | `npm run test --workspace=src/ui`; `npm run e2e --workspace=src/ui -- compare` |
| R4-WR-01 | warning | Old compare evidence can flash for one render after changing inputs (INPUT_CONTEXT_CHANGED dispatched from a passive effect) | fixed | `5fd6b79` | `npm run test --workspace=src/ui`; `npm run e2e --workspace=src/ui -- compare`; `npm run lint`; `make test` |
| R5-WR-01 | warning | RunBar "Open findings" for the retained run stays clickable after inputs change and opens that run's findings | accepted (advisory) | — | User decision 2026-12-18: D-20 requires only read-only history and no mutation of earlier runs; explicitly opening a run's own persisted findings is legitimate read-only history, not stale-evidence carry-over. Implicit carry-over across input changes is fixed (26-08/26-09). |
| 24-CR-01 | critical | (found in Phase 24 incremental review) UI FindingRow read camelCase while the findings endpoint returns snake_case; source rows never loaded and field results read undefined | fixed | `ddfa039` (26-10) | snake_case API tests, CompareView tolerated/different tests, e2e asserts real source values 12500/150.00 and no load error |
| R6-CR-01 | critical | camelCase key/field column names could collide with normalized finding metadata | fixed | `2214259` | `TestCompareValidationRejectsReservedAdapterColumnNames`; backend suite, UI tests, lint, compare e2e |
