---
last_mapped_commit: a5f8fe050a6d71823e4e6bc631a66f9074c1ba8d
last_mapped_at: 2026-12-14
---
# Coding Conventions

**Analysis Date:** 2026-12-14

## Naming Patterns

**Files:**
- Go files use lowercase package-oriented names, with `_test.go` for tests; examples include `src/backend/transform/transform.go` and `src/backend/transform/transform_test.go`.
- TypeScript files use descriptive camelCase or PascalCase names according to their primary export; React components use PascalCase, while helpers and hooks use camelCase, as in `src/ui/src/components/BindingReview.tsx`, `src/ui/src/views/workflow/scanDraft.ts`, and `src/ui/src/hooks/useRunStream.ts`.
- Tests are colocated with implementation or placed in a nearby `__tests__` directory; use `.test.ts`, `.test.tsx`, `.property.test.ts`, or Playwright `.spec.ts`, as shown under `src/ui/src/` and `src/ui/e2e/`.

**Functions:**
- Go functions and tests use exported PascalCase or unexported camelCase according to visibility; test names begin with `Test` and describe behavior, such as `TestApplyRejectsMissingColumns` in `src/backend/transform/transform_test.go`.
- TypeScript functions, hooks, and callbacks use camelCase; React components use PascalCase. Prefer behavior-oriented test names in `it(...)`, such as `does not replace a newer edited recipe with a late refresh` in `src/ui/src/store/__tests__/workflowStore.test.ts`.

**Variables:**
- Go uses short, idiomatic local names where scope is small (`ds`, `st`, `got`, `err`) and descriptive names for domain state; TypeScript uses camelCase and explicit names for state, fixtures, and callbacks.
- Constants use conventional Go identifiers and TypeScript `UPPER_SNAKE_CASE` when they are configuration-like, such as `PAGE_SIZE_OPTIONS` in `src/ui/src/views/grid/model.ts`.

**Types:**
- Go domain types use PascalCase and live in `src/backend/domain/`; TypeScript interfaces and type aliases use PascalCase and are commonly centralized in `src/ui/src/types/`.
- Use strict, explicit TypeScript types rather than `any`; `src/ui/tsconfig.json` enables `strict`, `noUnusedLocals`, and `noUnusedParameters`, while `src/ui/.oxlintrc.json` rejects explicit `any`.

## Code Style

**Formatting:**
- Go code follows standard `gofmt` formatting and conventional grouped imports, as demonstrated by `src/backend/recipe/recipe_test.go`.
- TypeScript uses concise single-quote imports, no semicolons, trailing commas where multiline, and compact arrow functions. Match the established formatting in `src/ui/src/api/__tests__/apiError.test.ts` and `src/ui/src/views/workflow/ScanDraft.test.tsx`.
- React uses functional components and hooks. Keep backend/IPC access in `src/ui/src/api/`, consistent with the project conventions recorded in `.serena/memories/style_conventions.md`.

**Linting:**
- Run `make lint`; it runs `npm run lint`, `go vet ./...`, and staticcheck from `Makefile`.
- UI linting combines TypeScript compilation and oxlint through `src/ui/package.json`. Oxlint enforces correctness, TypeScript safety, selected accessibility rules, `prefer-const`, and no unused expressions through `src/ui/.oxlintrc.json`.
- TypeScript configuration in `src/ui/tsconfig.json` and `src/ui/tsconfig.node.json` requires strict type checking and unused-code checks.

## Import Organization

**Order:**
1. Standard-library imports first in Go, followed by a blank line and project imports, as in `src/backend/store/store_test.go`.
2. External and framework imports first in TypeScript, followed by type imports and local project imports; tests such as `src/ui/src/components/__tests__/BindingReview.test.tsx` follow this pattern.
3. Keep imports at module scope and prefer direct imports from the owning module rather than broad, implicit access.

**Path Aliases:**
- No project-wide TypeScript path aliases were detected in `src/ui/tsconfig.json`; use relative imports such as `../../api/workflow` and `../workflowStore`.
- Backend packages use the module path `datamancer/src/backend/...`, as shown in `src/backend/transform/transform_test.go`.

## Error Handling

**Patterns:**
- Go APIs return explicit `(value, error)` pairs; tests fail immediately with `t.Fatal` for setup failures and use `t.Errorf` for independent assertions, as in `src/backend/server/run_recovery_test.go`.
- Go errors are checked immediately and should preserve useful context. Use `errors.Is` for sentinel errors, as demonstrated by `src/backend/store/store_test.go`.
- TypeScript APIs normalize failures into `ApiError` and helpers such as `errorMessage`; tests for these semantics are in `src/ui/src/api/__tests__/apiError.test.ts`.
- UI code should represent loading and failure states explicitly rather than hiding backend errors; component behavior is asserted in `src/ui/src/components/__tests__/BindingReview.test.tsx`.

## Logging

**Framework:** console and process-level output; no dedicated application logging framework was detected in the inspected source.

**Patterns:**
- Avoid incidental logging in unit tests. E2E diagnostics are opt-in through environment flags such as `E2E_TRACE` and `E2E_BACKEND_LOGS` in `src/ui/e2e/fixtures.ts`.
- Keep diagnostics synthetic and avoid logging real dataset contents; the E2E fixture logs request metadata only when explicitly enabled in `src/ui/e2e/fixtures.ts`.

## Comments

**When to Comment:**
- Comment non-obvious constraints, compatibility decisions, security boundaries, or test oracles; examples include `src/ui/vite.config.ts`, `src/ui/e2e/fixtures.ts`, and `src/ui/src/views/grid/model.property.test.ts`.
- Do not add comments that merely restate straightforward code. Prefer a short explanation of why a behavior is required.

**JSDoc/TSDoc:**
- JSDoc is used selectively for exported or test infrastructure helpers, such as `backendBinary` and `installTauriShim` in `src/ui/e2e/fixtures.ts`.
- Go documentation comments are used for package or exported behavior where needed; ordinary private functions generally rely on clear names and tests.

## Function Design

**Size:** Keep functions focused on one transformation, state transition, or test setup concern. Pure helpers are extracted and tested directly, as in `src/ui/src/views/workflow/scanDraft.ts` and `src/ui/src/views/grid/model.ts`.

**Parameters:** Prefer typed domain objects or small parameter sets over unstructured argument lists. Use `map[string]any` only at dynamic recipe/config boundaries, as seen in `src/backend/transform/transform_test.go`.

**Return Values:**
- Go returns explicit values plus errors for fallible operations and uses pointers for mutable domain objects where appropriate.
- TypeScript uses precise return types inferred or declared from domain models; async API functions return promises and normalize failures through the API layer.
- Preserve stable object identity when state semantics require it; `src/ui/src/store/__tests__/workflowStore.test.ts` explicitly verifies authoritative object replacement and newer-state retention.

## Module Design

**Exports:**
- Export narrowly from feature modules; colocated helper tests import the functions under test directly, as in `src/ui/src/views/workflow/ScanDraft.test.tsx`.
- Keep React views/components separate from pure transformation helpers and API clients, following the structure under `src/ui/src/views/`, `src/ui/src/components/`, and `src/ui/src/api/`.

**Barrel Files:**
- Small API and type barrels exist, including `src/ui/src/api/index.ts` and `src/ui/src/types/index.ts`; use them when they are the established public surface, but do not introduce a barrel solely to avoid a short relative import.

---

*Convention analysis: 2026-12-14*
