# Phase 24: Compare Contract and Core Engine - Pattern Map

**Mapped:** 2026-12-16
**Files analyzed:** 16 anticipated new/modified files
**Analogs found:** 16 / 16 (compare-specific behavior uses partial analogs)

## File Classification

| New/Modified File | Role | Data Flow | Closest Analog | Match Quality |
|---|---|---|---|---|
| `src/backend/domain/step.go` | domain contract | request-response / transform | `src/backend/domain/step.go` existing ops | exact extension |
| `src/backend/domain/run.go` | result contract | metadata / request-response | `src/backend/domain/run.go` `StepMetrics` | exact extension |
| `src/backend/domain/dataset.go` | model/lineage | file-I/O / snapshot | `src/backend/domain/dataset.go` | role-match |
| `src/backend/duckdb/compare.go` | compiler/service | transform / batch | `src/backend/duckdb/combine.go` | role-match, same two-input flow |
| `src/backend/duckdb/compare_test.go` | test | batch/integration | `src/backend/duckdb/combine_test.go` | exact test harness |
| `src/backend/duckdb/sqlexpr.go` | utility/compiler | transform | existing expression compiler | exact reuse |
| `src/backend/duckdb/snapshot.go` or staging path | storage/lineage | file-I/O | `src/backend/duckdb/transform.go` snapshot SQL | role-match |
| `src/backend/catalog/catalog.go` | config/catalog | request-response | existing `OpJoin`/`OpAggregate` entries | exact extension |
| `src/backend/catalog/validate.go` | validator | request-response | `checkStep`, join/union validation | exact extension |
| `src/backend/catalog/compare_validate_test.go` | test | request-response | `src/backend/catalog/catalog_test.go` | exact test harness |
| `src/backend/workflow/plan.go` | planner | request-response | `ReferencedInputs`, join/union compile checks | exact extension |
| `src/backend/workflow/compare_plan_test.go` | test | request-response | `src/backend/workflow/plan_test.go` | exact test harness |
| `src/backend/server/run_binding.go` | binding/service | request-response / file-I/O | `prepareRunInputs`, `resolveInputs` | exact extension |
| `src/backend/server/bounded_execution.go` | runner/service | transform / file-I/O | `applyDatasetTransform`, `sqlDataset` | exact extension |
| `src/backend/server/handlers_materialize.go` | preview/controller | request-response | `materialize` and `previewReferences` | role-match |
| `src/backend/server/compare_test.go`, `compare_parity_test.go` | integration/parity tests | request-response / file-I/O | `multi_input_test.go`, `recipe_parity_test.go` | exact test harness |

## Pattern Assignments

### `src/backend/domain/step.go` (domain contract, transform)

**Analog:** `src/backend/domain/step.go` lines 23-85.

Add `OpCompare` beside the other row-level/combine operations. The existing contract deliberately keeps operation-specific data generic:

```go
type TransformSpec struct {
    Column string `json:"column"`
    Columns []string `json:"columns,omitempty"`
    Op TransformOp `json:"op"`
    Params map[string]interface{} `json:"params,omitempty"`
    OutputColumn string `json:"outputColumn,omitempty"`
    BoundReferenceID string `json:"-"`
}
```

Preserve this wire shape for recipe compatibility, then normalize compare params into a typed internal spec in the catalog/duckdb layer. Do not add a second workflow type or DAG model.

### `src/backend/domain/run.go` (result contract, metadata)

**Analog:** `src/backend/domain/run.go` lines 27-33 and 103-130.

Current runs retain one immutable dataset per step and generic metrics:

```go
StepDatasetIDs []string `json:"stepDatasetIds,omitempty"`
StepMetrics []StepMetrics `json:"stepMetrics,omitempty"`
...
type StepMetrics struct {
    StepID string `json:"stepId"`
    Name string `json:"name"`
    Op string `json:"op"`
    RowsIn int64 `json:"rowsIn"`
    RowsOut int64 `json:"rowsOut"`
    NewNulls map[string]int64 `json:"newNulls,omitempty"`
}
```

Add a typed compare summary keyed by step ID (or an explicit compare result collection) rather than overloading `RowsOut`. Keep findings in `StepDatasetIDs`; summary denominators must be calculated independently of `include_matches`.

### `src/backend/domain/dataset.go` (model/lineage, snapshot)

**Analog:** `src/backend/domain/dataset.go` lines 5-32.

Datasets are immutable Parquet-backed snapshots with provenance:

