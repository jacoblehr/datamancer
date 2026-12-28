# Phase 24: Compare Contract and Core Engine - Research

**Researched:** 2026-12-16  
**Domain:** Go/DuckDB workflow comparison engine and typed `workflow.v1` contract  
**Confidence:** HIGH for repository integration; MEDIUM for the final YAML/finding column names

<user_constraints>
## User Constraints (from CONTEXT.md)

### Locked Decisions

- **D-01:** The current dataset is the expected side; the reference input is the actual side. `missing` means a key only on the expected side; `unexpected` means a key only on the actual side.
- **D-02:** The reference side is prepared with an inline, ordered `reference_steps` list using existing step types, run against the reference snapshot only. No referenced recipes, no DAG. — **Reversibility:** costly — the recipe syntax is published once users save recipes; changing it needs a recipe migration.
- **D-03:** Record categories are exactly `match`, `value_discrepancy`, `missing`, `unexpected`, `duplicate_key`. A field-level result is `equal`, `tolerated` or `different`. — **Reversibility:** one-way — category names become a CI and export contract in Phase 25.
- **D-04:** Typed comparison: null equals null and differs from empty string; decimals compare exactly; IDs stay text; dates compare as calendar dates; a naive timestamp field needs a declared timezone or the recipe is rejected at validation. No implicit trim, case-fold or coercion on keys or fields.
- **D-05:** Tolerances are per field, absolute and/or relative: `abs(actual - expected) <= max(absolute, relative * max(abs(expected), abs(actual)))`. Within tolerance is `tolerated`, not `equal`.
- **D-06:** Compare replaces the pipeline's dataset with the findings dataset, the same way `join` and `aggregate` replace it. Steps after compare (filter, sort, select) act on findings. Compare does not have to be the last step. — **Reversibility:** costly — recipes and the Phase 26 view build on this shape.
- **D-07:** By default, matched records are not output as rows; they are counted. An option (e.g. `include_matches: true`) outputs them as `match` rows. Fields within tolerance are output as `tolerated` rows by default, so the user can see what tolerance hid.
- **D-08:** Summary counts (rows per side, unique, duplicate and null keys, matched, discrepant, missing, unexpected, tolerated, fields compared, one-sided columns) are computed by the step and attached to its result so Phase 25 can persist them. They must not depend on `include_matches`.
- **D-09:** Columns with the same name on both sides (after `reference_steps`) are compared automatically. `fields:` maps renamed columns and attaches a per-side transform or expression and a tolerance. `ignore:` excludes columns from comparison. Key columns are never compared as fields.
- **D-10:** Columns present on only one side and not mapped are not an error. They are listed in the summary as one-sided columns.
- **D-11:** Same-named columns with incompatible types (for example, text against decimal) are a validation error naming the column and both types. The fix is an explicit cast or transform. Safe widening (integer to decimal) is allowed.
- **D-12:** One finding row per differing (or tolerated) field. A record with three bad fields gives three `value_discrepancy` rows sharing the same key. Missing, unexpected and duplicate-key records give one row each.
- **D-13:** Finding columns include at least: `category`, `field_result` (equal/tolerated/different, null for record-level rows), the key (one column per key component, named after the expected side), `field`, `expected`, `actual`, `delta` (numeric fields), `tolerance` (effective), `reason` (for duplicate_key), the row count, and source row ID columns for each side. The column list and names are settled during planning, but each concept must be present.
- **D-14:** Findings are output in a total, deterministic order (category, key, field, source row IDs) so identical inputs give identical output.
- **D-15:** Every row whose normalised key repeats on its side, or contains a null component, is held back from matching and value comparison. The step never multiplies rows and never picks "the first" row.
- **D-16:** One `duplicate_key` finding per duplicate key group per side, with `reason` = `duplicate` or `null_key`, the row count, and the source row IDs of every row in the group.
- **D-17:** Duplicate or null keys never fail the step immediately. This differs from `join`, which refuses a repeated reference key. Failing is decided by `fail_on` in Phase 25. — **Reversibility:** reversible.

### Claude's Discretion

- Exact YAML parameter names (`input`, `keys`, `fields`, `ignore`, `reference_steps`, `include_matches`, the tolerance shape) and how they normalise into a typed `domain` spec. Follow the research sketch in `.planning/research/ARCHITECTURE.md` (Pattern 1) unless the catalog conventions in `src/backend/catalog` suggest better names.
- How stable source row IDs are assigned (for example, row position in the immutable input snapshot, carried through `reference_steps`) as long as they are stable across replays of the same snapshot and unique per side.
- Key normalisation option names (trim, case, cast) and where they are declared (per key mapping).
- How per-field transforms are expressed: reuse the existing typed SQL expressions (`docs/guides/expressions.md`) in preference to a new mini-language.
- Whether `reference_steps` may include steps that need another named input (for example, a join). Allowed only if it stays within the no-DAG rule; otherwise reject with a clear message.
- Validation error wording, catalog entry text, and the example in the catalog.

### Deferred Ideas (OUT OF SCOPE)

None. The discussion stayed within the phase scope.
</user_constraints>

<phase_requirements>
## Phase Requirements

