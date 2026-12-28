# Stack Research

**Domain:** Local-first dataset comparison and reconciliation in the existing Datamancer workbench
**Researched:** 2026-12-16
**Confidence:** HIGH for integration recommendations; MEDIUM for version currency (no web access)

## Scope and Recommendation

Add no new runtime dependency for v0.3. The compare operation, findings materialization, value tracing, CSV/JSON/HTML reporting, CI status, and desktop diff view can all use the existing Go + DuckDB + SQLite metadata + immutable Parquet + React/Tauri stack. The meaningful stack change is an internal compare-result contract and additive metadata/artifact handling, not a new database, dataframe library, reporting framework, or grid component.

## Recommended Stack

### Core Technologies

| Technology | Version | Purpose | Why Recommended |
|---|---:|---|---|
| `github.com/marcboeker/go-duckdb` | `v1.8.5` (existing) | Execute compare SQL and materialize findings/traces | Already the authoritative execution engine in `src/backend/duckdb`; DuckDB provides `FULL OUTER JOIN`, `UNION ALL`, set operations, window functions, casts, and numeric expressions needed for composite keys, duplicate detection, tolerances, and classification. Do not introduce a second dataframe engine. Version currency was not externally verified. |
| DuckDB SQL | Engine supplied by existing dependency | Compare and trace relational logic | Build the compare step as a generated, validated SQL relation over immutable snapshot paths. Use a staged query/CTE shape: normalized left/right relations → duplicate-key counts → matched pairs → per-field comparisons → findings. This keeps CLI and desktop semantics identical through `workflow.Compile` and the shared runner. |
| SQLite via `modernc.org/sqlite` | `v1.64.0` (existing) | Persist run metadata, compare summary, artifact references, and schema migration state | Existing `src/backend/store` already stores runs as JSON plus indexed lifecycle columns. Store compact summary/provenance and references here; keep potentially large finding rows in Parquet rather than bloating the `runs.data` JSON blob. Version currency was not externally verified. |
| Immutable Parquet snapshots | Existing format/path contract | Findings and trace row storage; source-row drill-through | Findings should be a normal run artifact/dataset snapshot with typed columns and bounded DuckDB queries. This reuses snapshot lifecycle, spill/resource budgets, export paths, and garbage collection rather than adding a findings database. |
| Go standard library | Go `1.26.12` in repository (currency unverified) | Compare config validation, report serialization, CSV/JSON writing, HTML templating, exit-code plumbing | `encoding/csv`, `encoding/json`, `html/template`, `io`, and `database/sql` cover the new output formats and server/CLI integration. Existing `src/backend/report` already proves the self-contained `html/template` approach. |
| React 19 + Zustand 5 + TanStack Virtual 3 | Existing UI versions | Compare summary/findings view and virtualized diff grid | Reuse the existing frontend architecture and `@tanstack/react-virtual` grid strategy. Add compare-specific views/components and typed API contracts; do not replace the current grid with a new table package. Versions are repository-pinned and not externally verified. |

### Supporting Libraries

| Library | Version | Purpose | When to Use |
|---|---:|---|---|
| `github.com/google/uuid` | `v1.6.0` (existing) | IDs for compare artifacts/findings if IDs are required | Reuse for artifact/run identifiers; do not add another ID or hashing library. |
| Existing exporter package | Repository code | CSV and JSON findings export, plus existing Parquet/XLSX/database destinations | Extend `src/backend/exporter` or its shared row/export path for findings. JSON should be encoded from typed query results, not Go's default formatting; the existing `export_json_test.go` establishes this requirement. |
| Existing `src/backend/report` package | Repository code | Add compare summary, finding samples/counts, and trace sections to self-contained HTML | Extend the current `report.Data` model and template. Keep reports dependency-free and usable in CI artifacts/offline desktop mode. |
| `@playwright/test`, Vitest, `fast-check` | Existing dev dependencies | UI/e2e and property tests for diff highlighting, pagination, composite keys, tolerance boundaries, and generated findings | Reuse existing test infrastructure; benchmark correctness should be tested against the same SQL result contract. |

## Integration Design

### Compare step

- Add a new operation to the existing transform/domain validation path, rather than a parallel workflow engine. `src/backend/workflow/plan.go` currently rejects unsupported operations and identifies named reference inputs for join/union; compare should extend those same operation and reference-input rules.
- Compile the two inputs into DuckDB relations. Normalize mapped fields in SQL using the existing typed SQL-expression validation/sandbox rules where applicable. Keep key mappings, composite keys, field mappings, transforms, and tolerance policy in the serialized `workflow.v1` config.
- Use `FULL OUTER JOIN` for pair classification, `GROUP BY`/window functions for duplicate keys, and `CASE` expressions for `match`, `value_discrepancy`, `missing`, `unexpected`, and `duplicate_key`. Null-key behavior must be explicit and tested; it must not accidentally inherit ordinary SQL equality semantics.
- Do not implement compare by first calling the existing `combineSQL` join and trying to infer missing rows afterward. `src/backend/duckdb/combine.go` is designed for join/union output, not a complete reconciliation result. Add a dedicated compare relation builder beside it, sharing identifier/literal quoting and snapshot-source helpers.
- Preserve source references in every finding: input side, source snapshot/dataset ID, stable source row ordinal/row ID, composite key values, field name, expected/actual values, tolerance, and classification. If current snapshots lack a stable row identity, add one at snapshot creation or persist a deterministic source-row identity sidecar; do not rely on an unqualified Parquet scan order for drill-through.

