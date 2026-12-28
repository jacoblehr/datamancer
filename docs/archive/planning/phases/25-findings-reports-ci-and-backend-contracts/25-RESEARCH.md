# Phase 25: Findings, Reports, CI, and Backend Contracts - Research

**Researched:** 2026-12-17  
**Domain:** Durable comparison findings, deterministic exports, CI outcomes, and bounded Go/DuckDB backend APIs  
**Confidence:** HIGH

<user_constraints>
## User Constraints (from CONTEXT.md)

### Locked Decisions

### Authoritative findings
- **D-01:** Persist the findings and complete summary produced by each compare step before any downstream transform. Exports, CI, and history use this saved result, not the final pipeline dataset. Later filters, sorts, and projections can change pipeline output without changing the saved evidence or CI outcome.
- **D-02:** Keep each compare step's findings and summary separately addressable within a run. Replays and subsequent runs must not overwrite earlier findings. Carry forward Phase 24's categories, finding granularity, deterministic order, and source row IDs; add expected and actual raw keys for FND-01. Summary counts do not depend on whether match rows are emitted.

### Reports
- **D-03:** HTML is self-contained and bounded. Show full summary counts, comparison policy, and input and recipe fingerprints. Allocate sample space to each nonempty discrepancy category, use deterministic ordering, and label the shown and omitted counts per category.
- **D-04:** Stream the entire saved findings artifact as CSV or JSON without applying the HTML sample cap. Identical inputs and recipe yield byte-identical exports; volatile run metadata must not affect export bytes.

### CI gate
- **D-05:** Evaluate `fail_on` against the authoritative per-step comparison results. Keep the requirements' default (all except `match` and `tolerated`). Persist the findings and summary before returning exit code `3` for a configured failure.
- **D-06:** On exit `3`, print a concise summary with the run ID and which compare steps and categories triggered the gate. Generate a report only on explicit request.

### Backend filters and pagination
- **D-07:** Support category, field, and exact normalized key filters, including the full composite key. Scope queries to a run and compare step and paginate the saved result in canonical order with a bounded page size.

### Planner's discretion
- Choose persistence and retention wiring, endpoint and pagination mechanics, CLI message formatting, and the HTML row limit and allocation algorithm. Preserve the observable behaviors above and reuse established conventions where practical.

### Deferred Ideas (OUT OF SCOPE)

- Partial-key search: revisit only if the desktop investigation workflow demonstrates a need. Exact normalized composite-key filtering is in scope.
</user_constraints>

<phase_requirements>
## Phase Requirements

| ID | Description | Research Support |
|----|-------------|------------------|
| FND-01 | Each discrepancy is a findings row with category, normalised key, raw keys, field, expected, actual, delta, effective tolerance and source row IDs. | Extend the Phase 24 findings relation and persisted dataset with raw-key columns; preserve its deterministic order and side-qualified source IDs. |
| FND-02 | Each run has complete compare summary counts. | Reuse `domain.CompareSummary` as run metadata, but retain it per compare step and make it independent of final output filtering. |
| FND-03 | Findings export as streamed CSV and JSON with deterministic bytes. | Stream the saved findings snapshot through a canonical projection; exclude run IDs/timestamps and use stable ordering/serialization. |
| FND-04 | Self-contained bounded HTML report with summary, policy and fingerprints. | Extend `report.Data`/`report.Write` with compare sections, escaped templates, deterministic category allocation, and recipe/input hashes. |
| FND-05 | Configurable `fail_on`, exit code 3, findings retained. | Add a compare policy gate after authoritative snapshot publication, map it through `duckdb.CheckError`/`runExitCode`, and save the failed run before returning. |
| FND-06 | Findings retained for history, replay and run comparison. | Add authoritative findings references to run persistence and GC roots; verify backup/restore and replay preserve each compare step's artifact. |
</phase_requirements>

## Summary

Phase 24 already produces a deterministic findings relation and a bounded `CompareSummary`, but the current runner treats the compare output as only the current pipeline dataset. The critical planning distinction for Phase 25 is therefore **authoritative compare evidence versus later pipeline output**: the compare snapshot must be persisted and referenced immediately, before any filter/sort/select step can alter it, and a configured gate must inspect that saved result rather than the final dataset. [VERIFIED: src/backend/server/bounded_execution.go:202-218] [VERIFIED: src/backend/server/handlers_runs.go:126-190]

The repository already has the required primitives: every dataset is an immutable Parquet snapshot with metadata in SQLite, `Run.StepDatasetIDs` and `CompareSummaries` are persisted as JSON, run history/replay are existing APIs, DuckDB query/export paths are stream-oriented, reports are self-contained HTML templates, and GC calculates explicit dataset retention roots. The plan should extend these seams rather than introduce a findings database or a second execution path. [VERIFIED: src/backend/datasets.go:224-238] [VERIFIED: src/backend/store/store.go:435-475] [VERIFIED: src/backend/server/export_snapshot.go:13-91] [VERIFIED: src/backend/server/maintenance.go:73-121]