| ID | Description | Research Support |
|----|-------------|------------------|
| CMP-01 | Compare current expected dataset with named reference input | Existing `join` binding path provides the contract and runner seam; add `compare` to the same path. |
| CMP-02 | Inline reference-only preparation | Compile a bounded ordered list by repeatedly applying existing transforms to the bound reference snapshot; reject nested input/DAG behavior. |
| CMP-03 | Positional composite key mapping | Use a typed key mapping rather than `join`'s same-name `params.on`; validate each side and preserve raw/normalised components. |
| CMP-04 | Explicit key normalization | Build normalization expressions only from declared per-key policies; no implicit trim/case/cast. |
| CMP-05 | Renamed fields and per-side transforms | Reuse `TransformRelation`/`TransformSQL` and the allow-listed SQL expression compiler for side-specific projections. |
| CMP-06 | Absolute/relative tolerance | Compare typed numeric projections with D-05's max formula and emit `equal`/`tolerated`/`different`. |
| CMP-07 | Exactly-once categories and duplicate/null handling | Profile both sides before matching; hold invalid groups out of the join and unpivot only one record finding per group. |
| CMP-08 | Typed semantics and naive timestamp validation | Use `domain.Column`/`DBType` metadata after binding/reference preparation; reject incompatible types and undeclared naive timestamps before SQL execution. |
| CMP-09 | Desktop/CLI parity | Keep compilation and execution in `server.runWorkflow`/`applyDatasetTransform`; add desktop-vs-`RunHeadlessInputs` ordered output parity tests. |
</phase_requirements>

## Summary

Phase 24 should add `compare` as a normal `workflow.v1` operation in the existing ordered Go/DuckDB runner, not introduce a comparison workflow or DAG. The primary pipeline remains the expected side; `params.input` identifies the named actual/reference input. The reference snapshot is prepared by a bounded, ordered `reference_steps` list, each step using the existing transform compiler against the current reference relation only. The compare operation then publishes a findings dataset as the current pipeline dataset, so later ordinary steps see findings as required by D-06.

The critical implementation boundary is between structural recipe validation and data-aware validation. `catalog.Validate` and `workflow.Compile` currently validate operation shape and named-input references without reading data; after `prepareRunInputs` or preview binding, the compare compiler can validate actual known columns/types and reject D-11/D-04 violations before producing SQL. Duplicate/null keys are data findings, not recipe errors. The engine must profile both sides first, then match only valid unique composite keys. This prevents a full join from multiplying duplicates and makes each source row classifiable exactly once.

**Primary recommendation:** introduce a typed `CompareSpec`/finding contract, materialize a stable hidden source-row identity before compare and preserve it through reference steps, compile a dedicated duplicate-profile → valid-key FULL OUTER JOIN → field-comparison → finding-unpivot relation in DuckDB, and attach a `CompareSummary` to the run's per-step result metadata while retaining findings as the step dataset.

## Architectural Responsibility Map

| Capability | Primary Tier | Secondary Tier | Rationale |
|---|---|---|---|
| Compare recipe contract and validation | API / Backend | — | `catalog.Validate`/`workflow.Compile` own recipe structure and runner acceptance. |
| Named reference binding | API / Backend | Database / Storage | `prepareRunInputs` resolves contracts and produces canonical snapshots before execution. |
| Inline reference preparation | API / Backend | Database / Storage | It is an ordered bounded sub-plan over one already-bound reference snapshot, not a graph. |
| Key normalization and duplicate profiling | Database / Storage | API / Backend | DuckDB should group and join without materializing all rows in Go. |
| Typed field comparison and finding generation | Database / Storage | API / Backend | SQL preserves exact typed arithmetic and produces the findings relation. |
| Summary counts and result metadata | API / Backend | Database / Storage | Counts are run/step contract data; large finding rows belong in the output snapshot. |
| Desktop/CLI parity | API / Backend | Browser / Client | Both callers already converge on the server runner; UI must render backend classifications, not recalculate them. |

## Project Constraints (from CLAUDE.md)

No `CLAUDE.md` or `.claude/CLAUDE.md` exists in the repository, so there are no additional project directives. Repository guidance from `CONTRIBUTING.md` and `docs/guides/development.md` applies: use `gofmt`, `go vet`, static checks, Go/UI tests, and avoid unrelated formatting or generated artifacts. [VERIFIED: CONTRIBUTING.md:17-31] [VERIFIED: docs/guides/development.md:88-119]

## Standard Stack

No new external package is needed for this phase. The existing stack is the required stack:

| Component | Version/evidence | Purpose | Recommendation |
|---|---|---|---|
| Go | `go1.26.12` in the development guide and installed in this session | Contract, runner, validation, result metadata | Extend existing backend packages. [VERIFIED: docs/guides/development.md:13-18] |
| DuckDB through existing Go store | Existing `src/backend/duckdb` Store and SQL compiler | Duplicate profiling, typed compare, full outer join, findings materialization | Add compare-specific SQL/compiler functions; do not add a second diff engine. [VERIFIED: src/backend/duckdb/store.go:292-325] |
| Parquet snapshots | Existing `SnapshotSource` and snapshot publication | Immutable inputs and findings dataset | Keep large data in DuckDB/Parquet, not Go maps or run JSON. [VERIFIED: src/backend/duckdb/transform.go:21-22] |
| Existing typed SQL expressions | `CheckSQLExpression`, allow-listed functions/casts | Per-side field transforms and expressions | Reuse; do not create a compare mini-language. [VERIFIED: src/backend/duckdb/sqlexpr.go:1-30] |
| Existing catalog/schema | `catalog.Steps`, `catalog.Schema`, `catalog.Validate` | `steps --schema`, recipe validation, examples | Add one catalog entry plus cross-field checks. [VERIFIED: src/backend/catalog/catalog.go:1-30] [VERIFIED: src/backend/catalog/schema.go:1-8] |

There is no package-install task and therefore no Package Legitimacy Audit: the recommendation is repository code plus existing dependencies only.

## Architecture Patterns

### System Architecture Diagram

