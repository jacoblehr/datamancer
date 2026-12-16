# Property-based and mutation testing plan

**Status:** Pilot implemented and expanded once (see the expansion round). The goal is to find reproducible product bugs and weak test assertions, not to maximize a mutation score. Property tests check the real implementation over generated inputs. Mutation tools make temporary changes to the implementation and check whether the suite catches them; a survivor is a lead, not proof of a product bug.

## Run the pilot locally

Install the normal dependencies with `npm ci`. Use the Go version in `go.mod` and Node 22 or newer. The mutation command installs the pinned Gremlins binary into `.testing-results/tools/` on its first run; allow Go's automatic toolchain download for building it. Stryker and fast-check are pinned dev dependencies. Stryker's sandbox uses the JavaScript TypeScript 6 API to read the UI workspace config at `src/ui/tsconfig.json`; the root pins it for that purpose only. The UI workspace still builds and type-checks with TypeScript 7.

```sh
make test-properties   # deterministic Go and UI properties
make test-fuzz         # extended properties and three Go fuzz targets
make test-mutation     # Go binding and SQL expressions, plus UI grid model and filters
```

Logs and JSON reports are written to `.testing-results/` and overwritten on the next run. Go fuzzing writes any failing corpus entry to the target package's `testdata/fuzz/`; keep and review it before committing a regression. `DATAMANCER_TEST_SEED` changes the Go binding and UI property seeds. `DATAMANCER_PROPERTY_RUNS` controls the UI case count (200 normally; 3,000 in `test-fuzz`). `DATAMANCER_FUZZ_TIME` accepts either a duration or an execution count such as `200000x`. Go's fuzz engine chooses its own inputs independently of the property seed.

```sh
# Replay a Go fuzz failure copied from a run's artifacts:
go test ./src/backend/duckdb -run '^FuzzCheckSQLExpression/<corpus-id>$'
# Replay the minimized UI counterexample using the seed and path in the log:
DATAMANCER_TEST_SEED=131 DATAMANCER_PROPERTY_PATH='<path>' \
  npm test --workspace=src/ui -- src/views/grid/model.property.test.ts
```

## 1. Establish a small baseline

Keep the existing example tests, Go race suite, and Playwright checks. Start with pure code so hundreds of generated cases and dozens of mutations can run without DuckDB, a browser, or Docker.

| Pilot | Generate | Assert |
|---|---|---|
| Go schema binding (`src/backend/binding`) | Small schemas, column permutations, aliases, missing fields, and collisions | An exact compatible schema binds; column order alone does not change the mapping by name; a ready mapping never assigns one actual column to two expected columns; a missing required field cannot silently bind. |
| SQL expression checker (`src/backend/duckdb`, `FuzzCheckSQLExpression`) | Mutate SQL expression seeds and cover syntax-tree limits with targeted tests | The checker does not panic and accepts only supported scalar expressions. |
| UI grid pagination (`src/ui/src/views/grid/model.ts`) | Totals including zero, legal offsets, supported page sizes, and full or partial pages | The last offset is aligned and covers the final row; empty results report no page; displayed ranges never exceed the total under the tested preconditions. |

Use Go's [native fuzzing](https://go.dev/doc/security/fuzz/) for discovery and replayed seeds. Use a fixed, configurable seed and a small case budget for PR properties, with [fast-check](https://fast-check.dev/docs/tutorials/setting-up-your-test-environment/property-based-testing-with-vitest/) as the UI candidate. Keep dependency additions test-only and pin them if adopted. If these pilots pay off, add a differential DuckDB/Go test for a small generated dataset using the existing parity tests as a starting point. Keep it out of the first mutation run.

## 2. Calibrate mutation runs before expanding scope

