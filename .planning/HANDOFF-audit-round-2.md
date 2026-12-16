# Handoff: remaining fixes + audit/review round 2

You are taking over from an agent that ran a code and UX audit of Datamancer and fixed every item it found. That agent has stopped; this brief is the full context.

## State of the working tree (read first)

- Branch `main`, **all work is uncommitted** (~97 files). Nothing was committed on purpose; the user has not asked for commits. Do not commit, push or open PRs unless the user asks.
- Two files were already modified *before* that session and belong to unrelated Phase 10 work: `.github/workflows/desktop-bundles.yml` and `docs/RELEASE-CHECKS.md`. Leave them alone.
- `package-lock.json` changed a lot (~4.6k lines) because new dev tools were installed (ESLint, Playwright, `@tailwindcss/container-queries`, `@types/node`, `esbuild`). Re-resolving once dropped the transitive `esbuild` and broke `vite build`; it is now an explicit dev dependency. Treat the lockfile diff as something to sanity-check, not something to regenerate.
- The audit, its 14 items (A1–A14, all marked **Done**) and follow-ups are in `docs/ROADMAP.md` → "Audit shortlist (2026-12)". Read it before starting; it is the record of what changed and why.

## How to validate (all green at handoff)

```bash
gofmt -l src                      # must print nothing (CI gate)
go vet ./... && go test -race ./...
(cd src-tauri && cargo test --lib)
npm run lint                      # tsc (app + node configs) + ESLint react-hooks/jsx-a11y, zero warnings
npm test                          # Vitest, 82 tests
npm run e2e --workspace=src/ui    # Playwright vs the real Go backend: walkthrough, layout, light charts, release CSP
make test-db                      # Docker Compose MySQL 8.4 + Postgres 17 exporter tests
make bench-large                  # opt-in, ~1 min; 20M-row CSV through the headless runner + grid query timings
```

Notes:
- Playwright harness: `src/ui/e2e/fixtures.ts` builds and starts the Go backend per test and stubs the Tauri bridge (`invoke_backend` is forwarded with the bearer token from Node). Use it for any UI verification and screenshots; it runs fine headless. `UPDATE_SCREENSHOTS=1 npm run e2e --workspace=src/ui -- screenshots` regenerates `docs/screenshots`.
- `/tmp` is a 14 GB tmpfs; large benchmarks use `TMPDIR=target/bench` (the make target does this).
- pi-lens may report `[aix,ppc64]` gopls errors on `src/backend/duckdb/*.go` and `go.mod`. They are a stale cross-platform gopls view (cgo DuckDB has no AIX build). `go build/vet/test` are authoritative; restarting the pi-lens gopls clears it.

## Part 1: remaining fixes (do these first)

1. **Split the four oversized views by responsibility** (roadmap principle 5, audit follow-up A12): `src/ui/src/views/TransformView.tsx` (~1,370 lines), `ChartView.tsx` (~1,000), `GridView.tsx` (~1,000), `WorkflowView.tsx` (~970). They have little unit-test coverage; use the Playwright specs as the safety net and add focused unit tests for extracted pure logic. Suggested seams: TransformView by operation family (column ops, row ops, aggregate, SQL/derived, corrections) plus its spec/preview hook; GridView's filter/selection/keyboard state into hooks; WorkflowView's toolbar, step-mutation helpers and inspector routing; ChartView's per-chart components into `views/charts/`. Preserve behaviour and public props.
2. **Empty step name on import failures.** When an import runs out of memory, the error reads `step "": dataset execution failed: …` (seen with `DATAMANCER_DUCKDB_MEMORY=256MB DATAMANCER_DUCKDB_SPILL=1GB` on a 20M-row CSV via `TestLargeDataEnvelope`). Make it name the import/input phase instead; add a test.
3. **Retake `docs/screenshots/recipe-versions.png`**: it still shows the old toolbar. Extend `src/ui/e2e/screenshots.spec.ts` (edit a step to create a version, open Recipe → Versions, compare) and regenerate.
4. **`src/backend/main.go` `main()` complexity** grew with `restore --verify`; extract the subcommand dispatch so each command is a small function. Behaviour and exit codes unchanged.
5. Optional, low priority: `planGridQuery` (`src/backend/duckdb/grid_query.go`) is at the complexity threshold. Only simplify it if a clear seam appears.

## Part 2: a fresh audit / review round

Review the **changes from the previous session** with fresh eyes, then the codebase as a whole. Priorities:

- **Correctness and safety of new code:** `duckdb/grid_query.go` (filter semantics, temp-table match cache keyed by path+filter+sort; snapshot immutability is the invariant; concurrency via `gridMu`), `duckdb/budget.go` + `sysinfo/` (cross-platform probes: Linux/macOS/Windows build tags; only Linux was exercised at runtime), `exporter/exporter.go` (MySQL staging + atomic `RENAME TABLE`, batching), `backup/backup.go` (staged restore, `Verify`), `server.recoverOrphanedRuns`, `handleAddStep` `insertAt`, Rust `commands.rs` `BackendError`/shared client, `tauri.conf.json` release CSP vs `devCsp`.
- **UX:** run the app via the Playwright harness at several sizes and both themes; look for regressions from container queries (`@container` in WorkflowView toolbar, CursorBar, GridView pager), the opaque toasts, Undo-on-remove, and the grid's whole-dataset filtering (popup values now come from the profile's top values plus the page). Check keyboard-only use of primary flows.
- **Gaps the first audit did not cover:** accessibility of the step editor (TransformView), Profile view, Automate panel; error and empty states; Windows/macOS specifics; anything in `docs/DESIGN-AUDIT.md` that regressed.

Record findings the same way as round 1: append an "Audit round 2" shortlist to `docs/ROADMAP.md` (ID, priority P0–P2, evidence, fix + "Done when"), fix what is clearly in scope and low-risk, and mark each item's status. Keep README/roadmap claims honest and measured.

## Guardrails

- Preserve existing behaviour and public contracts (HTTP API, recipe format, CLI flags and exit codes).
- Prefer removing complexity over reorganising it; no new features or wholesale rewrites.
- Keep every validation command above green; run the relevant subset after each change and the full set before finishing.
- Finish with a short summary: what changed, validation results, and remaining debt.