```text
workflow.v1 YAML
  -> catalog.Validate / recipe.Unmarshal / workflow.Compile
  -> shared server runner (desktop API or RunHeadlessInputs)
  -> prepareRunInputs: primary expected + named actual snapshot
  -> compare reference_steps: ordered transforms on actual snapshot only
  -> stable side row IDs + typed key/field projections
  -> duplicate/null profiles on both sides
       | invalid groups -> duplicate_key findings
       | valid unique keys -> FULL OUTER JOIN
  -> field comparisons + tolerance classification
       | field differences/tolerated -> one finding per field
       | left-only -> missing; right-only -> unexpected
  -> deterministic ordered findings snapshot
  -> current pipeline dataset; CompareSummary attached to run/step result
```

### Pattern 1: Two-input binding follows `join`

The current two-input path is explicit and reusable:

1. `workflow.ReferencedInputs` currently recognizes `join`, `union`, and corrections by reading `params.input`; `Compile` also enforces one primary input and requires `params.dataset` or `params.input` for join/union. [VERIFIED: src/backend/workflow/plan.go:112-161] The compare addition must update both the reference classifier and the compile-time named-input check, otherwise the reference is mistaken for a second primary.
2. `RunHeadlessInputs` parses and compiles the recipe, maps the unnamed input to the primary contract, imports every supplied path, and stores IDs in `Run.InputFiles`. [VERIFIED: src/backend/server/headless.go:59-111]
3. `prepareRunInputs` calls `runInputKeys`, binds the primary and references through `prepareInput`, stores reference binding/dataset provenance in `Run.ReferenceInputs`, and returns canonical bound datasets. [VERIFIED: src/backend/server/run_binding.go:80-134]
4. `resolveInputs` turns `params.input` into `params.dataset` containing the bound dataset ID before `TransformRelation` runs. [VERIFIED: src/backend/server/run_binding.go:178-207]
5. `TransformRelation` resolves `params.dataset`, builds `combineSQL`, and materializes the result through the same `applyDatasetTransform`/`sqlDataset` path used by normal steps. [VERIFIED: src/backend/duckdb/sqlstep.go:20-70] [VERIFIED: src/backend/server/bounded_execution.go:87-119]

For `compare`, use the same `params.input` binding, but do not resolve `reference_steps` as outer workflow steps. Normalize the compare spec first, resolve the reference dataset, and run each inline step against a local `currentReference` relation/dataset. A practical implementation is a compare-specific `TransformRelation` branch that loops over inline specs, invokes the existing relation compiler for each, and keeps cleanup functions alive until the final compare query is snapshotted. If reusing `applyDatasetTransform`, ensure those temporary reference snapshots are not inserted into the primary `Run.StepDatasetIDs`; only the final compare findings is an outer step result.

### Pattern 2: Bounded inline reference steps, no DAG

Each inline item should be normalized to an existing `domain.TransformSpec` and compiled in list order. It may reference only the current reference relation's columns. Reject, with a validation error, an inline step that has `params.input`, a fixed external `params.dataset`, nested `compare`, or another operation that requires a second input. Existing transforms already compile over one source path (`TransformSQL`) and existing SQL steps are sandboxed to one table named `input`; these are the reusable execution seams. [VERIFIED: src/backend/duckdb/transform.go:75-84] [VERIFIED: src/backend/duckdb/sqlstep.go:72-119]

Do not call `workflow.Compile` on `reference_steps` as if they were a second workflow: that would re-run primary/reference classification and invite a DAG. Instead, share the per-step operation compiler and apply a dedicated bounded-list validator. The inline list must be included in the compare cache key so changing it cannot reuse stale findings.

### Pattern 3: Stable row IDs are source identity, not join scan order

The current join generates `row_number() OVER ()` aliases inside `combineSQL`; the code comments describe that as input-order preservation, but it is not a suitable durable cross-replay identity. [VERIFIED: src/backend/duckdb/combine.go:11-20] The `Dataset` model currently stores immutable snapshot paths and derived `SourceID`, but no row identity column. [VERIFIED: src/backend/domain/dataset.go:5-32]

Plan a hidden source identity column at snapshot/canonicalization time, before any reference steps. Recommended contract:

- Materialize a side-neutral source ordinal/ID into the immutable imported/bound snapshot, with a deterministic source-snapshot identity plus original row ordinal (or another collision-safe deterministic locator).
- Use distinct finding columns such as `expected_row_id` and `actual_row_id`; uniqueness is per side, and the side qualification prevents collisions.
- Preserve the hidden ID through every reference transform by projecting `*`/the hidden column. For operations that remove or aggregate rows, do not fabricate one source ID; Phase 24 only needs compare inputs/reference steps, but the contract should mark lineage unavailable for future trace work.
- Include the source ID in the compare cache/finding order and never use a post-join `row_number()` as identity.

The exact hidden name is a planning decision, but it must be reserved against user columns and included in every side projection. A compare-local `row_number()` over an immutable, explicitly ordered source relation can be a temporary implementation only if the planner proves the ordering is persisted and replay-stable; the safer plan is to add the identity during snapshot creation.

### Pattern 4: SQL pipeline for duplicate-safe matching

The compare compiler should generate a CTE pipeline, with all identifiers quoted through the existing helpers and all user values represented as literals/parameters:

