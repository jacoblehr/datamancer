# Refinery revival

## Target

A dependable local workbench for recurring CSV/XLSX cleanup:
**import → inspect → preview → commit → export → rerun on next month's file.**

The original README describes a broader intended product. It is not a release-readiness checklist.

## Milestone 1: trustworthy dataset lifecycle

Implemented and covered by backend integration tests:

- CSV imports capture private Parquet snapshots; later source-file edits/deletion do not change the imported dataset.
- Grid paging continues to read snapshots through DuckDB, without sending entire datasets to the frontend.
- Profiling, transform preview/commit, export, and workflow execution share a row-loading boundary.
- Previews read at most 1,000 rows (100 by default), without materializing the entire CSV in Go.
- Commits and workflow outputs are persisted before success is returned. Materialized rows currently use SQLite JSON storage, including exact integer decoding on reload.
- Inputs and outputs survive cache eviction and restart. Empty results remain empty; missing snapshots fail instead of silently returning empty or newer source data.
- Transformation results retain project association and lineage; workflow intermediates are persisted as well.
- Workflow runs use the complete transform spec, including multi-column operations and output-column names.
- Identity runs publish a new dataset; multiple-input runs fail explicitly until a merge model exists.
- SQLite metadata access is serialized with WAL and a busy timeout so scheduler/event writes do not intermittently fail with `SQLITE_BUSY`. Scheduled-run responses are copied before background execution mutates run state.
- `npm run dev` and `npm run build` rebuild the native Go sidecar before invoking Tauri. `make go-build` is available independently.

### Storage and compatibility

Default data directory: `~/.refinery`, overridable with `REFINERY_DATA_DIR`.

- `refinery.db`: metadata, workflows, runs, profiles, and materialized dataset rows.
- `datasets/<hashed-id>.parquet`: captured CSV/Parquet inputs, canonical bound inputs, and disk-backed transform results, read lazily by DuckDB.

Stop the app, then back up **the entire directory**, not just the SQLite file (WAL side files may also be present). Preserve snapshot paths when relocating an existing installation; automatic relocation is not implemented yet. The metadata schema is versioned (`PRAGMA user_version`) with no migrations: a data directory from another version is refused at startup, so move it aside to start fresh. Datasets are restored only from their snapshot or stored rows, never re-read from the original source file.

Private snapshot directories/files use restrictive permissions on systems that support them. Row loading fails on missing snapshots instead of falling back to possibly changed source files.

The common CSV/Parquet path now executes supported transforms and bindings inside DuckDB and streams exports (see milestone 2B below). Other operations use a size-limited Go fallback. Snapshot creation scans the input and consumes disk space; imports are not instant lazy references to mutable external files. This is **not unlimited-file-size execution** or a hard process-memory sandbox.

The existing inline grid cell-editing endpoint is not part of this verified immutable cleanup path. Use workflow transforms for persistent changes.

### Verification

```bash
go test ./...
go test -race ./...
go vet ./...
npm test
npm run lint
npm run build --workspace=src/ui
cargo check --workspace
```

Focused lifecycle regressions:

```bash
go test ./src/backend/server ./src/backend/store -count=1
```

### Manual smoke test

```bash
npm install
go mod download
npm run dev
```

The script builds the native sidecar using the Rust host triple. Go with CGO, a native C/C++ toolchain, Rust, and the platform's Tauri prerequisites are required. Cross-compilation and installer releases are not yet configured.

1. Import `examples/monthly-customers.csv` into a project.
2. Profile it: inspect whitespace and the invalid email address.
3. Add a transform to trim `name`, preview, then commit.
4. Export CSV. Confirm all four records remain and names are trimmed.
5. Close and reopen the app. Open the cleaned dataset and export again.
6. Save the workflow for later rerun testing.

Automated tests exercise the backend endpoints. Desktop interaction and installer packaging still need manual verification.

## Milestone 2A: safe recurring-file replay — implemented

