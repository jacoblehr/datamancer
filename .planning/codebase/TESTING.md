---
last_mapped_commit: a5f8fe050a6d71823e4e6bc631a66f9074c1ba8d
last_mapped_at: 2026-12-14
---
# Testing Patterns

**Analysis Date:** 2026-12-14

## Test Framework

**Runner:**
- Go's standard `testing` package for backend unit, integration, race-sensitive, property, and fuzz tests; test files are distributed under `src/backend/`.
- Vitest 5 for UI unit tests, configured through `src/ui/vite.config.ts` and run by `src/ui/package.json`.
- Playwright 1.66 for browser E2E tests, configured in `src/ui/playwright.config.ts` and located in `src/ui/e2e/`.

**Assertion Library:**
- Go uses `testing.T` methods such as `Fatal`, `Fatalf`, `Errorf`, and `Run`; no separate assertion library was detected in `go.mod` or representative tests.
- UI tests use Vitest's `expect`; property tests use `fast-check` with Vitest in `src/ui/src/views/grid/model.property.test.ts`.
- Playwright tests use `expect` exported from `src/ui/e2e/fixtures.ts`.

**Run Commands:**
```bash
make test                                      # Go and UI unit/integration tests
make go-test                                   # go test ./...
make ui-test                                   # npm test
npm test --workspace=src/ui                    # Vitest run
npm run e2e --workspace=src/ui                 # Playwright browser suite
make test-properties                           # deterministic property tests
make test-fuzz                                 # extended properties and Go fuzz targets
make test-mutation                             # scoped Gremlins/Stryker mutation tests
make test-db                                   # disposable MySQL/Postgres exporter tests
make lint                                      # UI lint/type checks, go vet, staticcheck
```

## Test File Organization

**Location:**
- Go tests are colocated with implementation packages, for example `src/backend/transform/transform_test.go`, `src/backend/store/store_test.go`, and `src/backend/server/run_recovery_test.go`.
- UI unit tests are colocated beside source or grouped under `__tests__`, such as `src/ui/src/lib/lineDiff.test.ts`, `src/ui/src/store/__tests__/workflowStore.test.ts`, and `src/ui/src/components/__tests__/BindingReview.test.tsx`.
- Browser tests are separate under `src/ui/e2e/`, with shared fixtures in `src/ui/e2e/fixtures.ts`.

**Naming:**
- Go uses `_test.go` and `Test...` functions.
- Vitest uses `.test.ts` or `.test.tsx`; property tests add `.property.test.ts`.
- Playwright uses `.spec.ts` and behavior-oriented test titles, for example `src/ui/e2e/sql-expression.spec.ts`.

**Structure:**
```
src/backend/<package>/*_test.go          # backend package tests
src/ui/src/**/{*.test.ts,*.test.tsx}      # UI unit/component tests
src/ui/src/**/{*.property.test.ts}        # fast-check properties
src/ui/e2e/*.spec.ts                      # browser workflows
src/ui/e2e/fixtures.ts                    # shared backend and Tauri shim
```

## Test Structure

**Suite Organization:**
```typescript
describe('workflow cache', () => {
  it('does not replace a newer edited recipe with a late refresh', async () => {
    // arrange, invoke, await, assert state
  })
})
```
This pattern is used in `src/ui/src/store/__tests__/workflowStore.test.ts`. Component tests use `describe`/`it` with server-rendered markup when interaction is not required, as in `src/ui/src/components/__tests__/BindingReview.test.tsx`.

Go tests use one behavior per `Test...` function, arrange fixtures directly, call the production function, then assert exact values. Representative examples are `src/backend/transform/transform_test.go` and `src/backend/recipe/recipe_test.go`.

**Patterns:**
- Use table-like loops for closely related cases, such as expression rejection cases in `src/backend/transform/transform_test.go`.
- Use `t.TempDir()` for filesystem/database isolation and `t.Cleanup()` for resources; examples include `src/backend/store/store_test.go` and the backend test helpers.
- Reset mocked or global UI store state in `beforeEach`, as in `src/ui/src/store/__tests__/workflowStore.test.ts`.
- Assert user-visible behavior and meaningful state, not implementation call counts alone; component markup assertions appear in `src/ui/src/components/__tests__/BindingReview.test.tsx`.

## Mocking

**Framework:** Vitest `vi.mock`, `vi.fn`, and `vi.mocked`; browser tests generally use a real Go backend plus a controlled Tauri bridge fixture.

**Patterns:**
```typescript
vi.mock('../../api/workflow', () => ({ workflowApi: { get: vi.fn(), addStep: vi.fn() } }))

beforeEach(() => {
  vi.resetAllMocks()
  useWorkflowStore.setState({ byId: {} })
})
```
This is the established pattern in `src/ui/src/store/__tests__/workflowStore.test.ts`.