```sql
WITH
expected AS (
  SELECT <stable_id> AS expected_row_id,
         <raw expected keys>, <normalized expected keys>,
         <typed expected fields>
  FROM read_parquet('<expected snapshot>')
),
actual AS (
  SELECT <stable_id> AS actual_row_id,
         <raw actual keys>, <normalized actual keys>,
         <typed actual fields>
  FROM <reference_steps result>
),
expected_profile AS (
  SELECT <normalized key tuple>, count(*) AS row_count,
         list(expected_row_id ORDER BY expected_row_id) AS row_ids,
         bool_or(<any key component IS NULL>) AS null_key
  FROM expected GROUP BY <normalized key tuple>
),
actual_profile AS (... same shape ...),
invalid_groups AS (
  SELECT 'expected' AS side, ..., 'null_key' AS reason, ...
  FROM expected_profile WHERE null_key
     OR row_count > 1
  UNION ALL
  SELECT 'actual' AS side, ..., ... FROM actual_profile
  WHERE null_key OR row_count > 1
),
valid_expected AS (
  SELECT * FROM expected
  WHERE NOT EXISTS (SELECT 1 FROM invalid expected groups by normalized key)
),
valid_actual AS (...),
matched AS (
  SELECT e.*, a.*
  FROM valid_expected e FULL OUTER JOIN valid_actual a
    ON e.k1_norm IS NOT DISTINCT FROM a.k1_norm
   AND e.k2_norm IS NOT DISTINCT FROM a.k2_norm
),
field_results AS (
  SELECT ..., '<field name>' AS field,
    CASE WHEN e.<value> IS NOT DISTINCT FROM a.<value> THEN 'equal'
         WHEN <numeric tolerance predicate> THEN 'tolerated'
         ELSE 'different' END AS field_result,
    <expected display>, <actual display>, <delta>, <effective tolerance>
  FROM matched
),
findings AS (
  SELECT ... FROM invalid_groups
  UNION ALL
  SELECT ... FROM matched WHERE e IS NULL  -- unexpected/missing branch
  UNION ALL
  SELECT ... FROM field_results
  WHERE field_result = 'tolerated' OR field_result = 'different'
)
SELECT * FROM findings
ORDER BY <category rank>, <normalised/raw key tuple>, <field>, expected_row_id, actual_row_id
```

Important implementation details:

- `GROUP BY` must use the normalized composite tuple and must profile null-bearing rows explicitly; SQL `NULL` grouping can group nulls, but the policy must classify them as `null_key` and exclude them from matching.
- Use `IS NOT DISTINCT FROM` for value equality so null/null is equal and null/empty-string is not. For valid keys, either use ordinary equality after proving all components non-null or use `IS NOT DISTINCT FROM` while retaining the explicit null-key exclusion.
- Use typed expressions, not `CAST(... AS VARCHAR)` for comparison. Decimals remain DECIMAL; integer-to-decimal is the only automatic widening permitted by D-11. IDs remain VARCHAR. Dates compare as DATE values. Timestamp expressions must be timezone-normalized only after the recipe declares the timezone for naive values.
- Use D-05 exactly: `abs(actual - expected) <= greatest(abs_tol, rel_tol * greatest(abs(expected), abs(actual)))`. Treat absent tolerances as zero, reject negative tolerances, and never apply tolerance to text/ID/date fields unless the typed contract explicitly allows a date policy.
- Generate one field row per tolerated/different field by unpivoting a union of one typed comparison SELECT per field. Do not try to store a heterogeneous SQL `expected` column without deciding its representation: a practical finding schema uses stable display text plus type/normalization metadata, while numeric `delta` and tolerance remain typed decimal/numeric where possible.
- Emit missing/unexpected and duplicate/null-key findings as record-level rows; do not feed invalid groups into the full join. This guarantees no row is selected as “the first” duplicate and avoids Cartesian multiplication.
- Assign an explicit category sort rank and order every nullable sort key with `NULLS FIRST/LAST` consistently. DuckDB does not promise output order without `ORDER BY`.

The existing `RepeatedKeys` query is a useful starting point: it groups non-null keys, counts duplicate groups and rows, and produces an example, but compare must extend it to both sides, normalized keys, null groups, all source IDs, and no failure. [VERIFIED: src/backend/duckdb/combine.go:183-216]

### Pattern 5: Summary is metadata; findings are the step dataset

`Run` currently stores `StepDatasetIDs` and `StepMetrics`, while `domain.StepResult` exists but is not referenced by a run collection. [VERIFIED: src/backend/domain/run.go:26-35] [VERIFIED: src/backend/domain/run.go:103-130] `runWorkflow` appends every resulting dataset ID and metric, then creates one table artifact for the final dataset. [VERIFIED: src/backend/server/handlers_runs.go:157-205]

Do not put all findings into `Run`. Add a typed `CompareSummary` and attach it to a typed per-step compare result, preferably a `CompareResults`/`CompareResult` field on `Run` keyed by step ID (or a `CompareSummary` field on `StepMetrics` if the project wants one collection). The summary should include D-08's independent denominators and the final findings dataset ID/step ID. The result must be populated regardless of `include_matches`; counts should be computed from profile/match CTEs before output filtering. The findings snapshot remains `StepDatasetIDs`/the final artifact and is therefore composable by later filter/sort/select steps.

The plan must also decide how summaries behave if a later step transforms findings: retain the compare result under its step ID, while `Run.Metrics.RowsOut` continues to describe the final workflow output. This avoids conflating compare counts with generic step row counts.

## Validation and Integration Boundaries

### Structural validation

Add `OpCompare` to `domain.TransformOp`, `transform.ValidateOperation`, the catalog, and schema generation. `catalog.Steps` drives both catalog output and the generated JSON Schema; tests require every engine operation to be catalogued and every example to validate. [VERIFIED: src/backend/catalog/catalog_test.go:15-74] The catalog entry should describe `input`, keys, fields, ignore, reference steps, and match inclusion, but object-array shape alone is insufficient for cross-field semantics.

Update `catalog.Validate`/`checkStep` to:

- require a declared non-empty `params.input` and reject using the primary as the reference;
- validate key/field/ignore/reference-step object shapes, uniqueness, and mutually exclusive names;
- reject inline steps that reference another input, fixed dataset, nested compare, or unsupported cross-input operation;
- validate normalization enum values and non-negative numeric tolerance literals;
- validate that key columns are not also fields/ignored mappings after normalization;
- report unknown/missing mappings at step/field/key granularity.