```go
type Dataset struct {
    ID string `json:"id"`
    Columns []Column `json:"columns"`
    RowCount int64 `json:"rowCount"`
    SourceID string `json:"sourceId,omitempty"`
    SnapshotPath string `json:"snapshotPath,omitempty"`
    Meta map[string]string `json:"meta,omitempty"`
}
```

If stable source row identity is added to the model/import path, preserve snapshot immutability and provenance. Prefer a hidden persisted source ordinal/ID carried through projections over a compare-only `row_number()`.

### `src/backend/duckdb/compare.go` (compiler/service, batch transform)

**Analog:** `src/backend/duckdb/combine.go` lines 11-107 and 176-216; `src/backend/duckdb/sqlstep.go` lines 33-70.

`combineSQL` demonstrates the two-input compiler style: quote identifiers, resolve snapshot sources, validate keys, then return SQL plus cleanup. Its key validation/error style is concrete:

```go
if len(keys) == 0 {
    return "", fmt.Errorf("join: params.on needs at least one key column")
}
if !has(left.Columns, k) || !has(right.Columns, k) {
    return "", fmt.Errorf("join: key column %q must exist in both datasets", k)
}
```

Do not reuse `combineSQL` semantics. Build a dedicated CTE compiler with:

- expected/current and prepared actual/reference relations;
- explicit positional key mappings and declared normalization only;
- profile CTEs on both sides before matching, including null keys and `list(row_id ORDER BY row_id)`;
- valid unique non-null rows in a `FULL OUTER JOIN`;
- `IS NOT DISTINCT FROM` for value null/null equality;
- one union branch per compared field for heterogeneous output values;
- explicit category rank and deterministic `ORDER BY category, key, field, expected_row_id, actual_row_id`.

Use the existing duplicate query only as a starting point; it currently groups non-null keys and returns aggregate counts/example, not findings:

```go
query := "SELECT count(*), coalesce(sum(n), 0), coalesce(min(example), '') FROM (SELECT count(*) AS n, ... GROUP BY ... HAVING count(*) > 1)"
err = s.db.QueryRowContext(ctx, query).Scan(&repeated, &rows, &example)
```

The compare implementation must never feed duplicate/null groups into the join and must emit one group finding per side.

### `src/backend/duckdb/sqlexpr.go` (compiler utility, transform)

**Analog:** `src/backend/duckdb/sqlexpr.go` lines 1-30 and the allow-list implementation around lines 198-266.

Reuse the typed SQL-expression security boundary for field transforms. The project explicitly parses expressions and allow-lists nodes/functions; never concatenate recipe expressions directly. Existing allowed types include `VARCHAR`, `BIGINT`, `INTEGER`, `DOUBLE`, `DECIMAL`, `BOOLEAN`, `DATE`, and `TIMESTAMP`. Per-side compare transforms should use this path rather than a new mini-language.

### Inline reference preparation (`duckdb/sqlstep.go`, `duckdb/transform.go`)

**Analogs:** `src/backend/duckdb/sqlstep.go` lines 33-70 and `src/backend/duckdb/transform.go` lines 75-119.

The relation compiler returns a query and cleanup, and ordinary transforms compile against one source snapshot:

```go
query, cleanup, err := s.duckDB.TransformRelation(ctx, input, spec, s.datasetResolver(ctx))
if err != nil { return nil, err }
defer cleanup()
return s.sqlDataset(ctx, &source, query, key, meta)
```

Compile `reference_steps` as a bounded ordered list over a separate `currentReference`, reusing `TransformRelation`/`TransformQuery`. Reject nested compare, `params.input`, fixed external datasets, and other multi-input operations inside the list. Keep all temporary relation cleanups alive until the final findings snapshot is published; do not append temporary reference datasets to outer `StepDatasetIDs`.

### `src/backend/catalog/catalog.go` (catalog/config, request-response)

**Analog:** `src/backend/catalog/catalog.go` lines 27-55 and the `OpJoin` entry around lines 280-310.

Catalog entries are the machine-readable contract and must include summary/category/example:

```go
type Step struct {
    Op domain.TransformOp `json:"op"`
    Category string `json:"category"`
    Summary string `json:"summary"`
    Target string `json:"target"`
    Params []Param `json:"params,omitempty"`
    Example map[string]any `json:"example"`
    Notes []string `json:"notes,omitempty"`
}
```

