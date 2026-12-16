# Phase 24: Compare Contract and Core Engine - Context

**Gathered:** 2026-12-16
**Status:** Ready for planning

<domain>
## Phase Boundary

A `compare` step in `workflow.v1`. It takes the current (primary) dataset as the expected side and one named reference
input as the actual side; the reference side can be prepared with inline `reference_steps`. It matches records on
positionally mapped keys, compares fields with typed semantics and per-field tolerances, and outputs classified
findings. The step runs through the shared runner, so desktop and `datamancer-backend run` produce identical results.

Requirements: CMP-01 to CMP-09.

Not in this phase: persisted findings artifacts and backend query APIs, CSV/JSON/HTML reports, `fail_on` and exit codes
(Phase 25); the desktop compare editor and diff view (Phase 26); value trace and the 100k benchmark (Phase 27). Phase 24
must still leave what those need: stable source row IDs on every finding, and summary counts computable from the
step's output.

</domain>

<decisions>
## Implementation Decisions

### Carried from the milestone (locked)

- **D-01:** The current dataset is the expected side; the reference input is the actual side. `missing` means a key
  only on the expected side; `unexpected` means a key only on the actual side.
- **D-02:** The reference side is prepared with an inline, ordered `reference_steps` list using existing step types,
  run against the reference snapshot only. No referenced recipes, no DAG. — **Reversibility:** costly — the recipe
  syntax is published once users save recipes; changing it needs a recipe migration.
- **D-03:** Record categories are exactly `match`, `value_discrepancy`, `missing`, `unexpected`, `duplicate_key`. A
  field-level result is `equal`, `tolerated` or `different`. — **Reversibility:** one-way — category names become a
  CI and export contract in Phase 25.
- **D-04:** Typed comparison: null equals null and differs from empty string; decimals compare exactly; IDs stay text;
  dates compare as calendar dates; a naive timestamp field needs a declared timezone or the recipe is rejected at
  validation. No implicit trim, case-fold or coercion on keys or fields.
- **D-05:** Tolerances are per field, absolute and/or relative:
  `abs(actual - expected) <= max(absolute, relative * max(abs(expected), abs(actual)))`. Within tolerance is
  `tolerated`, not `equal`.

### Step output

- **D-06:** Compare replaces the pipeline's dataset with the findings dataset, the same way `join` and `aggregate`
  replace it. Steps after compare (filter, sort, select) act on findings. Compare does not have to be the last step.
  — **Reversibility:** costly — recipes and the Phase 26 view build on this shape.
- **D-07:** By default, matched records are not output as rows; they are counted. An option (e.g. `include_matches:
  true`) outputs them as `match` rows. Fields within tolerance are output as `tolerated` rows by default, so the user
  can see what tolerance hid.
- **D-08:** Summary counts (rows per side, unique, duplicate and null keys, matched, discrepant, missing, unexpected,
  tolerated, fields compared, one-sided columns) are computed by the step and attached to its result so Phase 25 can
  persist them. They must not depend on `include_matches`.

### Which fields are compared

- **D-09:** Columns with the same name on both sides (after `reference_steps`) are compared automatically. `fields:`
  maps renamed columns and attaches a per-side transform or expression and a tolerance. `ignore:` excludes columns
  from comparison. Key columns are never compared as fields.
- **D-10:** Columns present on only one side and not mapped are not an error. They are listed in the summary as
  one-sided columns.
- **D-11:** Same-named columns with incompatible types (for example, text against decimal) are a validation error
  naming the column and both types. The fix is an explicit cast or transform. Safe widening (integer to decimal) is
  allowed.

### Finding row shape

- **D-12:** One finding row per differing (or tolerated) field. A record with three bad fields gives three
  `value_discrepancy` rows sharing the same key. Missing, unexpected and duplicate-key records give one row each.
  — **Reversibility:** one-way — this is the CSV/JSON export shape in Phase 25 and the diff view's model in Phase 26.
- **D-13:** Finding columns include at least: `category`, `field_result` (equal/tolerated/different, null for
  record-level rows), the key (one column per key component, named after the expected side), `field`, `expected`,
  `actual`, `delta` (numeric fields), `tolerance` (effective), `reason` (for duplicate_key), and source row ID columns
  for each side. The column list and names are settled during planning, but each concept must be present.
- **D-14:** Findings are output in a total, deterministic order (category, key, field, source row IDs) so identical
  inputs give identical output.

### Duplicate and null keys

- **D-15:** Every row whose normalised key repeats on its side, or contains a null component, is held back from
  matching and value comparison. The step never multiplies rows and never picks "the first" row.
- **D-16:** One `duplicate_key` finding per duplicate key group per side, with `reason` = `duplicate` or `null_key`, the
  row count, and the source row IDs of every row in the group.
- **D-17:** Duplicate or null keys never fail the step immediately. This differs from `join`, which refuses a
  repeated reference key. Failing is decided by `fail_on` in Phase 25. — **Reversibility:** reversible.