These checks remain data-independent. Current `catalog.Validate` explicitly says column names are not checked against data and `workflow.Compile` only compiles generic transform specs. [VERIFIED: src/backend/catalog/validate.go:43-57] [VERIFIED: src/backend/workflow/plan.go:32-110]

### Data-aware validation after binding

After `prepareRunInputs` returns bound `domain.Dataset`s, compare validation can inspect `Dataset.Columns` (`Type` and `DBType`) on expected and prepared actual sides. [VERIFIED: src/backend/server/run_binding.go:100-134] [VERIFIED: src/backend/domain/dataset.go:34-58]

- Resolve automatic same-name fields and explicit renamed mappings against the post-`reference_steps` actual columns.
- Compare semantic types; allow integer→decimal widening, but reject text↔decimal and other incompatible pairs with field name plus both `ColumnType`/`DBType` values.
- Treat imported IDs as text even when values look numeric; the existing staged inference deliberately retains leading-zero identifiers as text. [VERIFIED: src/backend/duckdb/stage.go:90-115]
- Distinguish `DATE` from `TIMESTAMP`. A naive timestamp is one whose source type has no timezone declaration. Since the current coarse `ColumnTypeDate` collapses date/timestamp and DuckDB's `DBType` retains the raw type, the compare contract needs either a richer temporal metadata helper or an explicit field policy that declares the timezone before compiling the timestamp expression.
- Reject undeclared naive timestamps at validation, not after a comparison query has run. Offset-bearing timestamps are currently inferred to a DuckDB `TIMESTAMP` after conversion to UTC, so the planner must preserve/record whether the source was offset-aware if D-04 requires distinguishing it. [VERIFIED: src/backend/duckdb/stage.go:115-150]

Preview follows a similar route through `CompilePreview`, `previewReferences`, and `applyDatasetTransform`; it currently binds selected references and applies normal outer steps sequentially. [VERIFIED: src/backend/server/handlers_materialize.go:93-145] Compare preview must use the same typed compare compiler and reference-step path, not a UI implementation.

## Common Pitfalls

### Pitfall 1: Reusing `combineSQL` as the comparator

`combineSQL` only supports same-name keys, SQL equality, inner/left join behavior, generated right-column aliases, and reference duplicate rejection through `checkJoinReference`. [VERIFIED: src/backend/duckdb/combine.go:11-107] It cannot represent positional key mappings, duplicate findings on both sides, null-key groups, field unpivoting, or tolerance semantics. Build a dedicated compare relation.

### Pitfall 2: Letting duplicate keys enter the full join

A full join before profiling produces many-to-many Cartesian rows. Profile both sides, classify invalid groups, and join only unique non-null groups. D-15/D-16 require all source IDs in a single group finding, so a bounded list/JSON representation is preferable to repeated duplicate rows.

### Pitfall 3: Treating null and empty string as equal

DuckDB `IS NOT DISTINCT FROM` gives the needed null/null equality for values; it does not make null equal to `''`. Do not use `coalesce(value, '')` in comparison projections. Existing expression documentation says empty values are NULL and propagate, but compare's finding contract must preserve the distinction. [VERIFIED: src/backend/catalog/catalog.go:373-387]

### Pitfall 4: Converting every value to text

Text conversion loses decimal exactness, ID leading zeroes, date-vs-timestamp semantics, and tolerance arithmetic. Preserve typed projections and add display formatting separately. `StageRows` and typed projection already document exact DECIMAL inference and leading-zero preservation. [VERIFIED: src/backend/duckdb/stage.go:18-25] [VERIFIED: src/backend/duckdb/stage.go:90-115]

### Pitfall 5: Using scan `row_number()` as durable identity

Current join and dedup SQL use row numbers for local ordering. [VERIFIED: src/backend/duckdb/combine.go:30-42] [VERIFIED: src/backend/duckdb/transform.go:115-145] Those are not enough for persisted findings/replay. Add or preserve an identity column at snapshot creation and order findings by it only after its stability is established.

### Pitfall 6: Putting summary counts in `RowsOut`

`Run.Metrics.RowsOut` and `StepMetrics.RowsOut` are generic dataset row counts. They cannot represent matched records, tolerated fields, duplicate groups, null-key rows, and one-sided columns simultaneously. Use a dedicated typed `CompareSummary`.

### Pitfall 7: Binding compare only in headless or only in desktop

Desktop `/workflows/{id}/run` schedules `executeRunWithOptions`, while `RunHeadlessInputs` calls the same execution method synchronously. [VERIFIED: src/backend/server/handlers_runs.go:30-70] [VERIFIED: src/backend/server/headless.go:100-111] Do not calculate compare results in React or in a separate CLI path. Add parity tests at the final finding dataset/summary level.

### Pitfall 8: Applying reference steps to the primary by accident

The outer loop in `runWorkflow` mutates `current`; inline reference steps need a separate `currentReference` initialized from the named bound reference. Keep reference snapshots and cleanups scoped to the compare operation and never append them as primary step outputs.

### Pitfall 9: SQL identifier/value injection

Column names and recipe expressions are user-controlled. Continue using `quoteIdent`/`quoteLiteral`, and run expressions through `CheckSQLExpression`; do not concatenate raw key names or transform SQL. The expression compiler explicitly allow-lists nodes/functions and refuses subqueries, window functions, parameters, and nondeterministic functions. [VERIFIED: src/backend/duckdb/sqlexpr.go:31-58] [VERIFIED: src/backend/duckdb/sqlexpr.go:198-266]

## Don't Hand-Roll