Follow the join catalog's named-input convention, but document compare's `input`, keys, fields, ignore, reference steps, include-matches, tolerance, and finding semantics. The example should be a complete valid step and should exercise the flagship renamed-key/field mapping if practical.

### `src/backend/catalog/validate.go` (validator, request-response)

**Analog:** `src/backend/catalog/validate.go` lines 22-57, 114-220, plus `checkParam` below.

Validation reports per-step issues and is data-independent:

```go
fail := func(field, format string, args ...any) {
    report.Errors = append(report.Errors, Issue{Step: n, StepID: step.ID, Field: field,
        Message: fmt.Sprintf(format, args...)})
}
```

Extend `checkStep` for compare-specific structural checks: required declared reference input; nonempty unique positional keys; mapping/ignore collisions; normalization enum and tolerance validation; reference-step shape and no-DAG restrictions. Keep actual-column/type/timezone checks after binding, since current validation explicitly does not read data. Match existing join behavior for named input errors:

```go
case "join", "union":
    input, _ := params["input"].(string)
    if input == "" && dataset == "" { fail("params.input", "set params.input ...") }
    if input != "" && !inputs[input] { fail("params.input", "input %q is not declared ...", input) }
```

### `src/backend/catalog/compare_validate_test.go` (validator test)

**Analog:** `src/backend/catalog/catalog_test.go` lines 15-74.

Retain the catalog/engine parity test mechanism: it parses `domain/step.go`, requires every operation to have a catalog entry, and validates every catalog example. Add table-driven invalid compare recipes for missing input, malformed mappings, conflicting keys/fields/ignore, negative tolerance, nested/multi-input reference steps, and bad normalization. Use `Validate` and assert field-specific messages.

### `src/backend/workflow/plan.go` (planner, request-response)

**Analog:** `src/backend/workflow/plan.go` lines 32-110 and 112-161.

Compilation unmarshals configs into `TransformSpec`, validates operations, and classifies named references before execution. Update both the operation-specific dataset/input requirement and `referenceInputs`; otherwise compare's named reference can be mistaken for a second primary:

```go
if spec.Op == domain.OpJoin || spec.Op == domain.OpUnion {
    dataset, _ := spec.Params["dataset"].(string)
    input, _ := spec.Params["input"].(string)
    if dataset == "" && input == "" { return nil, fmt.Errorf(...) }
}
```

For compare, require `params.input`, but do not compile inline `reference_steps` as a second workflow. Normalize/validate the bounded list separately while preserving the outer ordered plan.

### `src/backend/workflow/compare_plan_test.go` (planner test)

**Analog:** `src/backend/workflow/plan_test.go` lines 40-78.

Follow the existing join tests: verify compare requires a reference, accepts a declared named input, classifies it via `ReferencedInputs`, preserves one primary input, and rejects invalid inline operations that would create a DAG or access another input.

### `src/backend/server/run_binding.go` (binding/service, request-response)

**Analog:** `src/backend/server/run_binding.go` lines 80-207.

Reuse the shared binding path. `prepareRunInputs` binds primary and all references and records reference provenance; `resolveInputs` replaces a named input with its bound dataset ID:

```go
params := make(map[string]any, len(spec.Params))
for k, v := range spec.Params { params[k] = v }
delete(params, "input")
params["dataset"] = dataset.ID
spec.Params = params
return spec, nil
```

Compare should resolve its named reference once, then use a separate reference preparation path. Include normalized compare spec and inline steps in the cache identity. Preserve `Run.ReferenceInputs` behavior and input scoping; never accept an arbitrary path from compare params.

### `src/backend/server/bounded_execution.go` (runner/service, file-I/O transform)

**Analog:** `src/backend/server/bounded_execution.go` lines 87-119 and 130-176.

All transforms publish immutable snapshots through `sqlDataset`; this is the composability seam required by D-06:

```go
query, cleanup, err := s.duckDB.TransformRelation(ctx, input, spec, s.datasetResolver(ctx))
if err != nil { return nil, err }
defer cleanup()
return s.sqlDataset(ctx, &source, query, key, meta)
```

Add compare handling here or in a dedicated server helper, but keep findings as the returned dataset so later filter/sort/select steps consume them. Attach a typed compare summary to the run/step result while retaining generic `StepMetrics` for row counts. Do not materialize findings or duplicate groups into Go.

### `src/backend/server/handlers_materialize.go` (preview/controller, request-response)

**Analog:** `src/backend/server/handlers_materialize.go` lines 95-145.

