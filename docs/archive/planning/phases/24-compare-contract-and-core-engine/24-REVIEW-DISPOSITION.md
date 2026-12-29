---
phase: 24-compare-contract-and-core-engine
review: 24-REVIEW.md
fix_report: 24-REVIEW-FIX.md
updated: 2026-12-18
open: 0
---

# Phase 24 — Code Review Disposition

One row per finding across the review and its re-reviews. Fix iterations 1–3 ran in the standard
fix loop; iteration 4 was a user-approved targeted pass for the two findings left after the cap.

| ID | Severity | Finding | Disposition | Commit(s) | Confirmed by |
|----|----------|---------|-------------|-----------|--------------|
| CR-01 | critical | Key `cast` interpolated into SQL type syntax | fixed | ea63bdf | re-review 1 |
| CR-02 | critical | Source ordinals lost before compare; unstable fallback IDs | fixed | 01b378c, 68bf207 (dedup regression) | re-review 1 |
| WR-01 | warning | Duplicate actual-side field mappings accepted | fixed | 9bd641d | re-review 1 |
| WR-02 | warning | Invalid tolerance types silently became zero | fixed | 9bd641d | re-review 1 |
| WR-03 | warning | Empty public schema fell back to `SELECT *` | fixed | ebf1e34 | re-review 1 |
| CR-03 | critical | Preview exposed the reserved ordinal | fixed | b6579d4 | re-review 2 |
| CR-04 | critical | SQL steps could forge lineage; stale `sourceOrdinal` after lineage break | fixed | 1b3599b, 485cc78 | full suite + integration tests (not re-reviewed) |
| CR-05 | critical | `row_number()` compare identity fallback | fixed | 30919ee | re-review 2 |
| WR-04 | warning | Binding always referenced the ordinal | fixed | 93c502d | re-review 2 |
| WR-05 | warning | Union relied on metadata to drop the ordinal | fixed | 72bb6dc | re-review 2 |
| WR-06 | warning | Reserved-name check matched SQL literals and comments | fixed | fe8dc1e | full suite + unit tests (not re-reviewed) |

Verification after iteration 4: `go build ./...`, `go vet ./...`, `go test ./...`, `npm run lint`,
`npm test` (188 passed) and staticcheck all green.

## Incremental review 2026-12-18 (after Phases 25–26)

| ID | Severity | Finding | Disposition | Commit | Confirmed by |
|---|---|---|---|---|---|
| INC-CR-01 | critical | UI finding model (camelCase) did not match the backend snake_case findings rows (defect in Phase 26 UI) | fixed in Phase 26 | `ddfa039` (26-10), `2214259` | Phase 26 snake_case API tests, CompareView tests, compare e2e; reserved-name validation test |
