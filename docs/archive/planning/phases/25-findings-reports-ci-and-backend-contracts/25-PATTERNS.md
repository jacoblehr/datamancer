# Phase 25: Findings, Reports, CI, and Backend Contracts - Pattern Map

**Mapped:** 2026-12-17  
**Files analyzed:** 17 likely new/modified files  
**Analogs found:** 17 / 17 (role/data-flow matches; no exact findings feature exists)

## File Classification

| New/Modified File | Role | Data Flow | Closest Analog | Match Quality |
|---|---|---|---|---|
| `src/backend/domain/run.go` | model/contract | persisted metadata | `src/backend/domain/run.go` | exact extension |
| `src/backend/duckdb/compare.go` | query/compiler | transform + aggregate | `src/backend/duckdb/compare.go` | exact |
| `src/backend/duckdb/findings_query.go` | query service | filtered/paginated read | `src/backend/duckdb/grid_query.go` | role/data-flow match |
| `src/backend/exporter/findings.go` | exporter | streaming transform | `src/backend/exporter/stream_rows.go` | role/data-flow match |
| `src/backend/report/compare.go` (or `report.go`) | renderer | bounded transform | `src/backend/report/report.go` | role/data-flow match |
| `src/backend/server/bounded_execution.go` | execution service | request/response pipeline | `src/backend/server/bounded_execution.go` | exact |
| `src/backend/server/handlers_runs.go` | controller/orchestrator | request/response + persistence | `src/backend/server/handlers_runs.go` | exact |
| `src/backend/server/handlers_findings.go` | controller | scoped query/export | `src/backend/server/handlers_datasets.go` | role/data-flow match |
| `src/backend/server/handlers_report.go` | controller/assembly | report read/transform | `src/backend/server/handlers_report.go` | exact |
| `src/backend/server/export_snapshot.go` | exporter/controller | file streaming | `src/backend/server/export_snapshot.go` | exact |
| `src/backend/server/maintenance.go` | retention service | batch/GC | `src/backend/server/maintenance.go` | exact |
| `src/backend/server/handlers.go` | route/config | request-response | `src/backend/server/handlers.go` | exact |
| `src/backend/server/headless.go` | runner/CLI contract | request-response | `src/backend/server/headless.go` | exact |
| `src/backend/main.go` | CLI/controller | request-response/exit status | `src/backend/main.go` | exact |
| `src/backend/store/store.go` | persistence service | CRUD metadata | `src/backend/store/store.go` | exact |
| `src/backend/duckdb/findings_query_test.go` | test | query integration | `src/backend/duckdb/grid_query_test.go` | role match |
| `src/backend/server/findings_test.go` | test | HTTP/integration | `src/backend/server/compare_test.go` and `handlers_test.go` | role match |

All named analogs are tracked source files (`git ls-files` verified); no `.gsd` mirror paths are used.

## Pattern Assignments

### `src/backend/domain/run.go` (model, persisted metadata)

**Analog:** `src/backend/domain/run.go` (lines 6-39, 128-159)

The existing persisted contract keeps large row data outside SQLite and stores bounded references/summary metadata in `Run`. `Run.StepDatasetIDs`, `CompareSummaries map[string]CompareSummary`, `CheckFailure`, lifecycle status, and provenance are JSON-tagged fields. `CompareSummary` already contains `StepID`, `FindingsDataset`, category counts, field count, and one-sided columns. Extend this contract or add a per-step artifact map without embedding findings rows; preserve backward-compatible `omitempty` fields and key by outer step ID.

```go
// domain/run.go:27-36
StepDatasetIDs  []string `json:"stepDatasetIds,omitempty"`
StepMetrics     []StepMetrics `json:"stepMetrics,omitempty"`
CompareSummaries map[string]CompareSummary `json:"compareSummaries,omitempty"`
CheckFailure    *RunCheckFailure `json:"checkFailure,omitempty"`

// domain/run.go:128-145
 type CompareSummary struct {
     StepID          string `json:"stepId"`
     FindingsDataset string `json:"findingsDataset,omitempty"`
     Matched         int64  `json:"matched"`
     Discrepant      int64  `json:"discrepant"`
     Missing         int64  `json:"missing"`
     Unexpected      int64  `json:"unexpected"`
     Tolerated       int64  `json:"tolerated"`
 }
```

### `src/backend/duckdb/compare.go` (query/compiler, transform + aggregate)

**Analog:** `src/backend/duckdb/compare.go` (lines 14-105, 135-304)