- The first schema-binding request (or first direct run) captures a single input contract atomically. Later files cannot silently replace that baseline. All initially captured columns are required by default.
- Exact/case-insensitive names and declared aliases can bind automatically. Every fuzzy match requires review; ambiguous names are never selected arbitrarily. Optional omissions become null-filled canonical columns.
- Type changes block execution rather than silently casting data. Integer input may satisfy a float contract; otherwise concrete types must match. Unknown/unconstrained contract types accept any input type.
- Manual mappings are revalidated server-side, including source existence, required fields, type compatibility, duplicate mappings, reused sources, and rename collisions. Input rows are renamed simultaneously, preserving unrelated columns without overwrites.
- Approvals belong to a captured dataset ID and input-contract ID. A stale approval or an incorrect input key fails. The validated mapping is saved with the run for inspection.
- The supported runner compiles every enabled saved step before execution and sorts by position (stable array order for ties). Only transformation steps are supported. Other enabled step types fail explicitly; disabled unsupported steps are ignored. (The experimental graph engine was later removed; see ROADMAP.md phase 3.)
- Frontend binding failures block Run. Mapping edits are validated again before submission. Review state belongs to the view's selected input, not a shared global approval.
- The selected original input stays separate from the run output. Run again uses that original input; the result toolbar toggles between input/output views, and export follows the displayed dataset.
- Monthly CSV fixtures cover changed headers, approvals, type/missing-column failures, unsupported plans, restart, and deterministic reference exports. Sequential preview/commit results agree with the full run for these small fixtures.

### Try a recurring-file cycle

1. Open a workflow and select `examples/monthly-customers.csv` as its input.
2. Add a `trim` transformation for `name`, then run it once. The first binding captures the original schema.
3. Select `examples/monthly-customers-next.csv` using the workflow's import/input selector.
4. Click Run. Schema review blocks the renamed `name` column. Choose `customer_name` in its source dropdown, then **Validate & Run**.
5. Export the output. It should use the original canonical `name` header with trimmed values and all three records.
6. Click Run again: the source remains the selected new file, not the already-cleaned output. For non-idempotent recipes this distinction matters.

Contracts (required/optional fields, types, aliases) are currently editable through workflow JSON/YAML/API, not a dedicated contract editor. The first baseline must come from a representative original file. Existing workflows that have never captured a contract cannot infer their historical schema automatically.

### API contract

`POST /bind` accepts `{ workflowId, datasetId }` and returns an input binding with `datasetId`, `contractId`, mappings, status, and any problems. To review edits, send the same IDs plus `columnMappings` (only expected/actual names are trusted). A valid edit becomes `ready`; missing/type/collision problems remain `blocked`.

`POST /workflows/{id}/run` accepts `{ inputFiles: { [contractId]: datasetId }, binding? }`. Passing a reviewed binding is explicit approval; omitting it permits only automatic ready mappings. Reuse the captured dataset ID, not the original path, when submitting a reviewed approval. Direct file-path runs without approval remain possible for exact/alias-ready schemas.

## Milestone 2B: bounded common cleanup path — implemented

### Supported disk-backed execution