### Findings, traces, and storage

- Materialize findings as an immutable Parquet artifact/dataset generated by DuckDB. Include a stable finding ID, classification, key representation, field, expected/actual values, numeric delta/tolerance where relevant, left/right row references, and trace reference. This makes 100k-record results pageable and exportable without loading all rows into Go or React.
- Store only summary counts, compare configuration/provenance, artifact IDs/paths, and exit outcome in the run metadata JSON. `src/backend/domain/run.go` already has `Artifacts`, `StepDatasetIDs`, `StepMetrics`, and provenance fields that can be extended or used for this reference model.
- Store value traces in a related Parquet artifact (or a trace relation keyed by finding ID) containing original value, step ID/name/order, operation, intermediate value, expected value, actual value, failing rule, and source reference. Keep it bounded in APIs and lazy-load it on drill-through. Do not put every intermediate value into SQLite `runs.data`.
- Add an additive SQLite schema migration only if indexed artifact metadata or queryable compare summaries are needed. The current schema version is 6 in `src/backend/store/store.go`; the existing JSON-in-`runs.data` pattern is sufficient for the first implementation if artifact lookup can use existing run artifact data. Avoid a new findings table until query requirements demonstrate that Parquet + DuckDB is insufficient.

### Reports and CI

- Extend `src/backend/report/report.go` for HTML. Its current self-contained inline-CSS/template output is appropriate for offline review and CI artifact upload. Include summary counts, thresholds, bounded finding samples, and links/identifiers for source rows; do not embed an unbounded 100k-row HTML table.
- Write CSV and JSON through existing exporter/CLI code paths. CSV is a flat findings export; JSON should have a stable envelope containing compare metadata, summary, and findings (with a documented bounded/unbounded mode). For large results, support direct streaming from DuckDB query rows rather than constructing a giant Go slice.
- Preserve existing success/failure conventions: compare findings can be a successful run with nonzero discrepancy counts, while a configured “fail on discrepancies” policy should map to the existing data-check failure exit code 3. Recipe/usage errors remain the existing usage/validation code. This avoids inventing a compare-specific exit-code family.
- Integrate `--report` and machine-readable `--json` with the existing `main.go` run command instead of adding a separate compare executable or report service.

### Desktop diff UI

- Add a compare view that requests bounded finding pages and source-row pages through `src/backend/server` APIs. Reuse the existing authenticated API/Tauri route, Zustand stores, and event/run lifecycle.
- Reuse `GridView`/`useGridQuery` concepts and `@tanstack/react-virtual` for large finding sets, but create a compare-specific cell renderer for left/right/expected/actual states and field-level highlight metadata. Existing grid virtualization in `src/ui/src/views/GridView.tsx` is the right performance baseline; adding a generic data-grid dependency would duplicate paging, sorting, filtering, and selection behavior.
- Drill-through should send source snapshot/dataset ID plus stable row ID to the existing bounded DuckDB row-query path. Never send complete datasets to the webview. Value tracing should be a lazy detail panel keyed by finding/trace ID.

## Installation

No new package installation is recommended for v0.3.

```bash
# No runtime additions.
# Continue using the versions already pinned in go.mod and src/ui/package.json.
# Implement any required SQLite schema change as an additive migration in src/backend/store.
```

## Alternatives Considered

| Recommended | Alternative | When to Use Alternative |
|---|---|---|
| DuckDB SQL over snapshots | Polars, pandas, Arrow compute, or a new Go dataframe library | Only if DuckDB demonstrably cannot express a required comparison or benchmark constraint. Current requirements are directly relational and existing execution already owns memory/spill/cancellation. |
| Findings in Parquet + metadata in SQLite | Dedicated findings SQLite tables/database | Use dedicated tables later if cross-run finding search, retention queries, or historical trends become a first-class requirement. That is explicitly outside this milestone. |
| Existing report/template/export code | Add a reporting library or client-side report renderer | Use a library only if future reports require charts/interactivity that the current self-contained HTML contract cannot support. v0.3 needs portable static artifacts. |
| Existing virtualized React grid | TanStack Table, AG Grid, MUI Data Grid, or another full data-grid package | Consider one only if the existing grid cannot support compare-specific pinned/paired columns after a focused prototype. It would add bundle size, styling/integration work, and duplicate server-side paging behavior. |
| SQL-generated compare plan | Go row-by-row maps/slices | Use in-memory Go only for small control-plane validation or formatting. It is the wrong default for 100k+ records and risks desktop/CLI divergence. |

