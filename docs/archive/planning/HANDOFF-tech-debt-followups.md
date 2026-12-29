# Handoff: technical-debt follow-ups

You are taking over from an agent that finished a technical-debt round on Datamancer: a Go backend engine (`src/backend`), a React/Tauri UI (`src/ui`) and a Rust shell (`src-tauri`). That agent has stopped, and this brief is your full context. The record of what changed and why is in `docs/ROADMAP.md`, section "Technical debt round (2026-12)" (items D1–D11 plus "Remaining debt"). Read it first.

## Working tree state (read this first)

- You are on branch `main`, and **all of that round's work is uncommitted**: about 48 modified files and 7 new test files. Do not commit, push or open PRs unless the user asks.
- `.github/workflows/desktop-bundles.yml` and `docs/RELEASE-CHECKS.md` were modified before that round as part of unrelated Phase 10 work. Leave them alone.
- `.planning/HANDOFF-audit-round-2.md` is an older brief whose items are finished. Ignore it.
- The `package-lock.json` diff only removes `@tauri-apps/plugin-shell` from the UI workspace. Do not regenerate the lockfile: re-resolving it once dropped `esbuild` and broke `vite build`.

## How to validate (all green at handoff)

```bash
gofmt -l src                       # must print nothing (CI gate)
go vet ./... && go test -race ./...
(cd src-tauri && cargo test --lib && cargo clippy --all-targets)
npm run lint                       # tsc (app + node configs) + ESLint, zero warnings
npm test                           # Vitest, 126 tests
npm run e2e --workspace=src/ui     # Playwright against the real Go backend (8 pass, 2 screenshot specs skip)
make test-db                       # Docker MySQL 8.4 + Postgres 17 exporter tests
```

Baseline metrics:
- staticcheck: 3 ST1005 findings, deliberately kept because the messages are user-facing copy.
- `deadcode -test ./...`: 0.
- Go functions over cyclomatic 15 / cognitive 20: 34 / 38.
- Go tests: 681, with 80.0% cross-package coverage (`go test -coverpkg=./src/... ./src/...`).

Install the analysers into a scratch GOBIN rather than the repo: `GOBIN=/tmp/gotools go install honnef.co/go/tools/cmd/staticcheck@latest golang.org/x/tools/cmd/deadcode@latest github.com/fzipp/gocyclo/cmd/gocyclo@latest github.com/uudashr/gocognit/cmd/gocognit@latest`.

Notes:
- `/tmp` is a 14 GB tmpfs.
- pi-lens may report stale `[aix,ppc64]` gopls errors on `src/backend/duckdb`. `go build/vet/test` are authoritative.
- Do not run `go build .` inside `src/backend`: it drops a `backend` binary into the tree. Use `go build ./...` or `go vet`.

## Items, in suggested order

### 1. Typed check-failure errors (small, backend)
`server.IsCheckFailed` and `checkFailure` find check failures by searching error text for `duckdb.CheckFailedPrefix`. The text is raised by DuckDB's `error()` inside the SQL from `duckdb/checks.go`. `main.runExitCode` (exit 3) and `server/automation_run.go` depend on that match.
- Convert the failure into a typed error (e.g. `duckdb.CheckError{Summary}`) at the one place it crosses the duckdb boundary, so callers can use `errors.As` instead.
- The recorded `run.Error` must stay `step "<name>": check failed: <summary>`, CLI exit code 3 must stay the same, and `run.CheckFailure` must still be set.
- Existing safety nets: `TestRunOutcomesAreRecorded`, `TestFailedCheckGivesBoundedRowPositions`, `TestRunCommandFailedCheckExits3` and `TestRunCommandExitCodes`.
- Done when no production code matches check failures by text outside the duckdb package.

### 2. CLI contract capture for undeclared inputs (decide, then implement or document)
Suppose a recipe has **no** `inputs:` block. Its first `datamancer-backend run` succeeds. A second run whose file renames a column then exits 1 with `step "trim": column "name" not found` and drift warnings. It never exits 2 ("needs review"), which is what happens when the recipe declares the input's columns. Compare `RunHeadlessInputs` in `server/headless.go` (which keeps only declared contracts) with the comment there that "inputs without columns are normally captured from the first file".
- First establish whether the comment or the behaviour is the intended contract. Check `README.md`, `docs/` and `git log -S`.
- If capture is intended, make the first run capture the primary contract and add a `main_test.go` case for exit 2. If it is not intended, fix the comment and add a test that pins the current behaviour.
- This touches a public contract (CLI exit codes). If the evidence is ambiguous, ask the user before changing behaviour.

### 3. Restore crash atomicity (roadmap A21, medium/large, backend)
In `backup/backup.go`, restore stages files, verifies them, then moves `datasets/` and `datamancer.db` into place. A kill between those two moves leaves a destination that refuses a retry.
- Design recovery that respects the single-writer lock in `datalock`. One option is a restore marker or journal in the destination, so that a retry finishes or rolls back the move.
- Add a test that simulates interruption at each publish step.
- Done when a killed restore can be retried without manual cleanup and never leaves a partial database in place.
- Keep `restore --verify` and its exit codes unchanged.

### 4. Split the large UI views only where a seam is clear (UI, ongoing)
These views are still long functions:

| View | Lines | ESLint complexity |
|---|---|---|
| `GridView` | ~540 | 88 |
| `WorkflowView` | ~580 | 53 |
| `TransformView` | ~370 | 66 |
| `WorkspaceView` | ~370 | 25 |
| `ProfileView` | ~400 | 34 |

Measure with `npx eslint src --rule '{"complexity":["warn",15],"max-lines-per-function":["warn",{"max":150,"skipBlankLines":true,"skipComments":true}]}'` from `src/ui`.
- Most of their logic already lives in hooks under `views/grid`, `views/workflow` and `views/transform`. What remains is mostly JSX.
- Extract only cohesive pieces with a real seam, such as the grid pager/toolbar, the WorkflowView `renderCentre` modes, or ProfileView's column list. Add focused unit tests for any pure logic you pull out.
- Keep props and behaviour identical, with the Playwright specs as the safety net (`src/ui/e2e`, harness in `fixtures.ts`). Do not reorganise for the metric alone.

### Not actionable here
- **A22: release-machine coverage.** This needs the packaged macOS and Windows builds and real hardware. Leave it deferred.
- **Keep `transform.Apply` and `profiler`.** This in-memory engine is the parity oracle for the DuckDB SQL (roadmap Phase 3; see the `duckdb/*_test.go` "AgreesWithGo" tests). Do not remove it.

## Guardrails
- Preserve behaviour and public contracts (HTTP API, recipe format, CLI flags and exit codes) unless an item explicitly justifies a change. Record any such change.
- Write a regression test before changing behaviour. Never weaken an assertion to make a test pass.
- Prefer removing complexity to reorganising it. Add no new dependencies.
- After each item, run the relevant validation subset. Run the full set before you finish.
- Record each item's outcome by adding a row or status to the "Technical debt round" section of `docs/ROADMAP.md`. Keep claims measured.
- Finish with a short summary covering what changed, validation results and the debt that remains.