**What to Mock:**
- Mock API modules when testing store transitions or local UI behavior, as in `src/ui/src/store/__tests__/workflowStore.test.ts`.
- Mock callbacks with `vi.fn()` when testing rendered component contracts, as in `src/ui/src/components/__tests__/BindingReview.test.tsx`.
- In E2E, replace only the native Tauri bridge; keep the real backend process and HTTP behavior. The boundary is implemented in `src/ui/e2e/fixtures.ts`.

**What NOT to Mock:**
- Do not mock the core transformation, persistence, or backend behavior in backend package tests; use real package implementations and temporary stores, as in `src/backend/store/store_test.go`.
- Do not replace the backend with a fake in Playwright workflows; the fixture deliberately builds and starts the real Go binary in `src/ui/e2e/fixtures.ts`.

## Fixtures and Factories

**Test Data:**
```go
func dataset(columns []domain.Column, rows []domain.Row) *domain.Dataset {
  return &domain.Dataset{
    ID: "dataset-1", Name: "test.csv", Columns: columns,
    Rows: rows, RowCount: int64(len(rows)),
  }
}
```
The helper in `src/backend/transform/transform_test.go` keeps unit fixtures compact. UI tests commonly define typed local fixtures, such as `wf(...)` in `src/ui/src/store/__tests__/workflowStore.test.ts` and `steps` in `src/ui/src/views/workflow/ScanDraft.test.tsx`.

**Location:**
- Small fixtures stay in the test file; reusable browser setup belongs in `src/ui/e2e/fixtures.ts`.
- Domain/sample integration data is stored under `src/backend/samples/` and `examples/`, with scenario-specific cases under directories such as `src/backend/server/testdata/` and `examples/sample-support/cases/`.

## Coverage

**Requirements:** No global line-coverage threshold was detected. Mutation thresholds are scoped rather than project-wide: `src/ui/stryker.config.json` defines high/low thresholds of 80/60 and does not break on a score by itself.

**View Coverage:**
```bash
npm test --workspace=src/ui -- --coverage       # supported if Vitest coverage is configured locally
make test-mutation                              # writes scoped JSON/report artifacts
```
Mutation results are written under `.testing-results/` according to `src/ui/stryker.config.json` and `docs/GENERATIVE-TESTING-PLAN.md`.

## Test Types

**Unit Tests:**
- Go package tests cover pure transformations, validation, serialization, storage, and domain behavior; examples include `src/backend/transform/transform_test.go` and `src/backend/recipe/recipe_test.go`.
- UI unit tests cover pure helpers, stores, API error normalization, and component rendering; examples include `src/ui/src/api/__tests__/apiError.test.ts` and `src/ui/src/views/workflow/ScanDraft.test.tsx`.

**Integration Tests:**
- Backend integration tests use temporary databases/directories and real package boundaries, as in `src/backend/store/store_test.go` and `src/backend/server/run_recovery_test.go`.
- Specialized tests exercise DuckDB, exporters, scheduling, and server behavior in their owning backend packages.
- `make test-db` runs exporter checks against disposable MySQL and Postgres containers, as defined in `Makefile`.

**E2E Tests:**
- Playwright tests under `src/ui/e2e/` exercise complete workflows against a real Go backend and Vite app. The fixture starts one backend per test, installs a browser-safe Tauri shim, and removes temporary data afterward (`src/ui/e2e/fixtures.ts`).
- The suite includes workflow, accessibility/layout, CSP, sample-data, assist, and screenshot scenarios, including `src/ui/e2e/csp.spec.ts` and `src/ui/e2e/audit.spec.ts`.

## Common Patterns

**Async Testing:**
```typescript
const refreshing = loadWorkflow('orders')
acceptWorkflow(wf('orders', 2))
complete(wf('orders', 1))
await refreshing
expect(useWorkflowStore.getState().byId.orders).toBe(newer)
```
Control deferred promises explicitly when testing stale responses, as in `src/ui/src/store/__tests__/workflowStore.test.ts`. Use async Playwright tests with fixture-provided `page` and `backend` in `src/ui/e2e/*.spec.ts`.

**Error Testing:**
```go
_, err := Apply(ds, domain.TransformSpec{Column: "email", Op: domain.OpTrim})
if err == nil {
  t.Fatal("Apply() error = nil, want missing column error")
}
```
For Go, assert errors immediately and use `errors.Is` for sentinel errors as in `src/backend/store/store_test.go`. For TypeScript, test normalization and retry semantics through `toApiError` in `src/ui/src/api/__tests__/apiError.test.ts`.

**Property and Fuzz Testing:**
- Use deterministic, configurable seeds and case counts in UI fast-check tests; `src/ui/src/views/grid/model.property.test.ts` reads `DATAMANCER_TEST_SEED`, `DATAMANCER_PROPERTY_RUNS`, and replay `DATAMANCER_PROPERTY_PATH`.
- Keep the property oracle independent from the implementation, as the page-slicing oracle demonstrates in `src/ui/src/views/grid/model.property.test.ts`.
- Use native Go fuzzing and preserve minimized synthetic corpus entries; operational guidance is documented in `docs/GENERATIVE-TESTING-PLAN.md`.

---

*Testing analysis: 2026-12-14*
