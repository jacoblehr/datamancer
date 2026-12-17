# Phase 26: Desktop Compare View and Investigation Loop - Pattern Map

**Mapped:** 2026-12-18
**Files analyzed:** 20 planned new/modified files
**Analogs found:** 18 / 20

## File Classification

| New/Modified File | Role | Data Flow | Closest Analog | Match Quality |
|---|---|---|---|---|
| `src/backend/server/handlers_findings.go` | handler | request-response / bounded file I/O | `src/backend/server/handlers_datasets.go` | exact role, bounded snapshot query |
| `src/backend/server/handlers.go` | route/config | request-response | existing findings route registration | exact |
| `src/backend/duckdb/snapshot.go` | data-access utility | bounded file I/O / transform | `src/backend/duckdb/findings_query.go` | role + bounded query |
| `src/backend/server/handlers_source_rows_test.go` (or adjacent server test) | test | request-response | `src/backend/server/findings_test.go` | role-match |
| `src/backend/duckdb/snapshot_test.go` (if split) | test | file I/O | `src/backend/duckdb/findings_query_test.go` | role-match |
| `src/ui/src/types/index.ts` | model/API contract | request-response / transform | existing `Run`, `PagedRows` types | exact |
| `src/ui/src/api/workflow.ts` | API client | request-response | `listRuns`, `getRun`, `materialize` | exact |
| `src/ui/src/views/transform/CompareOptions.tsx` | component/editor | form transform | `TransformView`, `CorrectionsEditor`, `MappingOptions` | role-match |
| `src/ui/src/views/TransformView.tsx` | component/controller | form transform | existing op-specific option rendering | exact |
| `src/ui/src/views/workflow/CompareView.tsx` | component/controller | request-response + paging + file I/O | `GridView`, `CheckFailureDetails` | role-match |
| `src/ui/src/views/workflow/compareFindings.ts` | utility | transform / comparison | `compareRuns.ts`, grid model utilities | role-match |
| `src/ui/src/views/workflow/workbenchModes.ts` | config/model | UI state | existing mode union | exact |
| `src/ui/src/views/WorkflowView.tsx` | controller | event-driven navigation + request-response | existing mode/step/run wiring | exact |
| `src/ui/src/views/workflow/WorkflowToolbar.tsx` | component | event-driven navigation | existing view tabs and run CTA | exact |
| `src/ui/src/components/StepStack.tsx` | component | event-driven navigation | existing step selection/metrics | exact |
| `src/ui/src/views/workflow/RunBar.tsx` | component | request-response status | existing run status display | exact |
| `src/ui/src/components/RunHistory.tsx` | component | paged request-response | `useRunHistory`, existing run actions | exact |
| `src/ui/src/views/workflow/RunsPanel.tsx` | inspector/component | request-response/history | existing run history inspector | exact |
| `src/ui/src/views/workflow/useWorkflowRun.ts` / `runExecution.ts` | hook/service | event-driven polling | existing save/run/poll lifecycle | exact |
| `src/ui/src/views/workflow/UnsavedChangesNotice.tsx` | component | event-driven guard | itself | exact |

## Pattern Assignments

### `src/backend/server/handlers_findings.go` and source-row handler

**Analog:** `src/backend/server/handlers_findings.go` and `src/backend/server/handlers_datasets.go`.

**Run/step scoping** (`handlers_findings.go:14-25`):
```go
runID, stepID := r.PathValue("id"), r.PathValue("stepId")
run, err := s.store.GetRun(runID)
if err != nil { s.writeLookupError(w, err); return }
summary, ok := run.CompareSummaries[stepID]
if !ok || summary.FindingsDataset == "" {
    writeError(w, http.StatusNotFound, "compare step findings not found")
    return
}
```

The source-row endpoint must follow this contract: accept only run ID + compare step ID + bounded side-qualified IDs; resolve snapshot IDs from `run.Provenance.Snapshots`, never from browser-supplied dataset IDs.