**Primary recommendation:** publish one immutable, per-compare-step findings snapshot plus its complete summary and policy outcome before downstream steps; store only bounded references/metadata in the run, and implement report/export/query endpoints over that snapshot with canonical ordering and strict page/value budgets.

## Architectural Responsibility Map

| Capability | Primary Tier | Secondary Tier | Rationale |
|---|---|---|---|
| Authoritative findings generation and raw-key enrichment | API / Backend | Database / Storage | The Go runner and DuckDB compiler own compare semantics, deterministic ordering, and source IDs. |
| Findings persistence and retention | Database / Storage | API / Backend | Parquet holds rows; SQLite run metadata holds stable references and GC roots. |
| CSV/JSON/HTML reporting | API / Backend | Database / Storage | Backend streams the saved artifact and renders bounded HTML; clients should not recompute evidence. |
| CI gate and exit status | API / Backend | CLI | The shared runner determines the policy result; CLI formats it and maps it to exit code 3. |
| Findings filters and pagination | API / Backend | Database / Storage | Server validates filters and bounds pages; DuckDB applies parameterized predicates over immutable snapshots. |
| Run history, replay, and comparison continuity | Database / Storage | API / Backend | Existing run/provenance/replay records are the authority; each compare step must remain addressable. |

## User Constraints (implementation implications)

- The compare artifact is authoritative even if a later filter produces zero rows. [VERIFIED: .planning/phases/25-findings-reports-ci-and-backend-contracts/25-CONTEXT.md; quote: “Persist the findings and complete summary produced by each compare step before any downstream transform.”]
- Raw keys are new Phase 25 contract fields; Phase 24 currently exposes normalized expected-side key columns plus `expected`, `actual`, `delta`, `tolerance`, `reason`, and row-ID arrays. [VERIFIED: src/backend/duckdb/compare.go:295-304; quote: `columnNames := []string{"category", "field_result"}` and `... "field", "expected", "actual", ... "delta", "tolerance", "reason", "row_count", "expected_row_ids", "actual_row_ids"`]
- Partial-key search is out of scope; query planning must require the complete normalized composite key when key filtering is requested. [VERIFIED: .planning/phases/25-findings-reports-ci-and-backend-contracts/25-CONTEXT.md; quote: “Partial-key search: revisit only if the desktop investigation workflow demonstrates a need.”]

## Standard Stack

No new external package is needed or recommended for this phase. Use the existing stack:

| Component | Version | Purpose | Why standard here |
|---|---:|---|---|
| Go backend | `1.26.12` declared in `go.mod` | Runner, HTTP contracts, CLI, report orchestration | Existing production path and repository language. [VERIFIED: go.mod:1-4; quote: `go 1.26.12`] |
| DuckDB Go driver | `v1.8.5` | Compare SQL, snapshot queries, streaming row reads | Existing immutable snapshot/query engine. [VERIFIED: go.mod:6-14; quote: `github.com/marcboeker/go-duckdb v1.8.5`] |
| SQLite metadata store | `modernc.org/sqlite v1.64.0` | Run/dataset metadata and retention references | Existing `Store.SaveRun`, `GetRun`, and dataset metadata persistence. [VERIFIED: go.mod:6-14; quote: `modernc.org/sqlite v1.64.0`] |
| Existing Go `encoding/csv`/`encoding/json` | standard library | Canonical streamed exports | Already used by `exporter.StreamRows`; no dependency expansion. [VERIFIED: src/backend/exporter/stream_rows.go:1-20] |
| Go `html/template` | standard library | Escaped self-contained HTML report | Existing report renderer uses it. [VERIFIED: src/backend/report/report.go:5-17; quote: `"html/template"`] |

**Installation:** None. Do not add a package for pagination, CSV, JSON, hashing, or HTML escaping.

### Existing contracts to reuse

1. `sqlDataset` creates a fresh immutable snapshot and persists metadata before returning it. [VERIFIED: src/backend/server/bounded_execution.go:60-118]
2. `Store.SaveRun` serializes bounded run metadata to SQLite, while row data stays in Parquet. [VERIFIED: src/backend/store/store.go:435-458; src/backend/store/store.go:628-647]
3. `exporter.StreamRows` writes one SQL row at a time and checks cancellation/errors. [VERIFIED: src/backend/exporter/stream_rows.go:112-166]
4. Dataset query APIs cap page size at 1000 and apply a Go-value byte budget before materializing rows. [VERIFIED: src/backend/server/handlers_datasets.go:76-119; src/backend/server/datasets.go:240-256]

## Architecture Patterns

### System Architecture Diagram