| Problem | Don't build | Use instead | Why |
|---|---|---|---|
| Per-side expression transforms | A new compare expression language | Existing `CheckSQLExpression` and `TransformSQL`/`TransformRelation` | Existing parser/compiler is the security and deterministic-expression boundary. |
| Named input binding | A second compare-specific file loader | `prepareRunInputs`, `resolveInputs`, `RunHeadlessInputs` | Preserves desktop/CLI parity and input contract provenance. |
| Snapshot materialization | Go row collection for the full dataset | DuckDB relation → `sqlDataset`/Parquet snapshot | Existing path is bounded and spill-capable. |
| Duplicate detection | Go maps keyed by formatted values | DuckDB `GROUP BY` over typed normalized keys | Avoids memory blowups and preserves exact SQL types. |
| Decimal formatting/arithmetic | `float64` conversion | DuckDB DECIMAL and existing decimal display conventions | Exact decimals are a project invariant. |
| SQL expression security | String blacklist | Existing AST/allow-list `CheckSQLExpression` | Blacklists miss parser constructs; existing code parses the expression tree. |
| Findings ordering | Go map iteration or implicit scan order | Explicit SQL `ORDER BY` over category/key/field/source IDs | Required for replay and byte-identical parity. |

## Code Examples

### Existing named-reference resolution

```go
spec, err := resolveInputs(planned.Spec, references)
if err != nil { return nil, err }
next, err := s.applyDatasetTransform(ctx, current, spec, current.ProjectID, producedByRun)
```

This is the runner seam to preserve; compare should resolve its named input once, then prepare a separate reference relation. [VERIFIED: src/backend/server/handlers_runs.go:209-220]

### Existing transform compiler seam

```go
query, cleanup, err := s.duckDB.TransformRelation(ctx, input, spec, s.datasetResolver(ctx))
if err != nil { return nil, err }
defer cleanup()
return s.sqlDataset(ctx, &source, query, key, meta)
```

Reference-step execution should reuse this relation compiler or its underlying `TransformQuery` path while keeping all temporary cleanups alive until the compare output is snapshotted. [VERIFIED: src/backend/server/bounded_execution.go:101-119]

### Tolerance predicate skeleton

```sql
CASE
  WHEN expected_value IS NOT DISTINCT FROM actual_value THEN 'equal'
  WHEN expected_value IS NULL OR actual_value IS NULL THEN 'different'
  WHEN abs(actual_value - expected_value) <= greatest(
    COALESCE(absolute_tolerance, 0),
    COALESCE(relative_tolerance, 0)
      * greatest(abs(expected_value), abs(actual_value))
  ) THEN 'tolerated'
  ELSE 'different'
END
```

The planner must bind this only for compatible numeric fields and retain the effective tolerance in the finding row. The null branch prevents numeric NULL arithmetic from becoming an accidental match.

## State of the Art

| Old approach in repository | Phase 24 approach | Impact |
|---|---|---|
| `join` same-name SQL equality and one-sided duplicate check | Compare-specific positional mappings and two-sided duplicate profiling | Supports safe reconciliation without join multiplication. |
| Generic `TransformSpec.Params` only | Normalize compare params into typed `CompareSpec` | Makes validation and execution agree on policy. |
| `row_number() OVER ()` local ordering | Stable source identity carried through snapshots | Enables deterministic findings and future trace. |
| Generic `StepMetrics` row counts | Dedicated `CompareSummary` attached to compare step result | Preserves D-08 denominators without overloading row metrics. |
| Catalog structural validation only | Structural validation plus post-binding type/timezone validation | Enforces D-04/D-11 before SQL execution. |

## Assumptions Log

| # | Claim | Section | Risk if Wrong |
|---|---|---|---|
| A1 | A hidden source-row identity should be introduced at snapshot/canonicalization time rather than generated only inside compare. | Architecture Patterns | May require wider snapshot/cache changes than planned; without it replay/source trace identity is weak. |
| A2 | Findings may use stable display text for heterogeneous expected/actual values while retaining typed numeric delta/tolerance and type metadata. | SQL pipeline | The Phase 25 export schema may instead require typed/JSON unions. |
| A3 | `CompareSummary` should be a dedicated run/step field rather than extending the currently unused `domain.StepResult` only. | Summary | Persistence/API shape may prefer making `StepResult` first-class. |
| A4 | Naive timestamp metadata may need richer preservation than current coarse `ColumnTypeDate`/`DBType`. | Data-aware validation | Existing import metadata may be sufficient after a deeper implementation probe. |

## Open Questions (RESOLVED)

1. **What exact hidden row-ID column and derivation can be guaranteed at import for CSV, Parquet, and streamed formats?**
   - What we know: snapshots are immutable Parquet files, but current `Dataset` has no row-ID field and join uses local `row_number()`. [VERIFIED: src/backend/domain/dataset.go:5-32] [VERIFIED: src/backend/duckdb/combine.go:30-42]
   - What's unclear: whether import order is a documented stable source order for every importer.
   - Recommendation: make row-ID persistence a Wave 0 spike/test across CSV, Parquet, JSON/XLSX stream imports before locking the compare SQL.
   - **RESOLVED:** Persist a hidden side-neutral source identity in `src/backend/duckdb/stage.go`, derived from immutable snapshot identity plus source row ordinal before compare/reference steps; preserve it through projections and guard replay stability with CSV, Parquet, and streamed JSON/XLSX/SQLite fixtures in `src/backend/duckdb/stage_test.go` and compare tests (implemented in 24-02 task 2 and 24-03 task 1).