**Bounded request parsing** (`handlers_datasets.go:55-75`):
```go
q := r.URL.Query()
offset, _ := strconv.Atoi(q.Get("offset"))
limit, _ := strconv.Atoi(q.Get("limit"))
if offset < 0 { offset = 0 }
if limit <= 0 || limit > 1000 { limit = 100 }
```

For source rows, validate side prefixes (`expected:` / `actual:`), ordinals, maximum ID count, and response byte budget. Return public rows only and map them back to requested source IDs. Preserve the existing `writeError`, `datasetError`, `queryError`, and `writeJSON` error formatting.

### `src/backend/duckdb/snapshot.go`

**Analog:** `src/backend/duckdb/snapshot.go:16-39,42-68`.

**Reserved-column filtering**:
```go
func filterPublicColumns(columns []domain.Column) []domain.Column {
    return slices.DeleteFunc(append([]domain.Column(nil), columns...), func(column domain.Column) bool {
        return column.Name == SourceOrdinalColumn
    })
}
```

**Parameterized snapshot access** (`snapshot.go:42-68`):
```go
func (s *Store) QuerySnapshot(ctx context.Context, path string) (*sql.Rows, error) {
    query, err := s.publicSnapshotQuery(ctx, path)
    if err != nil { return nil, err }
    return s.db.QueryContext(ctx, query)
}
```

Add a bounded ordinal lookup beside these helpers. Use `read_parquet(?)` and bound ordinal parameters; do not interpolate paths or IDs. Exclude `SourceOrdinalColumn` from returned rows. Use `scanRows` and existing byte-budget/error conventions.

### `src/backend/duckdb/findings_query.go`

**Analog for bounds and validation:** `src/backend/duckdb/findings_query.go:12-40,42-121`.

```go
if q.Limit <= 0 { q.Limit = 100 }
if q.Limit > findingsPageLimit {
    return nil, fmt.Errorf("findings: limit must not exceed %d", findingsPageLimit)
}
```

The source-row helper should similarly normalize negative/empty requests, reject oversized requests, query only the run-resolved snapshot, and enforce `maxGoValueBytes`. Keep the exact composite-key behavior in the existing findings query unchanged.

### `src/ui/src/types/index.ts`

**Analog:** existing `PagedRows`, `Run`, and domain type conventions (`types/index.ts:25-44,401-460`).

```ts
export interface PagedRows {
  rows: Row[]
  total: number
  offset: number
  limit: number
}

export interface Run {
  id: string
  workflowId: string
  status: RunStatus
  // ... persisted run metadata and reference inputs
}
```

Add typed `CompareSummary`, finding row/page, source-row response, and compare params types using camelCase JSON names matching Go. Keep optional fields optional (`oneSidedColumns`, `failOn`, row reason/count, source rows). Do not expose findings dataset IDs as a browser-owned lookup contract.

### `src/ui/src/api/workflow.ts`

**Analog:** `listRuns`, `getRun`, and `materialize` (`workflow.ts:47-75,80-112`).

```ts
listRuns(workflowId: string, limit: number, before: string | null): Promise<Run[]> {
  const cursor = before === null ? '' : `&before=${encodeURIComponent(before)}`
  return api('GET', `/workflows/${workflowId}/runs?limit=${limit}${cursor}`)
},

getRun(runId: string): Promise<Run> {
  return api('GET', `/runs/${runId}`)
},
```

Add `findings(runId, stepId, filters)` with `encodeURIComponent` for category, field, and JSON key; always send UI page size 100. Add `sourceRows(runId, stepId, ids)` with bounded IDs. Keep wrappers thin and typed; backend remains authoritative for filtering and pagination.

### `src/ui/src/views/transform/CompareOptions.tsx`

**Analogs:** `CorrectionsEditor.tsx:28-111`, `MappingOptions.tsx:43-113`, `ExpressionOptions.tsx:5-25`, and `Field.tsx:5-18`.