```text
workflow.v1 + inputs
        |
        v
shared runner / compare step
        |
        +--> DuckDB compare relation
        |       - normalized + raw keys
        |       - field findings
        |       - canonical order
        |       - complete summary
        |
        v
publish authoritative findings Parquet snapshot
        |
        +--> run.CompareSummaries[stepID]
        +--> run.CompareFindings[stepID] / artifact reference
        +--> policy evaluation (`fail_on`)
        |       |-- clean -> continue and eventually export final pipeline output
        |       `-- fail -> persist run + findings, no normal output, exit 3
        |
        +--> optional CSV/JSON full stream
        +--> optional bounded self-contained HTML
        +--> scoped findings API: run -> compare step -> filters -> page
        |
        `--> downstream transforms may alter pipeline output but never evidence
```

### Recommended Project Structure

```text
src/backend/
├── domain/compare.go or run.go       # finding DTO, policy, per-step artifact references
├── duckdb/compare.go                  # raw-key projections and canonical findings relation
├── duckdb/findings_query.go           # validated filters, count/page queries, canonical order
├── exporter/findings.go               # stable CSV/JSON stream adapters if generic exporter is insufficient
├── report/compare.go                  # bounded compare section and category sampling
├── server/handlers_findings.go        # run/step scoped query and export handlers
├── server/handlers_report.go          # compare-aware report assembly
├── server/handlers_runs.go            # publish-before-gate and failed-run persistence
├── server/headless.go / main.go       # concise gate summary and exit-3 mapping
└── server/maintenance.go              # retain authoritative findings roots
```

Keep the implementation in the backend/API and storage tiers. Phase 26 consumes these contracts; do not add desktop UI, a browser-side findings store, or value tracing in this phase.

### Pattern 1: Publish-before-gate

**What:** Execute compare, materialize and persist its findings snapshot and summary, then evaluate `fail_on`. A policy failure is a data-quality result, not an engine/persistence failure. [VERIFIED: src/backend/server/bounded_execution.go:202-218; VERIFIED: src/backend/duckdb/checks.go:15-32]

**When to use:** Every compare step with a configured or default gate.

**Implementation consequence:** Current `runStep` only records `run.CheckFailure` for `assert` and `join`, and `runWorkflow` appends the step dataset and summary only after `runStep` returns successfully. [VERIFIED: src/backend/server/handlers_runs.go:221-241; VERIFIED: src/backend/server/handlers_runs.go:169-190] The plan must move compare publication/summary capture ahead of the gate and ensure the failed run is saved with `Status=failed`, compare references, summary, and failure details before returning the typed check error. Avoid treating the gate as a SQL error that discards the just-published dataset.

### Pattern 2: Immutable evidence, composable pipeline output

**What:** The compare result is both (a) a durable authoritative findings artifact and (b) the current dataset for subsequent steps. Save the first ID as the per-step evidence reference; if later steps create a new dataset, never replace that reference with the final artifact. [VERIFIED: src/backend/domain/run.go:27-36; VERIFIED: src/backend/server/compare_test.go:62-80]

**When to use:** Any recipe where compare is not last, especially a recipe that filters discrepancies after comparison.

### Pattern 3: Canonical query contract

**What:** Query only a run's saved findings artifact for a declared compare step; validate category/field against the artifact schema; bind filter values as SQL parameters; require all key components for exact composite-key filtering; order by the persisted canonical findings order or a stable explicit tuple; cap `limit` and response bytes. Existing grid queries demonstrate the shape: typed query DTO, bounded limit, deterministic order, and page total. [VERIFIED: src/backend/duckdb/grid_query.go:28-45; VERIFIED: src/backend/server/handlers_datasets.go:91-119]

**When to use:** Phase 26's paged investigation view, report sampling, and API consumers.

### Pattern 4: Deterministic export projection

**What:** CSV and JSON read the saved findings snapshot, not the final dataset. Use a fixed public column sequence, stable row order, stable JSON encoding, and stable value formatting. Do not include run ID, timestamps, or other volatile metadata in the export bytes. Existing CSV streaming is row-at-a-time but its generic `fmt.Sprint` behavior is not by itself a sufficient canonical findings contract; add findings-specific formatting for decimals, dates, nulls, arrays, and raw keys. [VERIFIED: src/backend/exporter/stream_rows.go:24-68; src/backend/exporter/stream_rows.go:112-166]

### Pattern 5: Bounded report sampling by category

**What:** Build HTML from summary metadata plus a bounded, deterministic sample query per nonempty discrepancy category. Allocate the row budget across categories with a documented deterministic rule, show `shown` and `omitted` counts for each category, and HTML-escape all data through `html/template`. Existing reports are already self-contained inline CSS/templates, but currently describe generic run metadata only. [VERIFIED: src/backend/report/report.go:1-17; src/backend/report/report.go:43-130]

## Component Responsibilities

