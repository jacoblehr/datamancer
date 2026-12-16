---
phase: 18-repeatable-keyed-corrections
status: passed
verified: '2026-12-12'
---

# Phase 18 verification

| Requirement | Evidence |
|---|---|
| COR-01 | `TestCorrectionsRelation` verifies exact key bytes (case and spaces), null-to-text replacement, no-op exclusion, unchanged unrelated duplicates, schema and ordering. `TestCorrectionQuickAddRunAndReplay` checks the draft preview's full change count, that no draft is saved, that each configured correction can be added/removed independently with its own selected reference, and that input files and snapshots are byte-identical. UI tests cover mapping defaults, ambiguous fields, independent input names, and selection of named inputs. |
| COR-02 | DuckDB cases cover null/blank/whitespace-only correction keys, duplicates even with identical replacement, zero or multiple main matches, null replacement, type mismatch and missing reference. Recipe tests reject undeclared inputs, paths, fixed dataset IDs and key edits. The integration test checks failed previews return an error without a dataset and rejected runs produce no artifact or corrected step snapshot. Built CLI rejects duplicate corrections without replacing the accepted CSV. |
| COR-03 | Integration checks byte-for-byte desktop API/headless export parity with exported YAML; changing the reference recomputes the correction step even with the same bound primary, and replay restores the original output and correction snapshot identity. |

Commands passed: `go test -count=1 ./src/backend/...`, `go vet ./src/backend/...`, direct `gopls check` on changed Go code, `npm test` (71 tests), `npm run build`, and the documented CLI command with a seeded-output rejection smoke test. The harness's Go overlay missed newly added unstaged package files; the direct `gopls` and Go build/test commands ran from the full checkout.

Desktop evidence is the workflow integration API, UI unit tests and production build. Native interaction and installed-app UAT were not run.