### Claude's Discretion

- Exact YAML parameter names (`input`, `keys`, `fields`, `ignore`, `reference_steps`, `include_matches`, the tolerance
  shape) and how they normalise into a typed `domain` spec. Follow the research sketch in
  `.planning/research/ARCHITECTURE.md` (Pattern 1) unless the catalog conventions in `src/backend/catalog` suggest
  better names.
- How stable source row IDs are assigned (for example, row position in the immutable input snapshot, carried through
  `reference_steps`) as long as they are stable across replays of the same snapshot and unique per side.
- Key normalisation option names (trim, case, cast) and where they are declared (per key mapping).
- How per-field transforms are expressed: reuse the existing typed SQL expressions (`docs/guides/expressions.md`) in
  preference to a new mini-language.
- Whether `reference_steps` may include steps that need another named input (for example, a join). Allowed only if it
  stays within the no-DAG rule; otherwise reject with a clear message.
- Validation error wording, catalog entry text, and the example in the catalog.

</decisions>

<canonical_refs>
## Canonical References

**Downstream agents MUST read these before planning or implementing.**

### Milestone scope and semantics

- `.planning/REQUIREMENTS.md` — CMP-01 to CMP-09 (this phase), and FND/VIEW/TRACE needs this phase must not block.
- `.planning/ROADMAP.md` §Phase 24 — goal and success criteria.
- `.planning/research/SUMMARY.md` — recommended approach and phase ordering.
- `.planning/research/FEATURES.md` §Recommended Comparison Semantics — null, type, number, date and direction
  defaults.
- `.planning/research/ARCHITECTURE.md` — Pattern 1 (compare recipe sketch) and Pattern 2 (inline reference steps).
- `.planning/research/PITFALLS.md` — NULL semantics, duplicate-key explosion, type mismatches, column collisions,
  deterministic order.

### Existing product contracts

- `docs/architecture/overview.md` — UI, Tauri shell and Go/DuckDB sidecar boundaries, shared execution path.
- `docs/guides/headless.md` — CLI inputs, exit codes, `steps`, `test`, `inspect`, `run --dry-run`.
- `docs/guides/expressions.md` — typed SQL expressions to reuse for field transforms.
- `examples/sample-reconciliation/` — current join-based reconciliation; useful as a before/after example.

</canonical_refs>

<code_context>
## Existing Code Insights

### Reusable Assets

- `src/backend/duckdb/combine.go`: `combineSQL`, `joinKeys`, `checkJoinReference` and `RepeatedKeys`. These are the
  current two-input step and duplicate-key profiling, and the model for binding a named reference input.
- `src/backend/duckdb/expression_steps.go`, `sqlexpr.go`: typed expression compilation for per-field transforms.
- `src/backend/duckdb/checks.go`: existing check and assert machinery (`assert` steps, exit code 3 path), relevant
  later for `fail_on`.
- `src/backend/catalog/catalog.go`, `validate.go`: step catalog entries (params, notes, examples) and validation;
  `join` and `union` are validated as two-input steps at `validate.go:219`.
- `src/backend/workflow/plan.go`: `Compile` and `CompilePreview`, which turn a workflow into planned steps.

### Established Patterns

- Steps are `domain.TransformSpec` with an `op` and generic `params`, validated by the catalog and compiled to DuckDB
  SQL over immutable Parquet snapshots.
- Named inputs come from the recipe `inputs:` list with column contracts and aliases (`src/backend/binding`), supplied
  with `--input NAME=FILE` on the CLI.
- Each step's result is kept as an intermediate dataset (`domain.Run.StepDatasetIDs`), which Phase 27 tracing will
  build on.
- Generated and property tests check parity between engine paths (`src/backend/duckdb/parity_properties_test.go`,
  `combine_properties_test.go`); compare should get the same treatment.

### Integration Points

- New op `compare` in the catalog, validator, compiler and DuckDB step execution.
- Applying `reference_steps` to the reference snapshot before comparison, through the same step compiler.
- The step result must carry summary counts for Phase 25 to persist on the run.

</code_context>

<specifics>
## Specific Ideas

- The flagship demo from the product direction: legacy `customer_id, first_name, last_name, balance_cents` against
  replacement `external_id, full_name, balance`. Key `customer_id` to `external_id`; `full_name` compared with a
  concatenation of the first and last names; `balance_cents / 100` against `balance`. It should give 1 match, 1 value
  discrepancy, 1 missing and 1 unexpected record. Use it as an acceptance fixture.
- The `.planning/codebase/` maps predate the December simplification and are stale. Read the code, not the maps.

</specifics>

<deferred>
## Deferred Ideas

None. The discussion stayed within the phase scope.

</deferred>

---

*Phase: 24-compare-contract-and-core-engine*
*Context gathered: 2026-12-16*