| Component | Responsibility in Phase 25 | Evidence/current seam |
|---|---|---|
| `domain.Run` | Store per-step compare summary, authoritative findings IDs, policy and gate outcome without embedding rows | `CompareSummaries` is already a map keyed by outer step ID. [VERIFIED: src/backend/domain/run.go:27-36] |
| `duckdb.CompareRelation` | Add raw expected/actual keys while preserving category/finding granularity and total order | Current relation has normalized keys and source-row arrays, but no raw-key fields. [VERIFIED: src/backend/duckdb/compare.go:205-304] |
| `server.applyCompare` / `sqlDataset` | Publish compare snapshot and attach metadata before downstream transforms | Current compare path publishes through `sqlDataset`. [VERIFIED: src/backend/server/bounded_execution.go:202-218] |
| `server.runWorkflow` | Persist every compare step's authoritative reference and evaluate `fail_on` against it | Current summary is copied from `next.Meta` after successful step return. [VERIFIED: src/backend/server/handlers_runs.go:169-190] |
| `store.Store` | Serialize bounded run metadata and retrieve runs for history/replay | Runs are JSON in SQLite; `SaveRun`, `GetRun`, and cursor pagination already exist. [VERIFIED: src/backend/store/store.go:435-504] |
| `maintenance.go` | Keep authoritative findings datasets whenever the run is retained, including failed runs | Current roots include input/provenance/references/check snapshots/artifacts and recent intermediates. [VERIFIED: src/backend/server/maintenance.go:70-121] |
| `handlers_findings.go` | Run/step scoped summary, page, CSV, JSON endpoints with strict validation | Route table currently has generic dataset rows/query and run report/replay routes, but no findings-specific route. [VERIFIED: src/backend/server/handlers.go:15-18; src/backend/server/handlers.go:68-74] |
| `report` package | Render bounded compare report and policy/fingerprint sections | Existing report uses a self-contained `html/template`. [VERIFIED: src/backend/report/report.go:43-130] |
| CLI `main.go` | Print concise gate summary and map typed gate failure to exit 3; only write reports when `--report` is provided | Current `runExitCode` maps `IsCheckFailed`/drift to `exitDrift`, and report writing is already opt-in via `--report`. [VERIFIED: src/backend/main.go:301-354] |

## Don't Hand-Roll

| Problem | Don't Build | Use Instead | Why |
|---|---|---|---|
| Row persistence | A JSON/SQLite findings blob | Existing immutable Parquet snapshot + SQLite metadata reference | Keeps large findings streamable and compatible with GC/backup/query paths. [VERIFIED: src/backend/store/store.go:628-647] |
| SQL safety | String-concatenated filter values or unchecked identifiers | Existing identifier quoting plus parameterized DuckDB arguments; allowlisted schema fields | Findings filters are user/API input; current compare/query code already quotes identifiers and uses bound values. [VERIFIED: src/backend/duckdb/grid_query.go:75-126] |
| HTML escaping | Manual string concatenation | `html/template` | Prevents report data from becoming markup; existing renderer already uses it. [VERIFIED: src/backend/report/report.go:5-17] |
| Pagination | Loading all findings into Go or UI state | DuckDB bounded page query with total count and canonical order | Required for 100k-scale findings and Phase 26; existing grid query is the local pattern. [VERIFIED: src/backend/duckdb/grid_query.go:45-84] |
| Gate error type | A new unrelated exit/error protocol | `duckdb.CheckError` + `server.IsCheckFailed` + existing exit-3 mapping | Preserves existing check semantics and automation contract. [VERIFIED: src/backend/duckdb/checks.go:15-32; src/backend/server/headless.go:168-172] |
| Fingerprinting | Hashing volatile run JSON | Hash canonical recipe text and captured input snapshot content/IDs according to the locked export contract | Volatile run metadata must not affect identical-input export bytes. The exact canonical fingerprint input is planner discretion and must be locked before implementation. [ASSUMED] |

## Common Pitfalls

### Pitfall 1: Gating after downstream filtering
**What goes wrong:** A filter can remove all discrepancy rows, causing a clean-looking final dataset or export while the compare should still fail.  
**Why it happens:** The current pipeline dataset is mutable through later step snapshots, while the compare summary is already intended to be independent of `include_matches`. [VERIFIED: src/backend/duckdb/compare.go:14-17]  
**How to avoid:** Save and evaluate the compare step artifact immediately; treat later transforms as presentation/output transforms only.  
**Warning signs:** Exit code changes when a post-compare filter is added; `CompareSummaries[stepID].FindingsDataset` points to the final output instead of the compare snapshot.

### Pitfall 2: Failed gate loses findings
**What goes wrong:** `runStep` returns an error before `runWorkflow` appends the step dataset or summary, and the failure path records only an error.  
**How to avoid:** Add a publish-before-gate state transition and save the failed run after attaching findings metadata. Regression-test exit 3, `GET /runs/{id}`, findings query, and retention together. [VERIFIED: src/backend/server/handlers_runs.go:169-190,221-241]