Keep summary calculation over an unfiltered relation: `CompareSummary` clones params and forces `include_matches=true` (lines 17-25), groups category counts (lines 34-64), computes key statistics independently, and sorts one-sided columns. The relation compiler builds typed/tagged values, source row IDs, and a fixed union schema. Add expected/actual raw key projections while retaining normalized key aliases, field granularity, row IDs, and canonical order.

```go
// compare.go:17-25
querySpec := spec
if querySpec.Params == nil { querySpec.Params = map[string]any{} } else {
    querySpec.Params = mapsClone(querySpec.Params)
}
querySpec.Params["include_matches"] = true
```

```go
// compare.go:295-304
columnNames := []string{"category", "field_result"}
for _, k := range keys { columnNames = append(columnNames, quoteIdent(k.expected)) }
columnNames = append(columnNames, "field", "expected", "actual", "expected_type", "actual_type",
    "delta", "tolerance", "reason", "row_count", "expected_row_ids", "actual_row_ids")
return "... ORDER BY category, " + strings.Join(orderKeys, ", ") + ", field, expected_row_ids, actual_row_ids", nil
```

### `src/backend/duckdb/findings_query.go` (query service, filtered/paginated read)

**Analog:** `src/backend/duckdb/grid_query.go` (lines 28-90, 191+)

Use a typed query DTO, validated/allowlisted identifiers, bound values, bounded page size, total count, and deterministic order. `QueryGridPage` plans first, uses parameterized SQL, orders before `LIMIT/OFFSET`, then applies a materialization byte budget. Findings queries must resolve the snapshot from the run/step contract, require all normalized key components for exact composite-key filtering, and order by the persisted compare tuple plus a tie-breaker.

```go
// grid_query.go:29-35
 type GridQuery struct {
     Search string `json:"search,omitempty"`
     Filters []GridFilter `json:"filters,omitempty"`
     SortCol string `json:"sortColumn,omitempty"`
     SortDir string `json:"sortDirection,omitempty"`
     Offset int `json:"offset"`
     Limit int `json:"limit"`
 }

// grid_query.go:84-89
rank := "SELECT " + quoteIdent(plan.rowColumn) + " FROM " + source +
    " ORDER BY " + plan.order + " LIMIT ? OFFSET ?"
```

Copy `quoteIdent`, parameter binding, and page-size/value-budget conventions; do not concatenate category, field, or key values into SQL.

### `src/backend/exporter/findings.go` (exporter, streaming transform)

**Analog:** `src/backend/exporter/stream_rows.go` (lines 27-114, 137-195)

Use row-at-a-time streaming and fixed public column order. Existing `StreamRows` obtains columns/types, scans one row, normalizes decimals, JSON arrays/objects, and times, checks cancellation, then flushes the sink. Findings exports need a findings-specific projection/formatter for canonical CSV and JSON bytes; exclude run IDs/timestamps and never apply the HTML sample limit.

```go
// stream_rows.go:140-166
columns, err := rows.Columns()
columnTypes, err := rows.ColumnTypes()
// choose sink by format, then defer sink.close()
```

```go
// stream_rows.go:168-195
for rows.Next() {
    if err := ctx.Err(); err != nil { return err }
    values := make([]any, len(columns))
    pointers := make([]any, len(values))
    for i := range values { pointers[i] = &values[i] }
    if err := rows.Scan(pointers...); err != nil { return err }
    // canonical findings conversion, then sink.write(...)
}
if err := rows.Err(); err != nil { return err }
return sink.finish()
```

### `src/backend/report/report.go` / `src/backend/report/compare.go` (renderer, bounded transform)

**Analog:** `src/backend/report/report.go` (lines 7-17, 27-113, 113-131)

Retain `html/template`, inline CSS, no scripts/external resources, and `Write(io.Writer, Data) error`. Extend `Data` with compare summaries, policy, fingerprints, and bounded category samples. Prepare deterministic sample rows before template execution; allocate budget to every nonempty discrepancy category and show shown/omitted counts. Template escaping is automatic.

```go
// report.go:27-33
 type Data struct {
     Workflow string
     Run *domain.Run
     Inputs []Input
     Output string
     Columns []domain.Column
 }

// report.go:50-55
var page = template.Must(template.New("report").Funcs(template.FuncMap{
    "num": func(n int64) string { return groupThousands(n) },
    "time": func(t time.Time) string { return t.Format("2006-01-02 15:04:05 MST") },
}).Parse(...))
```

The existing report ranges maps through `slices.Sorted(maps.Keys(...))` before rendering (lines 113-131); use the same explicit sorting for category/sample determinism.

### `src/backend/server/bounded_execution.go` (execution service, pipeline)