2. **How will a finding store heterogeneous expected/actual values?**
   - What we know: findings require both values and typed semantics; DuckDB columns have one physical type.
   - What's unclear: whether the product contract wants display text, JSON tagged values, or parallel typed columns.
   - Recommendation: choose a tagged representation in the typed domain contract and add golden tests before engine implementation.
   - **RESOLVED:** Use stable tagged display values with type metadata for heterogeneous expected/actual columns, while retaining typed numeric delta and effective tolerance columns; cover the representation with golden tests (implemented in 24-02 task 2).
3. **How are naive timestamps distinguished after import?**
   - What we know: staged inference recognizes plain and offset-bearing timestamp text, but maps both through a coarse date semantic. [VERIFIED: src/backend/duckdb/stage.go:115-150]
   - What's unclear: whether the original timezone-awareness is retained in `DBType`/metadata after snapshot capture.
   - Recommendation: inspect importer metadata and add a temporal provenance flag or require explicit compare field timezone policy whenever the source is timestamp-like.
   - **RESOLVED:** Produce temporal provenance during `src/backend/duckdb/stage.go` canonicalization, preserve it through `src/backend/domain/dataset.go` and `src/backend/server/run_binding.go`, and require an explicit timezone policy for naive timestamp fields before SQL execution; verify with CSV/Parquet/streamed JSON/XLSX/SQLite fixtures in `src/backend/duckdb/stage_test.go` (implemented in 24-03 task 1 and task 2).
4. **Should reference steps allow SQL steps?**
   - What we know: SQL steps are sandboxed to one input table and are deterministic only when their query is deterministic; `CheckSQLStep` accepts SELECT/WITH. [VERIFIED: src/backend/duckdb/sqlstep.go:72-119]
   - What's unclear: whether allowing SQL conflicts with the intended “existing step types” contract or resource guarantees.
   - Recommendation: allow only if the same sandbox/compiler can run it without another input and explicitly reject nondeterministic expressions; otherwise document a clear unsupported-step validation error.
   - **RESOLVED:** Allow SQL reference steps only through the existing single-input sandbox/compiler when deterministic; reject nondeterministic expressions, external datasets, and multi-input/DAG behavior with a validation error (implemented in 24-01 task 2 and task 3).

## Environment Availability

| Dependency | Required By | Available | Version | Fallback |
|---|---|---|---|---|
| Go | Backend implementation/tests | ✓ | go1.26.12 | — |
| Node/npm | UI lint/tests and parity-related project checks | ✓ | Node v24.24.0 / npm 11.21.3 | — |
| Rust | Full Tauri desktop build only | ✓ | rustc 1.95.0 | Backend/UI tests do not require a native desktop build. |
| DuckDB CLI | Not required; backend embeds DuckDB | ✗ | — | Use Go DuckDB store/tests. |
| staticcheck | Maintainer lint command | ✗ on PATH | — | Use repository `make lint`/configured CI environment or install through project tooling; do not add a runtime dependency. |

No external service is required. The missing DuckDB CLI is non-blocking because execution uses the embedded DuckDB driver already in the module. The missing standalone `staticcheck` is a verification-environment gap, not an implementation dependency.

## Validation Architecture

### Test Framework

| Property | Value |
|---|---|
| Framework | Go `testing` plus existing property/parity tests; UI Vitest for frontend checks |
| Config file | Go module defaults; UI workspace config under `src/ui` |
| Quick run command | `go test ./src/backend/catalog ./src/backend/workflow ./src/backend/duckdb ./src/backend/server -run 'Compare|Catalog|Plan|Parity' -count=1` |
| Full suite command | `go test ./... && npm test --workspace=src/ui` |

The project’s documented verification commands are `go build ./...`, `go vet ./...`, `go test ./...`, `npm run lint`, and `npm test`; `make test`/`make lint` are the broader repository wrappers. [VERIFIED: docs/guides/development.md:47-79] [VERIFIED: CONTRIBUTING.md:17-27]

### Phase Requirements → Test Map

| Req ID | Behavior | Test Type | Automated Command | File Exists? |
|---|---|---|---|---|
| CMP-01 | Compare current expected dataset with named actual input | integration | `go test ./src/backend/server -run TestCompareNamedReference -count=1` | ❌ Wave 0 |
| CMP-02 | Ordered reference-only steps change actual side and cannot access primary/another input | unit/integration | `go test ./src/backend/server ./src/backend/workflow -run TestCompareReferenceSteps -count=1` | ❌ Wave 0 |
| CMP-03 | Positional composite key mappings match differently named columns | DuckDB integration | `go test ./src/backend/duckdb -run TestCompareCompositeKeys -count=1` | ❌ Wave 0 |
| CMP-04 | Only declared trim/case/cast key normalization applies | unit/property | `go test ./src/backend/duckdb -run TestCompareKeyNormalization -count=1` | ❌ Wave 0 |
| CMP-05 | Renamed fields and per-side transforms/expressions compare canonical values | unit/integration | `go test ./src/backend/duckdb -run TestCompareFieldMappings -count=1` | ❌ Wave 0 |
| CMP-06 | Absolute/relative boundary values classify equal/tolerated/different | property/golden | `go test ./src/backend/duckdb -run TestCompareTolerance -count=1` | ❌ Wave 0 |
| CMP-07 | Every valid/invalid record is classified once; duplicates/nulls do not multiply | property/integration | `go test ./src/backend/duckdb -run TestCompareClassification -count=1` | ❌ Wave 0 |
| CMP-08 | Null/empty, exact decimal, text ID, date, timezone and incompatible type semantics | unit/validation | `go test ./src/backend/catalog ./src/backend/duckdb -run 'TestCompare(Type|Temporal|Value)' -count=1` | ❌ Wave 0 |
| CMP-09 | Desktop and CLI produce identical ordered findings and summaries | parity/golden | `go test ./src/backend/server -run TestCompareDesktopHeadlessParity -count=1` | ❌ Wave 0 |