### Pitfall 3: Raw and normalized keys are conflated
**What goes wrong:** A trimmed/case-normalized key is useful for matching but insufficient for explaining the source discrepancy.  
**How to avoid:** Carry normalized composite components and side-specific raw composite-key display values in the authoritative row contract; define null/multi-component serialization once and reuse it in CSV, JSON, HTML, and API DTOs. The need for `expected_raw_key` and `actual_raw_key` is locked. [VERIFIED: .planning/PROJECT.md; quote: “Phase 25 must add `expected_raw_key` / `actual_raw_key` finding columns (FND-01)”]

### Pitfall 4: Summary counts depend on emitted rows
**What goes wrong:** Suppressing matches or applying a row cap changes counts.  
**How to avoid:** Keep summary computation over the unfiltered relation, as `CompareSummary` currently forces `include_matches=true` for its metadata query. [VERIFIED: src/backend/duckdb/compare.go:14-24]

### Pitfall 5: Retention roots omit compare evidence
**What goes wrong:** GC deletes the Parquet findings snapshot even though the run JSON still refers to it.  
**How to avoid:** Add every authoritative per-step findings dataset (and any retained compare-side preparation snapshots required by replay) to `retainedDatasets`; test both recent and old runs, failed runs, backup/restore, and a second GC pass. Existing GC keeps explicit run roots but only knows fields currently present. [VERIFIED: src/backend/server/maintenance.go:70-121]

### Pitfall 6: HTML becomes an unbounded data export
**What goes wrong:** A report serializes all discrepancies or embeds full input datasets.  
**How to avoid:** Query only bounded samples, allocate per category, label omissions, and keep full exports separate. This also reduces accidental sensitive-data exposure. [VERIFIED: .planning/REQUIREMENTS.md; quote: “Full datasets embedded in HTML reports” is out of scope]

### Pitfall 7: Pagination is unstable under offset-only ordering
**What goes wrong:** Different DuckDB scan plans produce different page boundaries or duplicate/miss rows.  
**How to avoid:** Order by the persisted canonical findings tuple (category, complete normalized key, field, source row IDs, and a deterministic tie-breaker) and use a cursor/offset contract that is bounded and tested. Existing run history uses a stable timestamp/rowid cursor pattern. [VERIFIED: src/backend/store/store.go:485-504]

### Pitfall 8: Export bytes contain volatile metadata or driver-specific formatting
**What goes wrong:** Repeating an identical recipe/input changes JSON/CSV bytes because timestamps, generated IDs, map iteration, decimal structs, or unordered arrays leak into the stream.  
**How to avoid:** Export only the saved findings columns in fixed order; sort nested source-ID arrays; normalize date/decimal/null rendering; use deterministic JSON object field ordering or a fixed row envelope. [ASSUMED] for the exact serialization algorithm.

## Runtime State Inventory

This is a persistence/retention phase, so runtime state was explicitly checked:

| Category | Items Found | Action Required |
|---|---|---|
| Stored data | SQLite `runs.data` stores run JSON; SQLite `datasets.data` stores dataset metadata; Parquet files under the data directory store rows. [VERIFIED: src/backend/store/store.go:435-458,628-647] | Add authoritative findings references/policy metadata to run JSON; keep findings rows in Parquet. This is a code/schema contract change, not a migration if JSON fields remain backward-compatible. |
| Live service config | None found in repository evidence. | No external service migration; verify no hidden external store is part of the local-first design. [ASSUMED] |
| OS-registered state | None found. | No OS registration changes. |
| Secrets/env vars | Existing DuckDB resource env vars affect execution budgets, not finding identity/export semantics. | Do not include secrets or volatile env values in findings exports/fingerprints. [VERIFIED: docs/guides/headless.md:39-46] |
| Build artifacts / installed packages | No new package or generated artifact required. | Existing Go/UI build outputs are not authoritative finding state. |

## State of the Current Contracts

### Finding relation

Phase 24's relation already has the locked category set and deterministic order. The public schema currently includes normalized key components named after expected-side key columns, `field_result`, typed display values, type labels, numeric `delta`/`tolerance`, `reason`, `row_count`, and arrays of side-qualified source row IDs. [VERIFIED: src/backend/duckdb/compare.go:295-304] Add raw keys without renaming the existing concepts or changing one-row-per-differing-field granularity.

### Summary

`domain.CompareSummary` already contains rows per side, unique/duplicate/null key counts, matched/discrepant/missing/unexpected/tolerated counts, fields compared, one-sided columns, and a findings dataset reference. [VERIFIED: src/backend/domain/run.go:128-159] The planner should decide whether to extend this type with policy/fingerprint fields or add a sibling `CompareResult`; either way, keep the summary separately addressable by outer compare step ID.

### Persistence and replay

`Store.SaveRun` stores the entire bounded `domain.Run` JSON and `Run.Provenance.Snapshots` captures raw input snapshot IDs. Replay is already tested against restored snapshots and original recipe provenance. [VERIFIED: src/backend/store/store.go:435-475] [VERIFIED: src/backend/server/replay_retention_test.go:13-84] Findings should be reachable from the saved run after restore, and replay should create a new run without mutating the old run's findings reference.

### Reports and CLI

