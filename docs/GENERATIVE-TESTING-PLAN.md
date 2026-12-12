# Property-based and mutation testing plan

**Status:** Proposed; not scheduled. The goal is to find reproducible product bugs and weak test assertions, not to maximize a mutation score. Property tests check the real implementation over generated inputs. Mutation tools make temporary changes to the implementation and check whether the suite catches them; a survivor is a lead, not proof of a product bug.

## 1. Establish a small baseline

Keep the existing example tests, Go race suite, and Playwright checks. Start with pure code so hundreds of generated cases and dozens of mutations can run without DuckDB, a browser, or Docker.

| Pilot | Generate | Assert |
|---|---|---|
| Go schema binding (`src/backend/binding`) | Small schemas, column permutations, aliases, missing fields, and collisions | An exact compatible schema binds; column order alone does not change the mapping by name; a ready mapping never assigns one actual column to two expected columns; a missing required field cannot silently bind. |
| Go DSL (`src/backend/dsl`) | Keep the existing parser fuzz seeds; add bounded, valid expressions with integer literals, arithmetic, and parentheses for a separately constructed oracle | The existing malformed-input target does not panic. For valid generated expressions, evaluation agrees with the independently computed result. Bound depth, magnitude and allowed operators so failures represent semantic disagreements, not overflow or unsupported syntax. |
| UI grid pagination (`src/ui/src/views/grid/model.ts`) | Totals including zero, legal offsets, supported page sizes, and full or partial pages | The last offset is aligned and covers the final row; empty results report no page; displayed ranges never exceed the total under the tested preconditions. |

Use Go's [native fuzzing](https://go.dev/doc/security/fuzz/) for discovery and replayed seeds. Use a fixed, configurable seed and a small case budget for PR properties, with [fast-check](https://fast-check.dev/docs/tutorials/setting-up-your-test-environment/property-based-testing-with-vitest/) as the UI candidate. Keep dependency additions test-only and pin them if adopted. If these pilots pay off, add a differential DuckDB/Go test for a small generated dataset using the existing parity tests as a starting point. Keep it out of the first mutation run.

## 2. Calibrate mutation runs before expanding scope

Trial [Gremlins](https://github.com/go-gremlins/gremlins) on the binding package and [StrykerJS's Vitest runner](https://stryker-mutator.io/docs/stryker-js/vitest-runner/) on the grid model. Verify compatibility with the repo's Go version, Node 22, Vitest workspace, and lockfile before adopting either tool. Record versions, target files, elapsed time, and counts for killed, surviving, uncovered, invalid, and timed-out mutants where the runner reports them. Mutation runs must use an isolated checkout or sandbox and must not change tracked source. If a runner doesn't work on the current toolchain or within budget, keep the pilot small and use documented manual mutation probes while evaluating an alternative.

Run the unchanged suite first to establish that it is green. In isolation, deliberately let a missing required field pass and introduce a last-page off-by-one as positive controls; both must fail for the intended reason. Compare the existing suite with the same suite plus the new properties against the same mutation scope. If property tests merely duplicate existing assertions, improve the generators or choose another target instead of adding redundant tests.

## 3. Run continuously and turn findings into fixes

| When | Run | Handling |
|---|---|---|
| PR and push | Existing Go and Vitest jobs run bounded, deterministic properties and saved regression cases. Aim to add under 30 seconds to the existing jobs. | An actual property or regression failure blocks the check. Print the seed and replay instructions. |
| Nightly and manual | Run extended properties with recorded seeds and Go fuzz targets one at a time, initially 60 seconds each. | Upload logs and minimized synthetic counterexamples even on failure. Replay against the same commit before filing a bug. |
| Weekly and manual | Run scoped mutation jobs, initially capped at 15 minutes per language. | Publish reports for review, with timeouts and uncovered mutants separated from surviving mutants. Do not gate PRs on a global score. |

Use separate scheduled jobs so discovery time cannot delay normal CI. Give scheduled jobs read-only repository access and no service credentials. Do not persist checkout credentials, commit automatically, or upload real dataset rows. Include the commit, tool versions, package/file, seed and shrink path (or Go corpus entry), expected invariant, and replay command in each finding. A maintainer should review new findings weekly, deduplicate them, and classify them as a product bug, missing assertion, equivalent mutant, or tooling/timeout issue. For a real bug, save the smallest failing case as a normal regression test and verify it fails before fixing production code. For a meaningful survivor, strengthen the test and rerun the scoped mutation job. Record why an equivalent mutant was dismissed rather than excluding an entire file.

## Exit criteria for the pilot

- A maintainer can replay a property failure from CI artifacts in a clean checkout.
- Both deliberate defects are caught, and one scoped mutation report has been triaged end to end.
- Scheduled runs stay within the stated budgets for two consecutive weeks, with failures distinguishable from tool errors.
- Before expanding, write a short report on reproducible bugs found, meaningful test gaps closed, runtime cost, and the targets worth keeping. A high mutation score alone is not a reason to expand.