**Analog:** `src/backend/server/bounded_execution.go` (lines 154-218)

`applyCompare` resolves the reference dataset, applies bounded reference steps, compiles `CompareRelation`, computes `CompareSummary`, stores summary JSON in metadata, and calls `sqlDataset`. The phase must preserve this seam but publish the immutable findings snapshot and attach its per-step reference before any downstream transform or gate evaluation. Do not make final pipeline output authoritative.

```go
// bounded_execution.go:202-218
query, err := s.duckDB.CompareRelation(expected, current, spec)
summary, err := s.duckDB.CompareSummary(ctx, expected, current, spec, "", "")
encoded, err := json.Marshal(summary)
if meta == nil { meta = map[string]string{} }
meta["compareSummary"] = string(encoded)
return s.sqlDataset(ctx, expected, query, key, meta)
```

### `src/backend/server/handlers_runs.go` (orchestrator, persistence + gate)

**Analog:** `src/backend/server/handlers_runs.go` (lines 126-218, 221-241, 350-376)

`runWorkflow` appends each step dataset, computes metrics, then extracts `compareSummary` from `next.Meta` and stores it in `run.CompareSummaries` (lines 169-190). `runStep` wraps step errors and currently turns assert/join `duckdb.CheckError` into `RunCheckFailure` (lines 221-241). `executeRunWithOptions` persists failed runs through `failRun` (lines 350-376). Move compare artifact publication/summary attachment ahead of `fail_on`, evaluate authoritative summary, and ensure failure persistence retains references before returning exit-code-3 error.

```go
// handlers_runs.go:169-190
if planned.Spec.Op == domain.OpCompare {
    if raw := next.Meta["compareSummary"]; raw != "" {
        var summary domain.CompareSummary
        if err := json.Unmarshal([]byte(raw), &summary); err != nil { return err }
        summary.StepID, summary.FindingsDataset = planned.Step.ID, next.ID
        if run.CompareSummaries == nil { run.CompareSummaries = map[string]domain.CompareSummary{} }
        run.CompareSummaries[planned.Step.ID] = summary
    }
}
```

### `src/backend/server/handlers_findings.go` (controller, scoped query/export)

**Analog:** `src/backend/server/handlers_datasets.go` (lines 62-119, 184-222)

Implement the same handler shape: parse/bound query inputs, resolve metadata, reject missing snapshots, enforce materialization limits, call DuckDB, map errors, and `writeJSON`. Scope lookup through `run.CompareSummaries[stepID]`, not arbitrary client dataset IDs, and check run/step ownership before reading.

```go
// handlers_datasets.go:65-85
q := r.URL.Query()
offset, _ := strconv.Atoi(q.Get("offset"))
limit, _ := strconv.Atoi(q.Get("limit"))
if offset < 0 { offset = 0 }
if limit <= 0 || limit > 1000 { limit = 100 }
rows, total, err := s.getDatasetPage(r.Context(), id, offset, limit)
if err != nil { s.datasetError(w, err); return }
writeJSON(w, http.StatusOK, rowsResponse{Rows: rows, Total: total, Offset: offset, Limit: limit})
```

For findings, replace generic offset query with validated category/field/full-key filters and canonical ordering; reuse `readBody`, `writeError`, `queryError`, and the 16 MiB page budget.

### `src/backend/server/handlers_report.go` (controller/assembly, report read)

**Analog:** `src/backend/server/handlers_report.go` (lines 17-73)

Keep `RunReport` as the assembly boundary: resolve workflow name, source names, mappings, output columns, and pass a `report.Data` value to `report.Write`. Add compare metadata and bounded samples there, then preserve the existing explicit `outputPath` report endpoint and lookup/error conventions.

```go
// handlers_report.go:24-32
source := func(ref string) string { ... }
data := report.Data{Workflow: name, Run: run, Output: output}
```

### `src/backend/server/export_snapshot.go` (export controller, file streaming)

**Analog:** `src/backend/server/export_snapshot.go` (lines 19-81, 110-126)

Preserve snapshot read locking, metadata lookup, temporary-file rendering, cancellation checks, and atomic publish. Findings CSV/JSON should use a parallel saved-artifact path rather than final output dataset, but copy this lifecycle.

```go
// export_snapshot.go:19-23
s.snapshotWork.RLock()
defer s.snapshotWork.RUnlock()
meta, err := s.bindingDataset(ctx, id)
```

```go
// export_snapshot.go:118-126
rows, err := s.duckDB.QuerySnapshot(ctx, snapshotPath)
if err != nil { file.Close(); return err }
err = errors.Join(exporter.StreamRows(ctx, rows, format, file), rows.Close())
return errors.Join(err, file.Close())
```