**Named input selection** (`CorrectionsEditor.tsx:66-75`):
```tsx
<DatasetSelect value={referenceId} datasets={projectDatasets} loaded={datasets}
  label={`Corrections dataset (${name})`} onChange={(id) => {
    setReferenceId(id); setOverrides({}); setPreview(null); setError(null)
  }} />
```

Reuse `DatasetSelect` for declared named inputs and `Field` for labelled controls. Use the local grid-row pattern from `MappingOptions` for key/field pairs, with `Minus`/`Plus` icon buttons and accessible labels. Reuse `ExpressionOptions`/`ExpressionField` semantics for expected/actual expressions rather than inventing an expression language.

**Commit/error pattern** (`CorrectionsEditor.tsx:108-143`): retain entered form state on failure, set `busy`, clear/set `error`, and expose `role="alert"` / `role="status"`. Unlike the generic transform editor, compare save must patch the original params:
```tsx
const nextParams = {
  ...originalParams,
  input: selectedInput,
  keys: keyPairs,
  fields: fieldRows,
  ignore: ignoredFields,
  include_matches: includeMatches,
  fail_on: failOn,
}
```
This spread is mandatory to preserve `reference_steps` and future/unrendered params. Named input compares may save without preview, following `TransformView`'s named-input `canSave` logic.

### `src/ui/src/views/TransformView.tsx`

**Analog:** current option dispatch (`TransformView.tsx:180-188`):
```tsx
<TextOptions ... />
<ExpressionOptions ... />
<RowOptions ... />
<ColumnOptions ... />
{op === 'aggregate' && <AggregateOptions ... />}
{op === 'map_enum' && <MappingOptions ... />}
```

Add `CompareOptions` in the op-specific rendering path for `op === 'compare'`, passing workflow/input context needed for declared named inputs and reference columns. Preserve the existing preview/save lifecycle and dirty reporting; compare is the one op whose editor must use lossless params patching and can save without a preview.

### `src/ui/src/views/workflow/CompareView.tsx`

**Analogs:** `GridView`/`GridPager`/`cells.tsx` for paging and cells; `CheckFailureDetails.tsx` and `FixSuggestions.tsx` for failure → evidence → fix actions; `RunBar.tsx` for status regions.

**Pager pattern** (`GridPager.tsx:21-37`):
```tsx
<span role="status" className="min-w-0 flex-1 truncate">
  {loading ? 'Loading rows…' : failed ? 'Page not loaded' : rangeLabel}
</span>
```

Use fixed page size 100, reset offset on category/field/complete-key changes, and retain stable content during loading. Render semantic finding states with `danger`/`warning` low-opacity backgrounds, explicit `Absent` sides, and duplicate reason/count. The detail drawer should request exact-key findings plus `sourceRows`, then align expected/actual raw records without reading current files.

Use `UnsavedChangesNotice` before navigation into transform mode or rerun. Keep the current run visible while pending/running; switch to a new run only after terminal status and persisted findings are available. The rerun strip should use pure matching helpers from `compareFindings.ts` for `Cleared`, `Still present`, and `Changed`.

### `src/ui/src/views/workflow/compareFindings.ts`

**Analogs:** `compareRuns.ts` and grid pure utilities/tests.

Keep pure, testable helpers for:
- exact complete composite-key construction;
- category/filter query serialization;
- finding identity (`category + normalized key + field`);
- rerun status matching: no match → `Cleared`, same category/result/values → `Still present`, otherwise `Changed`;
- summary category deltas.

Do not calculate authoritative counts or findings in this module; it only compares API responses and prepares UI state.

### Workbench/navigation files

**Analogs:** `workbenchModes.ts:1-3`, `WorkflowView.tsx:96-170,280-410`, `WorkflowToolbar.tsx:7-113`, and `StepStack.tsx:91-170`.

Current mode union:
```ts
export type ViewMode = 'grid' | 'profile'
export type PanelMode = ViewMode | 'transform' | 'binding'
```