Preview compiles a prefix, binds the primary/references, resolves each step, and calls the same `applyDatasetTransform`. Compare preview must invoke the same compare compiler and bounded reference-step path rather than calculate findings in the UI. Keep selected reference binding/error wording consistent with `previewReferences`.

### `src/backend/server/compare_test.go` (integration) and `compare_parity_test.go` (parity)

**Analogs:** `src/backend/server/multi_input_test.go` lines 12-125 and `src/backend/server/recipe_parity_test.go` lines 14-100.

Use lifecycle-server helpers, imported CSV fixtures, named input maps, and artifact dataset reads. The multi-input test establishes the expected binding/provenance pattern and verifies missing/reviewed references. The parity test runs the same recipe through desktop HTTP and `RunHeadlessInputs`, then compares exported bytes and drift/history. Compare tests should additionally assert deterministic findings ordering, stable expected/actual row IDs, summary counts, and that `include_matches` changes rows but not summary counts.

### `src/backend/duckdb/compare_test.go` (DuckDB integration/property)

**Analogs:** `src/backend/duckdb/combine_test.go` lines 10-110 and `src/backend/duckdb/parity_properties_test.go` lines 16-100.

Build snapshots with the existing `snapshotOf` helper, call `TransformRelation`, materialize a view, and inspect rows. Cover composite positional keys, null/duplicate groups, one finding per differing field, tolerance boundaries, typed null/date/decimal/ID behavior, and repeated execution ordering. Add generated/property checks for category disjointness and no many-to-many multiplication, following the seed/replay conventions used by parity properties.

## Shared Patterns

### Immutable snapshot pipeline
**Sources:** `src/backend/server/bounded_execution.go:87-119`, `src/backend/domain/dataset.go:5-32`

DuckDB owns large intermediate execution; every step publishes a fresh Parquet snapshot. Compare findings must be a normal intermediate dataset, not an in-memory result or special terminal artifact.

### Named input binding and provenance
**Sources:** `src/backend/server/run_binding.go:80-207`, `src/backend/server/multi_input_test.go:12-125`

Resolve declared inputs through `prepareRunInputs`; record `Run.ReferenceInputs`; use bound dataset IDs in execution/cache keys. Do not introduce compare-specific file loading.

### Typed expression safety
**Sources:** `src/backend/duckdb/sqlexpr.go:1-30`, `src/backend/duckdb/transform.go:75-119`

Quote identifiers/literals and pass transforms through the existing allow-listed expression compiler. Preserve DECIMAL, text IDs, DATE/TIMESTAMP semantics, and use `IS NOT DISTINCT FROM` for values.

### Catalog-validation-plan parity
**Sources:** `src/backend/catalog/catalog.go:27-55`, `src/backend/catalog/validate.go:22-57`, `src/backend/catalog/catalog_test.go:15-74`, `src/backend/workflow/plan.go:32-110`

An engine operation needs a domain constant, catalog entry/example, structural validation, planner support, and tests proving all four agree. Data-aware type validation belongs after input binding.

### Deterministic output
**Sources:** `src/backend/duckdb/combine.go:23-107`, `src/backend/duckdb/transform.go:115-145`

Existing SQL explicitly orders outputs when order is part of the contract. Compare must make category/key/field/source-ID order explicit; never rely on scan order or Go map iteration.

## No Exact Analog Found

| File/Concern | Closest partial analog | Gap |
|---|---|---|
| Compare-specific finding contract and SQL unpivot | `src/backend/duckdb/combine.go` | No existing field-level findings, tolerance formula, or two-sided duplicate findings. Use research CTE design and lock schema in tests. |
| Durable source row IDs | `src/backend/domain/dataset.go` and `row_number()` in `combine.go` | Current row numbers are local ordering only; planner must verify/import a stable identity before relying on it. |
| Compare summary persistence | `src/backend/domain/run.go` `StepMetrics` | Existing metrics only describe rows in/out; add a dedicated typed summary rather than overload generic metrics. |
| Naive timestamp provenance | `src/backend/domain.Column` (`Type`/`DBType`) | Existing metadata may collapse temporal distinctions; inspect importer metadata and add explicit validation/provenance if needed. |

## Metadata

**Analog search scope:** `src/backend/domain`, `src/backend/duckdb`, `src/backend/catalog`, `src/backend/workflow`, `src/backend/server`; tracked source verified with `git ls-files`.
**Files scanned:** 20 tracked analog files.
**Pattern extraction date:** 2026-12-16