The pilot uses [Gremlins](https://github.com/go-gremlins/gremlins) v0.8.0 on the binding package and [StrykerJS's Vitest runner](https://stryker-mutator.io/docs/stryker-js/vitest-runner/) 10.1.1 on the grid model. Gremlins uses Go overlays, and Stryker uses its sandbox; neither edits source in the checkout. Record tool versions, targets, elapsed time, and killed, surviving, uncovered, invalid, and timed-out mutants where reported.

Run the unchanged suite first to establish that it is green. In isolation, deliberately let a missing required field pass and introduce a last-page off-by-one as positive controls; both must fail for the intended reason. Compare the existing suite with the same suite plus the new properties against the same mutation scope. If property tests merely duplicate existing assertions, improve the generators or choose another target instead of adding redundant tests.

## 3. Run continuously and turn findings into fixes

| When | Run | Handling |
|---|---|---|
| PR and push | Existing Go and Vitest jobs run bounded, deterministic properties and saved regression cases. Aim to add under 30 seconds to the existing jobs. | An actual property or regression failure blocks the check. Print the seed and replay instructions. |
| Nightly and manual | Run extended properties with a recorded seed and three Go fuzz targets at 500,000 executions each by default. | Upload logs and minimized synthetic counterexamples even on failure. Replay against the same commit before filing a bug. |
| Weekly and manual | Run scoped mutations in a separate job capped at 20 minutes. | Publish reports for review, with timeouts and uncovered mutants separated from survivors. Do not gate PRs on a global score. |

Use separate scheduled jobs so discovery time cannot delay normal CI. Give scheduled jobs read-only repository access and no service credentials. Do not persist checkout credentials, commit automatically, or upload real dataset rows. Include the commit, tool versions, package/file, seed and shrink path (or Go corpus entry), expected invariant, and replay command in each finding. A maintainer should review new findings weekly, deduplicate them, and classify them as a product bug, missing assertion, equivalent mutant, or tooling/timeout issue. For a real bug, save the smallest failing case as a normal regression test and verify it fails before fixing production code. For a meaningful survivor, strengthen the test and rerun the scoped mutation job. Record why an equivalent mutant was dismissed rather than excluding an entire file.

## Initial local baseline

Three rounds on Linux (Go 1.25.0, Node 24.24.0) ran 1,000 UI property cases and 200,000 fuzz executions **per target** per round. The Node 22/npm 10 install was checked separately. The same 1,000-case UI budget was used inside the mutation runs. Reports from these runs are local under `.testing-results/baseline-counts/`.

| Property seed | Properties and fuzzing | Go binding mutations | Grid model mutations |
|---|---|---|---|
| 131 | Passed; 600,000 fuzz executions | 71 killed, 35 survived | 23 killed, 3 survived |
| 271 | Passed; 600,000 fuzz executions | 71 killed, 35 survived | 23 killed, 3 survived |
| 577 | Passed; 600,000 fuzz executions | 71 killed, 35 survived | 23 killed, 3 survived |

There were no uncovered, invalid, timed-out, or errored mutants in these rounds. The mutations that let a missing required column pass or introduced a last-page off-by-one were both killed. A separate run with the generated tests removed (keeping the new null-rate regression) produced identical mutation outcomes in both targets. The generated tests found the boundary bug below, but did not improve this pilot's mutation scores. An earlier wall-clock fuzz run returned a harness deadline without a counterexample; the execution-count runs above completed normally.

- **Found and fixed:** A change from 102 nulls out of 340 rows to 184 out of 460 (30% to 40%) incorrectly triggered null-rate drift. Exact fraction comparison now keeps a 10-point change below the strict warning threshold. Generated cases and an explicit regression cover the boundary.
- **Confirmed, fixed:** A literal `__DATAMANCER_NULL__` value in a grid filter shares the blank option's key and label. The grid's null marker survived mutation; a direct reproduction confirmed the collision. Fixed in Phase 20: filter keys escape marker-like values, the backend filter takes an explicit `blank` flag with literal `values`, and saved steps keep each meaning. Tests cover the UI key mapping, the saved step and the DuckDB query.
- **Test gaps to review:** Binding survivors include accepting a negative emptied-values limit or rejecting a zero one, and changing how an exact 50% row-count change is classified. Two grid survivors drop zero-only branches that give the same answer for supported nonnegative pagination inputs; do not add tests merely to kill them.

## Expansion round (grid filters, transform parity, expression mutation)

Scope chosen from the pilot's evidence: the blank/literal collision lived in the grid filter modules, and the DuckDB/Go parity oracle already had only a hand-written table.

| Target | Addition | Result |
|---|---|---|
| Grid filter modules (actual sources: `src/ui/src/views/grid/utils.ts`, `src/ui/src/views/grid/filterOptions.ts`, `src/ui/src/views/grid/toSteps.ts`) | Implemented property test at `src/ui/src/views/grid/filters.property.test.ts`: key mapping is one-to-one and reversible, one option per distinct value with a single blank option, and a saved step lists exactly the selected values. Plus example tests for conditions, naming, ordering and clipboard helpers. | The properties fail when the Phase 20 escaping is removed. Mutation: 13 survivors and 0 uncovered of 291 mutants (95.6%), up from 63.9% with 40 uncovered. Survivors are zero-only pagination branches, anchors that equal the unanchored regex for these inputs, and arrow-function stubs of helpers whose output the golden SQL tests already pin. |
| DuckDB vs Go transforms | `TestGeneratedTransformParity` generates random tables (unicode, quotes, whitespace, nulls) and runs 12 column transforms through both engines. | Seeds 131, 271 and 577 at 300 tables each, 900 in total, found no disagreement. The only difference was an empty result (nil vs `[]`), so the comparison treats those as equal. |
| Join, union and aggregate | `TestGeneratedJoinUnionAggregateMatchReferenceModels`. These run only in SQL, so there is no Go twin: the oracle is a small reference model of the documented semantics (input order then reference order, NULL keys never match, left join keeps unmatched rows, union by name, one aggregate row per key with NULL last). | 6,000 generated table pairs across four seeds found no disagreement. The test fails when the reference model is deliberately broken. |
| SQL expression allow-list (actual source: `src/backend/duckdb/sqlexpr.go`) | `make test-mutation` enforces a 95% efficacy gate. | First run: 39 killed, 8 survived (83%). After adding tests for exact limits, syntax-tree checks and single-child nesting: 50 of 50 killed. |

Cost in the expansion round: property and fuzz runs added about 4 seconds; the UI mutation run added about 10 seconds.

**Larger run (all property, fuzz and mutation targets).** 3,000,000 executions per fuzz target, 20,000 UI property cases and 20,000 generated parity tables passed, and 3,000 further parity tables across six seeds also passed. Parity generation covers title case, split, regex extract and validate, URL validation, number and currency parsing, and sort. SQL expressions have separate engine tests. Mutation efficacy: Go binding 67.0% (unchanged), grid filter modules 95.6% (`src/ui/src/views/grid/filterOptions.ts` 100%).

No Go/SQL parity disagreement and no property or fuzz counterexample was found. Keep DuckDB mutation testing scoped to the expression checker; the broader package suites would exceed the run budget.

## Follow-up from the mutation rerun

- Pinned the TypeScript API Stryker needs and re-ran discovery after a clean `npm ci`; no temporary dependency override is needed.
- Added assertions for exact row-count and distribution-shift thresholds in both directions, and for zero and negative emptied-value limits. Binding improved from 71 to 79 killed mutants out of 106.
- Added grid coverage for multiline filter conditions and simultaneous blank, literal marker, and escape-prefixed selections. Stryker still reports the empty escape-prefix mutant as surviving; a direct mutation in an isolated copy fails both the existing and new grid tests, so the report does not show a missing assertion. The two column-label timeouts are nonterminating mutants, not baseline hangs.

## Exit criteria for the pilot

- A maintainer can replay a property failure from CI artifacts in a clean checkout.
- Both deliberate defects are caught, and one scoped mutation report has been triaged end to end.
- Scheduled runs stay within the stated budgets for two consecutive weeks, with failures distinguishable from tool errors.
- Before expanding, write a short report on reproducible bugs found, meaningful test gaps closed, runtime cost, and the targets worth keeping. A high mutation score alone is not a reason to expand.