`RunReport` currently builds an in-memory HTML buffer and reads generic run metadata; `main.go` writes it only when `--report` is supplied, including for existing failed runs. Phase 25 must preserve opt-in report generation while adding compare-specific report content and changing failed compare messaging to the required concise gate summary. [VERIFIED: src/backend/server/handlers_report.go:17-73] [VERIFIED: src/backend/main.go:301-354]

### Query and pagination

Generic dataset pagination uses `offset`/`limit` with a max of 1000, while run history uses a bounded max of 200 and supports `before` cursor semantics. Findings need a scoped run/step API rather than exposing an arbitrary dataset ID as the public contract; reuse these validation and error conventions. [VERIFIED: src/backend/server/handlers_datasets.go:76-119] [VERIFIED: src/backend/server/handlers_runs.go:401-449]

## Code Examples

### Persisted artifact reference shape

```go
// Exact field names are planner discretion; the invariant is one entry per compare step.
type CompareArtifact struct {
    StepID          string `json:"stepId"`
    FindingsDataset string `json:"findingsDataset"`
    Summary         CompareSummary `json:"summary"`
    FailOn          []string `json:"failOn,omitempty"`
    GateFailed      bool `json:"gateFailed"`
}
```

The existing source-of-truth already quotes `CompareSummaries map[string]CompareSummary` and `FindingsDataset string`; any new skeleton values above beyond those quoted fields are `[ASSUMED]` and must be confirmed during planning. [VERIFIED: src/backend/domain/run.go:33-35,128-133]

### Bounded findings query shape

```go
type FindingsQuery struct {
    Category string            `json:"category,omitempty"`
    Field    string            `json:"field,omitempty"`
    Key      map[string]string `json:"key,omitempty"` // all normalized components required
    Before   string            `json:"before,omitempty"`
    Limit    int               `json:"limit"`
}
```

Use an allowlist derived from the persisted findings schema, bind values as parameters, and return rows plus total/next cursor. The exact JSON endpoint and cursor field names are planner discretion; the full-key requirement and bounded page are locked. [ASSUMED] for the DTO names.

### Streamed exports

```go
rows, err := s.duckDB.QuerySnapshot(ctx, findings.SnapshotPath)
if err != nil { return err }
defer rows.Close()
return exporter.StreamRows(ctx, rows, ".csv", output)
```

This shows the existing streaming seam, but Phase 25 must add a canonical findings projection/formatter rather than relying blindly on generic column order or driver formatting. [VERIFIED: src/backend/server/export_snapshot.go:38-55] [VERIFIED: src/backend/exporter/stream_rows.go:112-166]

## Validation Architecture

### Test Framework

| Property | Value |
|---|---|
| Framework | Go `testing`/`go test`; UI Vitest exists but Phase 25 is backend/CLI contract work |
| Config file | Go module defaults; UI workspace config in `src/ui/vite.config.ts` |
| Quick run command | `go test ./src/backend/duckdb ./src/backend/server ./src/backend -run 'Test(Compare|Findings|RunCommand|Retention|Replay)' -count=1` |
| Full suite command | `go build ./... && go vet ./... && go test ./... && npm run lint && npm test` |

Existing verification confirms the full Go suite and UI tests are the repository gate, and CI additionally runs race tests, staticcheck, vulnerability scanning, UI audit/build, and browser smoke tests. [VERIFIED: .planning/phases/24-compare-contract-and-core-engine/24-VERIFICATION.md:140-145] [VERIFIED: .github/workflows/ci.yml:21-53]

### Phase Requirements → Test Map

| Req ID | Behavior | Test Type | Automated Command | File Exists? |
|---|---|---|---|---|
| FND-01 | Persisted rows contain category, normalized/raw keys, field values, delta/tolerance, and source row IDs in deterministic order | DuckDB/integration | `go test ./src/backend/duckdb ./src/backend/server -run 'Test(Compare|Findings)' -count=1` | ❌ Wave 0 additions |
| FND-02 | Summary counts remain complete and unchanged when matches are suppressed or findings are filtered | unit/integration | `go test ./src/backend/duckdb ./src/backend/server -run 'TestCompareSummary|TestFindingsSummary' -count=1` | Existing summary tests; add persistence coverage |
| FND-03 | Full CSV/JSON exports stream the saved artifact and repeat byte-identically | integration/golden | `go test ./src/backend/server -run 'TestFindingsExport' -count=1` | ❌ Wave 0 |
| FND-04 | HTML is self-contained, bounded, deterministic, and contains policy/fingerprints and per-category shown/omitted counts | report golden/integration | `go test ./src/backend/report ./src/backend/server -run 'Test(CompareReport|RunReport)' -count=1` | Existing generic report tests; add compare cases |
| FND-05 | `fail_on` gates authoritative per-step results, persists failed run/findings, prints run/category summary, exits 3 | end-to-end CLI | `go test ./src/backend -run 'TestRunCommand.*Compare' -count=1` | ❌ Wave 0 |
| FND-06 | History, replay, backup/restore, and retention preserve per-step findings references | integration | `go test ./src/backend/server -run 'Test(Replay|Retention|Findings)' -count=1` | Existing replay/retention tests; extend |
| D-07 | Run/step-scoped category/field/full-key filters paginate in canonical order and reject partial keys/oversized pages | HTTP/integration | `go test ./src/backend/server -run 'TestFindingsQuery' -count=1` | ❌ Wave 0 |

