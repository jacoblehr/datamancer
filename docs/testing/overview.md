<!-- generated-by: gsd-doc-writer -->
# Testing overview

Refinery uses Go tests for the backend, Vitest for the React UI, and Playwright for browser workflows. The normal test suite is offline and uses synthetic data, temporary directories, and local stand-ins; it does not require provider credentials or live model calls.

## Test framework and setup

Install dependencies first:

```bash
npm ci
go mod download
```

The repository requires Go `1.26.12` from [`go.mod`](../../go.mod). The UI CI job uses Node.js 22; the UI workspace pins Vitest 5, Playwright 1.66, fast-check 4, and TypeScript 7. Go uses the standard `testing` package, including race, property, integration, and fuzz tests.

Test locations:

- Backend tests are colocated under `src/backend/` and use `*_test.go`.
- UI tests use `src/ui/src/**/*.test.ts` and `*.test.tsx`; property tests use `*.property.test.ts`.
- Browser tests are `src/ui/e2e/*.spec.ts` and use shared fixtures from `src/ui/e2e/fixtures.ts`.

## Running tests

### Standard suite

```bash
make test
```

This runs `go test ./...` and the UI workspace's `vitest run --passWithNoTests`. Run either scope directly when iterating:

```bash
go test ./...
npm test --workspace=src/ui
```

The CI backend job additionally runs formatting, vet, staticcheck, vulnerability scanning, and:

```bash
go test -race ./...
```

The UI CI job runs:

```bash
npm run lint
npm test
npm run build --workspace=src/ui
```

### Browser tests

Install Chromium and its system dependencies once, then run the browser suite:

```bash
npm exec --workspace=src/ui -- playwright install --with-deps chromium  # CLI supplied by @playwright/test
npm run e2e --workspace=src/ui
```

The Playwright configuration starts Vite on port 5173 and a production preview on port 4173. Each test fixture builds and starts a real Go backend with a temporary `REFINERY_DATA_DIR`, while a browser-safe Tauri bridge stand-in forwards requests to that backend. Native dialogs and OS events are not covered by this browser scope. Use `E2E_BACKEND_LOGS=1` for backend stderr and `E2E_TRACE=1` for request tracing.

Run one browser file or test from `src/ui`:

```bash
npm run e2e --workspace=src/ui -- e2e/sample.spec.ts
npm run e2e --workspace=src/ui -- -g "sample walkthrough"
```

### Specialized scopes

| Scope | Command | Purpose |
|---|---|---|
| Database exporters | `make test-db` | Runs MySQL and PostgreSQL exporter tests against disposable Docker containers defined in [`compose.test.yaml`](../../compose.test.yaml). |
| Deterministic properties | `make test-properties` | Runs binding, DuckDB parity/reference-model, and selected UI property tests. |
| Extended properties and fuzzing | `make test-fuzz` | Runs binding properties, `FuzzBindingProperties`, `FuzzCheckSQLExpression`, DuckDB generated parity tests, and selected grid properties. |
| Scoped mutation | `make test-mutation` | Runs Go Gremlins mutations for binding and the SQL-expression allow-list, plus Stryker for grid modules. |
| Large-data envelope | `make bench-large` | Opt-in large synthetic-data test; set `REFINERY_BENCH_ROWS` to change the generated row count. |

For fuzz and mutation commands, `scripts/test-discovery.sh` records the commit, tool versions, seed, and logs under `.testing-results/`. See [`GENERATIVE-TESTING-PLAN.md`](../GENERATIVE-TESTING-PLAN.md) for budgets and replay commands.

## Writing new tests

### Go

Place tests beside the package under test and name them `*_test.go`. Use `t.TempDir()` for filesystem and database isolation and `t.Cleanup()` for resources. Prefer real package boundaries and temporary stores over mocks for persistence, transforms, import/export, and server behavior. Use table-style subtests for related cases and `errors.Is` for sentinel errors.

For fuzz or generated tests, keep the oracle independent from the implementation, use synthetic data, and preserve minimized corpus entries under the owning package's `testdata/fuzz/` directory. Property controls include `REFINERY_TEST_SEED`, `REFINERY_PROPERTY_RUNS`, and `REFINERY_FUZZ_TIME`.

### UI

Use Vitest's `describe`/`it` and `expect`. Mock API modules with `vi.mock` when testing store transitions or local UI behavior, reset store state in `beforeEach`, and assert user-visible state rather than implementation call counts. Keep browser-only tests out of Vitest; `src/ui/vite.config.ts` excludes `e2e/**`.

### Browser

Add workflow tests under `src/ui/e2e/` with the shared `test` and `expect` exports from `fixtures.ts`. Keep the real Go backend in the test; replace only the native Tauri bridge with the fixture shim. Use temporary synthetic data and assert visible behavior. Screenshots belong in `test-results/`; the configuration retains traces on failure and captures screenshots only on failure.

## Coverage and mutation thresholds

No project-wide line, branch, function, or statement coverage threshold is configured. Mutation thresholds are scoped to the UI Stryker target: `src/ui/stryker.config.json` reports a high threshold of 80 and low threshold of 60, but `break` is `null`, so the score alone does not fail the run. The SQL-expression Gremlins scope uses a 95% efficacy threshold in `scripts/test-discovery.sh` and fails on errored or timed-out mutants.

## Offline assistant tests and live evaluation

Assistant tests are deliberately offline:

- `src/backend/assist/assist_test.go` uses an in-memory key store, fake providers, local `httptest` servers, and shell-script stand-ins for `claude` or `codex`.
- `src/backend/server/handlers_assist_ai_test.go` uses a scripted provider and temporary imported data. It verifies prompt hashing, no cell values in prompts, validation, retry behavior, cancellation, and the one-running-job limit.
- `src/backend/agent_cmds_test.go` verifies the CLI path with a stand-in command and checks that cell values do not reach the provider.

These tests must not be changed into live provider calls. Live API or subscription-CLI comparisons are an opt-in evaluation activity, not part of `make test`, CI, or browser tests. The roadmap records that work under [Phase 22](../ROADMAP.md) as evaluation-only; it remains separate from recipe validity and the offline safety tests. The assistant is disabled by default, and ordinary samples and headless workflows require no provider credentials.

## Evidence and replay conventions

Record enough information for another developer to reproduce a result:

- Include the commit, Go and Node versions, test scope, seed, case budget, and replay command. The fuzz and mutation helper prints these automatically.
- Keep logs and JSON reports in `.testing-results/`; keep minimized Go fuzz corpus entries in the relevant `testdata/fuzz/` directory.
- For UI property failures, preserve `REFINERY_TEST_SEED` and `REFINERY_PROPERTY_PATH`. For Go fuzz failures, replay the generated corpus test with `go test` and its target name.
- Browser failures should retain the Playwright HTML report, trace, screenshot, and `test-results/` output. CI uploads `src/ui/playwright-report` and `src/ui/test-results` on failure.
- Database tests use disposable containers and the DSNs documented in [`compose.test.yaml`](../../compose.test.yaml); do not use production databases or real dataset rows.
- Native package verification is a separate release check. Its evidence is the candidate checksum, the `BUILD-INFO.txt` file staged in the workflow's `candidate/` directory and uploaded with the candidate artifact, smoke log, synthetic export, and the install/relaunch matrix described in [`RELEASE-CHECKS.md`](../RELEASE-CHECKS.md).

Do not commit generated binaries, local data directories, test reports, provider credentials, or real dataset rows.