### `src/backend/server/maintenance.go` (retention service, batch/GC)

**Analog:** `src/backend/server/maintenance.go` (lines 68-108)

Add authoritative findings dataset IDs to the same explicit roots as input, provenance, check-failure, artifacts, and retained step intermediates. Keep failed runs included and delete empty IDs.

```go
// maintenance.go:73-105
func retainedDatasets(workflows []*domain.Workflow, runs []*domain.Run, keepRecent int) map[string]bool {
    keep := map[string]bool{}
    ...
    if run.CheckFailure != nil { keep[run.CheckFailure.SnapshotID] = true }
    for _, artifact := range run.Artifacts { ... keep[id] = true }
    if keepRecent < 0 || perWorkflow[run.WorkflowID] < keepRecent {
        for _, id := range run.StepDatasetIDs { keep[id] = true }
    }
    return keep
}
```

### `src/backend/server/handlers.go` (route/config, request-response)

**Analog:** `src/backend/server/handlers.go` (lines 5-82)

Register findings routes adjacent to run routes, following Go `ServeMux` method/path patterns. Prefer run/step-scoped paths and separate export/report endpoints; do not expose arbitrary dataset IDs as the public findings contract.

```go
// handlers.go:68-76
s.mux.HandleFunc("GET /runs/{id}", s.handleGetRun)
s.mux.HandleFunc("POST /runs/{id}/report", s.handleRunReport)
s.mux.HandleFunc("POST /runs/{id}/replay", s.handleReplayRun)
```

### `src/backend/store/store.go` (persistence service, CRUD metadata)

**Analog:** `src/backend/store/store.go` (lines 435-475, 485-504)

No schema migration is needed for JSON-compatible run metadata. Preserve `SaveRun` upsert behavior and `GetRun` JSON decode; use the existing stable run-history cursor conventions for any history additions.

```go
// store.go:435-458
 data, err := json.Marshal(run)
 _, err = s.db.Exec(`INSERT INTO runs ... ON CONFLICT(id) DO UPDATE SET
     status=excluded.status, data=excluded.data, finished_at=excluded.finished_at`, ...)
```

## Shared Patterns

### Immutable Parquet + bounded SQLite references

Store finding rows in the existing immutable dataset snapshot mechanism; store only dataset IDs, summaries, policy outcome, and fingerprints in `domain.Run`. This keeps queries/exports streamable and makes replay/history addressable.

### Determinism

Use explicit fixed column projections, sorted nested IDs/categories, canonical SQL ordering, stable JSON field/array serialization, and omit volatile run IDs/timestamps from export bytes. Existing compare order is `category`, normalized keys, `field`, expected IDs, actual IDs (`compare.go:300-304`).

### Validation and resource bounds

Reuse `quoteIdent`/allowlists and bound SQL values. Cap page limits (dataset handlers default 100 and reject over 1000), enforce `maxGoValueBytes`, bound HTML sample rows, and check context cancellation in streaming loops.

### Error and lifecycle handling

Use `duckdb.CheckError` for data-quality gate semantics, `executeRunWithOptions`/`failRun` for persisted failure lifecycle, `writeLookupError`/`queryError`/`writeError` for HTTP responses, and `runExitCode` for CLI mapping. Gate summaries must not log expected/actual cell values.

### HTML safety

Use `html/template` rather than concatenated HTML. Existing report templates are self-contained inline CSS and automatically escape interpolated values.

## No Exact Analog Found

| File/feature | Why no exact analog |
|---|---|
| Findings-specific query/export handlers | Existing APIs query arbitrary datasets, but no run + compare-step scoped evidence contract exists. Use dataset handlers and grid query as the structural analog. |
| `fail_on` compare gate | Existing check failures cover assert/join and are persisted after errors; compare requires publish-before-gate and multi-step/category reporting. Use `CheckError`, `runWorkflow`, and CLI exit mapping. |
| Deterministic findings JSON/CSV projection | Generic `StreamRows` streams rows, but does not define the new findings public schema or volatile-metadata exclusion. |
| Bounded compare HTML sampling | Existing report is self-contained but has no discrepancy category allocation or shown/omitted labels. |

## Metadata

**Analog search scope:** `src/backend/domain`, `src/backend/duckdb`, `src/backend/exporter`, `src/backend/report`, `src/backend/server`, `src/backend/store`; tracked-source verification via `git ls-files`.  
**Files scanned:** 15 source analogs plus relevant test inventories.  
**Pattern extraction date:** 2026-12-17