### Sampling Rate

- **Per task commit:** relevant package-scoped Go test above.
- **Per wave merge:** `go test ./src/backend/...` plus findings export/query/gate tests.
- **Phase gate:** `go build ./...`, `go vet ./...`, `go test ./...`, `npm run lint`, and `npm test` green before `/gsd:verify-work`.

### Wave 0 Gaps

- [ ] Add authoritative compare artifact persistence tests, including a post-compare filter that removes all rows.
- [ ] Add raw-key and canonical export fixtures covering nulls, composite keys, decimals, dates, arrays, and HTML-sensitive text.
- [ ] Add failed-gate CLI tests asserting exit 3, no normal output overwrite, persisted run ID, concise category/step message, and queryable findings.
- [ ] Add run/step findings endpoint tests for category, field, complete composite key, canonical ordering, page limits, and missing/foreign step IDs.
- [ ] Extend retention/replay/backup tests to assert findings snapshots survive and old runs do not alias newer findings.
- [ ] Add deterministic HTML golden tests for per-category allocation and shown/omitted labels.

## Environment Availability

| Dependency | Required By | Available | Version | Fallback |
|---|---|---:|---:|---|
| Go toolchain | Backend, DuckDB, CLI tests | ✓ | `go1.26.12` | — |
| Node/npm | Full UI regression gate | ✓ | Node `v24.24.0`, npm `11.21.3` | Backend-focused checks remain available |
| Python | Optional scripting only | ✓ | `3.13.5` | Not needed |
| Embedded DuckDB Go driver | Findings SQL/snapshots | ✓ via Go module | `github.com/marcboeker/go-duckdb v1.8.5` | — |
| Embedded SQLite Go driver | Run metadata | ✓ via Go module | `modernc.org/sqlite v1.64.0` | — |
| `duckdb` CLI | Not required; engine is embedded | ✗ | — | Use Go tests/driver |
| `sqlite3` CLI | Not required; metadata access is through Go store | ✗ | — | Use Go tests/store |
| External web/docs providers | Not required for codebase research | ✗ | — | Source-of-truth repository docs/code |

No new external service or package is needed. [VERIFIED: .planning/PROJECT.md; quote: “This is a local-first workbench”]

## Security Domain

Security enforcement is enabled in `.planning/config.json` with ASVS level 1. This phase is not exploit construction; its security work is defensive validation and data exposure control.

### Applicable ASVS Categories

| ASVS Category | Applies | Standard Control |
|---|---|---|
| V2 Authentication | yes at HTTP boundary | Preserve existing local auth middleware; findings routes must be registered behind the same mux/auth path. [VERIFIED: src/backend/server/server.go:205-224] |
| V3 Session Management | yes | Do not create a second session/token mechanism for exports or findings endpoints. |
| V4 Access Control | yes | Scope every findings lookup to the requested run and compare step; reject dataset IDs or step IDs not belonging to that run. |
| V5 Input Validation | yes | Allowlist category/field/key names, require complete composite keys, bound limit/cursor/body size, reject invalid status/step filters, and parameterize values. [VERIFIED: src/backend/server/handlers_runs.go:401-449; src/backend/server/server.go:280-286] |
| V6 Cryptography | yes for fingerprints | Use standard SHA-256 already used for recipe/workflow identity; do not invent a hash or include volatile metadata. [VERIFIED: src/backend/server/headless.go:1-20] |

### Known Threat Patterns for this stack

| Pattern | STRIDE | Standard Mitigation |
|---|---|---|
| SQL identifier/value injection through findings filters | Tampering | Validate field names against persisted schema; quote identifiers and bind values. |
| HTML/CSV formula or markup injection in reports/exports | Tampering/Information disclosure | HTML-template escaping; define CSV formula handling policy and test hostile-looking cell text. [ASSUMED] |
| Cross-run or cross-step data access | Elevation of privilege | Resolve findings only from run metadata and verify step ownership before reading the snapshot. |
| Unbounded page/report materialization | Denial of service | Fixed maximum page size, page byte budget, bounded HTML sample, streaming CSV/JSON. |
| Sensitive values leaking into logs/gate text | Information disclosure | Gate message prints run ID, step/category/count only; do not print expected/actual cell values. Existing drift code explicitly avoids literal correction values in logs. [VERIFIED: src/backend/server/handlers_runs.go:489-505] |

## Open Questions (RESOLVED)