## What NOT to Use

| Avoid | Why | Use Instead |
|---|---|---|
| A second execution engine (`pandas`, Polars, custom Go dataframe) | Duplicates type/null/tolerance semantics, memory management, and desktop/CLI behavior; undermines the existing DuckDB benchmark path. | DuckDB SQL through `src/backend/duckdb`. |
| A new findings database or embedded analytics store | Creates another persistence/lifecycle boundary and complicates immutable snapshots, backup, GC, and replay. | Parquet findings/traces plus existing SQLite run metadata. |
| Client-side full-result diffing | Breaks bounded UI/resource guarantees and will fail on 100k-record results. | Server-side DuckDB classification with paged findings/source-row APIs. |
| A generic diff/merge library | It will not understand Datamancer key mappings, transforms, numeric tolerances, typed nulls, provenance, or workflow steps. | A dedicated SQL compare compiler with explicit domain contracts and tests. |
| Unbounded HTML or JSON embedding of all findings | Produces huge, slow artifacts and can expose more source data than intended. | Summary + bounded HTML sample; stream complete CSV/JSON from DuckDB when explicitly requested. |
| Row positions based solely on current Parquet scan order | Row references can become unstable after rewrites/materialization, breaking drill-through and traceability. | Stable internal source-row identity captured with snapshots or a persisted deterministic identity mapping. |
| New CI/exit-code framework | Conflicts with existing `run`, data-check exit code 3, and machine-readable result behavior. | Reuse existing run outcome and configurable check/fail-on-discrepancy policy. |

## Stack Patterns by Variant

**If findings are below the bounded interactive page size:**
- Query them directly from the findings Parquet artifact with DuckDB.
- Return typed rows and summary metadata through the existing server API.
- Because this preserves one path without unnecessary materialization in Go.

**If findings are large or exported in full:**
- Stream DuckDB result rows to CSV/JSON and keep the browser paged.
- Use the existing memory/spill budget and cancellation handling.
- Because 100k records is a benchmark target, not a reason to load all values into the UI.

**If value tracing is enabled:**
- Materialize trace records only for compared fields/findings (or on an explicit trace mode), keyed to stable finding/source IDs.
- Because tracing every value through every step can multiply storage substantially and is not needed for ordinary runs.

## Version Compatibility

| Package / component | Compatible with | Notes |
|---|---|---|
| `go-duckdb v1.8.5` | Go `1.26.12`, existing DuckDB store/budget/snapshot code | Repository baseline; external currency and future API compatibility were not verified. Keep compare SQL within features already used by the codebase and add integration tests. |
| `modernc.org/sqlite v1.64.0` | Existing schema version 6 and single-connection WAL store | Prefer additive migrations and existing JSON persistence conventions; no separate SQLite connection for findings. External currency was not verified. |
| React `19.3.1` + Zustand `5.1.0` | `@tanstack/react-virtual ^3.13.24`, existing UI build | Reuse current virtualization and API/store patterns. Package versions are repository-pinned; no external compatibility check was available. |
| Tauri `2.x` (`@tauri-apps/api ^2.1.0`) | Existing authenticated loopback Go server | No compare-specific Tauri plugin is required; routes remain backend-owned. |

## Sources

- `/home/jake/workspace/refinery/.planning/PROJECT.md` — v0.3 compare scope, constraints, and no-web research instruction.
- `/home/jake/workspace/refinery/docs/architecture/overview.md` — existing Go/DuckDB/SQLite/Parquet/Tauri/React boundaries and resource invariants.
- `/home/jake/workspace/refinery/go.mod` — pinned Go dependencies and versions.
- `/home/jake/workspace/refinery/src/ui/package.json` — existing React, Zustand, virtualization, testing, and Tauri packages.
- `src/backend/workflow/plan.go` — deterministic saved-step compilation and named-reference input rules.
- `src/backend/duckdb/combine.go`, `sqlstep.go` — existing SQL relation construction, snapshot joins, validation, sandboxing, and DuckDB integration points.
- `src/backend/domain/run.go`, `src/backend/store/store.go` — run/artifact/provenance model and SQLite schema version 6.
- `src/backend/report/report.go`, `src/backend/server/handlers_report.go` — self-contained HTML report extension points.
- `src/ui/src/views/GridView.tsx`, `src/ui/src/views/grid/useGridQuery.ts` — existing virtualized, bounded, server-backed grid patterns.

---
*Stack research for: Datamancer v0.3 Compare*
*Researched: 2026-12-16*