Required adversarial fixtures: null/null and null/empty values; leading-zero IDs; exact DECIMAL boundaries; integer→decimal widening; text-vs-decimal rejection; date vs timestamp; naive timestamp with and without timezone declaration; duplicate groups on either side; null composite key components; missing/unexpected rows; three differing fields on one key; and repeated identical input snapshots.

### Sampling Rate

- **Per task commit:** relevant package `go test` command above.
- **Per wave merge:** `go test ./...` plus compare parity/property tests.
- **Phase gate:** `go build ./...`, `go vet ./...`, `go test ./...`, `npm run lint`, and `npm test` green before `/gsd:verify-work`.

### Wave 0 Gaps

- [ ] Add `src/backend/duckdb/compare_test.go` for SQL shape, typed values, duplicate/null profiles, tolerance boundaries, and deterministic ordering.
- [ ] Add `src/backend/catalog/compare_validate_test.go` for structural contract and error messages.
- [ ] Add `src/backend/workflow/compare_plan_test.go` for reference-input classification and bounded inline-step rejection.
- [ ] Add `src/backend/server/compare_test.go` for named-input execution, summary attachment, and findings output.
- [ ] Add `src/backend/server/compare_parity_test.go` for desktop/headless byte/result parity.
- [ ] Add a stable row-ID fixture/test across CSV and streamed imports before relying on IDs in findings.
- [ ] Add property tests asserting category disjointness, no duplicate-key join multiplication, and deterministic repeated output; follow existing `parity_properties_test.go` and `combine_properties_test.go` patterns. [VERIFIED: src/backend/duckdb/parity_properties_test.go] [VERIFIED: src/backend/duckdb/combine_properties_test.go]

## Security Domain

Security enforcement is enabled in `.planning/config.json` (`security_enforcement: true`, ASVS level 1). The compare step processes untrusted recipe field names, expressions, values, input paths, and output data.

### Applicable ASVS Categories

| ASVS Category | Applies | Standard Control |
|---|---|---|
| V2 Authentication | yes at API boundary | Reuse existing authenticated loopback server; no new endpoint bypass. |
| V3 Session Management | yes at API boundary | Reuse existing server/Tauri session and run authorization. |
| V4 Access Control | yes | Ensure findings/source dataset IDs are scoped to the requesting run/project; do not accept arbitrary snapshot paths. |
| V5 Input Validation | yes | Catalog structural checks, typed compare normalization, identifier quoting, and `CheckSQLExpression`. |
| V6 Cryptography | yes for fingerprints/IDs | Reuse existing SHA-256/cache/provenance helpers; do not invent a hash for security claims. |

### Known Threat Patterns for Go/DuckDB

| Pattern | STRIDE | Standard Mitigation |
|---|---|---|
| Raw recipe column names interpolated as identifiers | Injection/Tampering | Use `quoteIdent`; validate names against known columns before SQL. |
| Raw per-side expressions | Injection/Elevation | Reuse `CheckSQLExpression` allow-list; reject subqueries, file access, nondeterminism. [VERIFIED: src/backend/duckdb/sqlexpr.go:198-266] |
| Input path or snapshot path from recipe | Tampering/Information disclosure | Resolve named input through existing dataset binding; do not accept arbitrary compare paths. |
| Huge duplicate groups or pathological field lists | Denial of service | Bound inline plan depth/size, project only required columns, profile before join, and keep findings in DuckDB. |
| Raw values in logs/errors | Information disclosure | Keep finding values in snapshots/results; error messages should name policy/field, not dump whole rows. |

## Sources

### Primary (HIGH confidence)

- `src/backend/duckdb/combine.go` — current join SQL, key parsing, duplicate reference check, and `RepeatedKeys`.
- `src/backend/duckdb/transform.go`, `stage.go`, `expression_steps.go`, `sqlexpr.go` — typed transforms, staging inference, exact decimal behavior, and expression safety.
- `src/backend/server/run_binding.go`, `handlers_runs.go`, `bounded_execution.go`, `headless.go`, `handlers_materialize.go` — shared named-input binding, execution, preview, and snapshot publication.
- `src/backend/domain/step.go`, `workflow.go`, `run.go`, `dataset.go` — current operation, workflow, run, and dataset contracts.
- `src/backend/catalog/catalog.go`, `validate.go`, `schema.go`, `catalog_test.go` — catalog/schema/validation integration and test expectations.
- `.planning/phases/24-compare-contract-and-core-engine/24-CONTEXT.md`, `.planning/REQUIREMENTS.md`, `.planning/research/ARCHITECTURE.md`, `.planning/research/PITFALLS.md` — locked semantics and milestone constraints.

### Secondary (MEDIUM confidence)

- `docs/guides/development.md` and `CONTRIBUTING.md` — repository verification commands and development conventions.
- Existing `src/backend/server/multi_input_test.go` and `recipe_parity_test.go` — expected named-input and desktop/headless parity patterns.

### Tertiary (LOW confidence)

- None used for implementation claims. No external package or web dependency was required.

## Metadata

**Confidence breakdown:**
- Standard stack: HIGH — all recommendations reuse opened repository code and existing dependencies.
- Architecture: HIGH — named-input and ordered-step seams are directly verified in the runner.
- SQL semantics: MEDIUM/HIGH — the CTE shape is prescriptive design guidance; exact DuckDB list/JSON typing and heterogeneous finding representation need implementation tests.
- Row identity and timestamp provenance: MEDIUM — current code lacks the required durable metadata, so these are explicit design gaps rather than verified existing behavior.

**Research date:** 2026-12-16  
**Valid until:** 2027-01-15 for stable repository architecture; re-check before planning if the runner or snapshot schema changes.