1. **Canonical export projection and JSON envelope — RESOLVED.** CSV uses the fixed FND-01 column order. JSON is newline-delimited JSON (one object per saved finding row), with the same fixed field set and no envelope, summary, run ID, timestamp, or map-derived fields. JSONL preserves streaming; an empty artifact is zero bytes. Object keys follow the declared encoder order and nested source-row IDs are sorted before encoding. Golden byte tests cover repeated identical inputs.

2. **Failed-gate DTO — RESOLVED.** A failed compare remains `RunStatusFailed` and uses the existing persisted `RunCheckFailure`/`duckdb.CheckError`/exit-3 protocol. Extend the bounded failure contract with an ordered list of compare triggers, each containing `stepId`, `category`, and `count`; it contains no expected/actual values or row data. `CompareSummary` retains the authoritative per-step summary and findings reference, while the DTO supplies multi-step attribution. This preserves operational-error classification and makes the public message a projection of persisted trigger metadata.

3. **Raw composite-key serialization — RESOLVED.** One shared formatter encodes expected and actual raw composite keys as deterministic JSON-array display text. Components use typed canonical values: SQL NULL is JSON `null`, strings remain strings, and numbers/dates use existing canonical decimal/date formatting rather than binary-float formatting. The same output is stored in the findings relation and reused by API DTOs, CSV, JSONL, and HTML. Component order follows declared key order; source-row ID arrays are canonically sorted.

## Assumptions Log

| # | Claim | Section | Risk if Wrong |
|---|---|---|---|
| A1 | A new `CompareArtifact`/`CompareFindings` map is the cleanest extension instead of expanding `CompareSummary`. | Code Examples / persistence | Planner may choose a different backward-compatible run JSON shape. |
| A2 | Canonical findings JSON should use a fixed row envelope and deterministic nested serialization. | Deterministic export | Downstream Phase 26 contract could require a different JSON shape. |
| A3 | CSV formula-injection handling needs an explicit policy beyond existing generic CSV output. | Security | Exported findings may be opened in spreadsheets; mitigation may alter expected bytes. |
| A4 | SHA-256 over canonical recipe/input material is the appropriate fingerprint input. | Don't Hand-Roll / reports | Fingerprint mismatch would make reports/exports differ or fail acceptance. |
| A5 | No hidden external service or OS-registered state participates in local findings retention. | Runtime State Inventory | A deployment-specific store could require migration work. |

## Project Constraints (from CLAUDE.md)

- No `CLAUDE.md` or `.claude/CLAUDE.md` exists in this checkout, so no project-specific CLAUDE directives were found. [VERIFIED: filesystem read]
- Preserve unrelated working-tree edits; current status includes a modified `src/backend/duckdb/sqlstep.go` and untracked `.planning` files. [VERIFIED: `git status --short --branch`]
- Do not change source code or git branches during research; only this research artifact is in scope.

## Sources

### Primary (HIGH confidence)

- `.planning/phases/25-findings-reports-ci-and-backend-contracts/25-CONTEXT.md` — locked evidence/persistence/report/gate/query decisions.
- `.planning/REQUIREMENTS.md` and `.planning/ROADMAP.md` — FND-01 through FND-06 and phase success criteria.
- `.planning/phases/24-compare-contract-and-core-engine/24-CONTEXT.md` and `24-VERIFICATION.md` — prior compare semantics and shipped evidence.
- `.planning/research/ARCHITECTURE.md` — milestone architecture proposal, superseded where Phase 25 context is more specific.
- `src/backend/duckdb/compare.go` — current compare relation, summary, columns, source IDs, and deterministic order.
- `src/backend/domain/run.go` — persisted run and `CompareSummary` contracts.
- `src/backend/server/bounded_execution.go` and `handlers_runs.go` — snapshot publication and runner lifecycle.
- `src/backend/store/store.go` — SQLite JSON run persistence and history pagination.
- `src/backend/server/maintenance.go` — retention roots and GC behavior.
- `src/backend/exporter/stream_rows.go`, `server/export_snapshot.go`, and `report/report.go` — existing streaming/export/report seams.
- `src/backend/server/handlers_datasets.go`, `duckdb/grid_query.go`, and `handlers.go` — bounded query patterns and route registration.
- `docs/guides/headless.md` and `.github/workflows/ci.yml` — CLI/exit-code and CI conventions.

### Secondary (MEDIUM confidence)

- None required; this is repository-grounded research and no external provider was available/configured.

### Tertiary (LOW confidence)

- None.

## Metadata

**Confidence breakdown:**
- Standard stack: HIGH — existing module and code paths were read directly.
- Architecture: HIGH — compare, run, persistence, report, query, and GC seams were traced in source.
- Exact API/export/fingerprint shape: MEDIUM/LOW — locked behaviors are clear, but planner discretion remains for DTO names, JSON envelope, gate failure shape, category allocation, and canonical fingerprint inputs.

**Research date:** 2026-12-17  
**Valid until:** 2027-01-16 for repository architecture; re-check exact dependency versions and working-tree state before implementation.