Add `compare` to the mode model without treating it as a transform editor. `WorkflowView` should preserve selected step/run, render `CompareView` full width, and retain the existing `guard`/dirty navigation behavior. Follow `StepStack`'s `onSelect`, active styling, and metrics badge patterns for the compare findings badge. Extend toolbar tabs/keyboard handling only where needed; keep Run as the primary action.

### Run and history integration

**Analogs:** `useWorkflowRun.ts:55-126`, `runExecution.ts:5-36`, `RunBar.tsx:21-70`, `RunsPanel.tsx:35-87`, `RunHistory.tsx:74-190`, and `useRunHistory.ts:15-88`.

**Polling lifecycle**:
```ts
const started = await startRun(workflowId, files, primary, approvals)
if (isCurrent()) setRun(started)
const completed = await pollUntilDone(started, (r) => { if (isCurrent()) setRun(r) })
if (completed.status === 'succeeded') {
  setLastRun(completed)
  onSucceeded()
}
```

Reuse this lifecycle rather than adding a second timer/state machine. Historical run selection should reuse `useRunHistory`'s cursor paging and newest-first list. Extend `RunBar`, `RunsPanel`, and `RunHistory` with `Open findings` only when the selected run contains compare summary metadata; old runs remain read-only.

**Unsaved edit guard** (`UnsavedChangesNotice.tsx:11-24`) is the required pattern before save-and-run or navigation. Save the compare step first, then invoke the ordinary workflow run endpoint and wait for persisted results.

## Shared Patterns

### Immutable run evidence
**Sources:** `src/backend/server/run_provenance.go:42-57`, `src/backend/server/handlers_findings.go:14-25`, `src/backend/duckdb/snapshot.go:16-39`.

Resolve raw expected/actual snapshots from the selected run's provenance. Never query current selected files or accept arbitrary dataset/snapshot IDs from the UI. Hide `__datamancer_source_ordinal` from public rows while using it for lookup.

### Bounded backend reads
**Sources:** `src/backend/duckdb/findings_query.go:42-121`, `src/backend/server/handlers_datasets.go:55-103`.

Validate all offsets, limits, IDs, composite keys, and value bytes server-side. Findings are backend-paged rows, not client-grouped records. Source-row duplicate groups must be capped and report total count.

### UI status/error semantics
**Sources:** `src/ui/src/views/grid/GridPager.tsx:21-37`, `src/ui/src/views/workflow/RunBar.tsx:21-70`, `src/ui/src/views/workflow/UnsavedChangesNotice.tsx:11-24`.

Use `role="status"` for loading/run states, `role="alert"` for failures, semantic status tokens, retry actions, and stable content during refresh. No destructive confirmation is needed because edits create a new immutable run.

### Lossless recipe editing
**Sources:** `src/backend/duckdb/compare.go:322-420`, `src/backend/server/bounded_execution.go:154-200`, `src/ui/src/views/TransformView.tsx:64-105`.

The compare editor must preserve all original params not represented by controls, especially `reference_steps`, expressions/timezone, and future fields. Only patch rendered values, then use the existing step update endpoint.

## No Analog Found

| File/Concern | Reason |
|---|---|
| `src/backend/server/source_rows` implementation | No existing run-scoped ordinal source-row endpoint exists; use findings handler + snapshot query patterns and add focused tests. |
| `src/ui/src/views/workflow/CompareView.tsx` | No existing findings/diff investigation workbench exists; combine GridPager/cell, CheckFailureDetails, run history, and drawer patterns. |

## Metadata

**Analog search scope:** `src/backend/server`, `src/backend/duckdb`, `src/ui/src/views`, `src/ui/src/components`, `src/ui/src/api`, `src/ui/src/types`
**Files scanned:** 34 targeted tracked source files
**Tracked-source gate:** all analog paths named above were verified with `git ls-files`; no ignored runtime mirrors used.
**Pattern extraction date:** 2026-12-18