- CSV and Parquet imports are captured as private snapshots, without materializing their rows in Go.
- Approved schema mappings project canonical column names inside DuckDB, including optional-null columns.
- `trim`, `lowercase`, `uppercase`, `replace`, `fill_null`, `map_enum`, `validate_email`, `extract_domain`, `parse_boolean`, `slice_rows`, `dedup_rows`, `sort_rows`, `filter_rows` and `derived` have a DuckDB path. Since phase 3 every transform operation is disk-backed except derived steps with expressions the DSL compiler rejects (see ROADMAP.md). Each committed result is a durable Parquet snapshot with no cached Go row array.
- Cell operations run as native SQL on text, integer and boolean columns (whose text matches Go's `fmt.Sprint`); float, DECIMAL, date and JSON columns, `parse_date` and `parse_json` run Go's own cell function inside DuckDB through scalar UDFs. Unicode case conversion runs in SQL for all values (a test pins DuckDB's case tables to Go's for every code point). Unsupported cases use the bounded fallback or fail explicitly—never an unbounded automatic retry.
- Null handling, Unicode whitespace trimming, simultaneous column replacements, ordering, and dedup first/last behavior have SQL/Go parity fixtures. Dedup keys were also corrected so delimiter-containing tuples and literal `<nil>` strings cannot cause unrelated rows to disappear.
- CSV export scans one SQL row at a time and retains the existing Go value formatting. XLSX uses Excelize's streaming worksheet writer. Parquet export stays inside DuckDB. Disk-backed exports publish atomically, preserving an existing destination on cancellation/error; managed snapshot destinations are refused.
- Grid paging reads immutable files directly, so cache-view eviction cannot invalidate queries or make undo return an empty metadata-only table.

### Resource policy

| Area | Default budget |
|---|---|
| Shared DuckDB engine | 256 MB engine memory setting, two execution threads, one active connection |
| DuckDB scratch/spill | 1 GB per engine instance in a private temporary directory |
| HTTP work | Two admitted requests at a time; two-minute cooperative deadline including waiting |
| Scheduled workflow | Two-minute cooperative deadline, respecting earlier cancellation |
| Full Go fallback / materialized import | 50,000 rows, 1,024 columns, 1,000,000 cells, 16 MiB encoded row values |
| Go file-parser preflight | 16 MiB file size; XLSX ZIP expansion capped at 64 MiB |
| Dataset cache | At most 20 entries and approximately 128 MiB weighted materialized content |
| Undo cache | Up to five minutes, 20 entries / approximately 128 MiB weighted content; evicts older/expired entries |
| Preview / grid page | Up to 1,000 rows plus cell/value budgets; oversized pages fail rather than flooding the frontend |

DuckDB's `memory_limit` is **not a process RSS ceiling**. Go objects, drivers, parsing, serialization, concurrent background work and library allocations add overhead. Limits are cooperative safeguards, not an OS-level memory/security sandbox. Stored SQLite row blobs are size-checked before restoration. Oversized or unsupported fallback work returns HTTP 413 / a failed run instead of loading all rows. CSV/XLSX/SQL fallback readers enforce row/cell/value budgets; CSV and XLSX iterate rows rather than collecting every record first.

The 1 GB spill limit does **not** cap durable snapshots, exports, or total application disk usage. Each persisted step can create another full snapshot. Graceful DuckDB close removes its spill directory; abrupt process termination can leave temporary directories. Snapshot quotas, cleanup and graceful sidecar lifecycle management remain release-hardening work.

### Profiling scope

Large datasets use a clearly labeled **first-N sample**, normally up to 1,000 rows, rather than an unbounded full Go profile. API responses include `sampled`, `sampleRows`, and `totalRows`; the UI warns that every statistic, issue, duplicate count and candidate key describes the sample only. First rows are not a representative/random sample and cannot establish full-file quality. Even previews/samples can fail if individual values or schemas exceed budgets. Exact full-dataset SQL profiling remains outstanding.

### Verification added

Integration tests process **50,001 rows**—above the Go fallback cap—through commit, profile sampling, CSV/XLSX/Parquet export, Parquet reimport, and schema-bound workflow execution, asserting cached datasets contain no materialized row arrays. Tests also cover explicit unsupported-operation failure, cancellation preserving exports, spill cleanup, byte-limited pages, weighted caches, undo after view eviction, and request admission budgets. An active-query deadline test checks interruption and subsequent connection usability.

### Still outstanding

- ~~Graph execution is not unified with saved steps.~~ Resolved: the graph engine was removed (ROADMAP.md phase 3). Scripting, export, visual, analysis, and import-marker steps are not executed by the runner.
- Preview samples are not global equivalence guarantees: sorting/filtering/deduplication across a larger full file may differ from a first-N-row preview. A workflow-level full-data preview/diff contract is still needed.
- Statistical drift (null-rate/distribution/enum changes) is not yet compared across runs; this slice enforces schema names and types.
- Define an explicit multi-input/merge model before re-enabling multiple inputs.
- Derived steps with expressions the DSL compiler rejects still use the bounded Go path. Exact full-data profiling is outstanding.
- Replace mutable inline cell edits with persistent, replayable steps.

## Milestone 3: usable local release

Superseded by the phased plan in [ROADMAP.md](ROADMAP.md).

- Choose one real recurring workflow and run several actual input cycles.
- Hide or mark unfinished scripting, HTTP enrichment, and advanced graph capabilities.
- Add CI, select a license, stop tracking generated binaries, and package for the primary operating system.
- Authenticate local IPC, harden process lifecycle/error reporting, and document recovery/backup.
- Add snapshot garbage collection, portable data-directory migration, and disk-space management.
- Add a headless recipe runner only after desktop and engine execution share the same verified path.
