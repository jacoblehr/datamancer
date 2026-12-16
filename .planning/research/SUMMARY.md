# Project Research Summary

**Project:** Datamancer v0.3 Compare
**Domain:** Local-first dataset comparison and migration reconciliation in an existing workflow workbench
**Researched:** 2026-12-16
**Confidence:** HIGH

## Executive Summary

Datamancer should implement Compare as a validated `workflow.v1` step in the existing ordered-step Go/DuckDB runner. The desktop app and headless CLI must compile the same typed compare contract, execute the same DuckDB SQL, publish the same immutable findings artifact, and consume the same summary, reports, exit status, and trace metadata. No new runtime dependency, execution engine, findings database, DAG editor, or recipe format is warranted.

The core design is a dedicated compare compiler over immutable snapshots: explicit positional composite-key mappings, field transforms, typed equality, null and timezone policies, numeric tolerances, duplicate profiling before matching, and stable source row identity. Findings and traces belong in Parquet-backed artifacts; SQLite run metadata should retain only compact summaries and references. The main risks are semantic ambiguity and scale: SQL NULL behavior, duplicate-key join explosions, unsafe coercion/tolerance arithmetic, unstable row identity/order, unbounded reports/UI payloads, and desktop/CLI drift. Address these with a contract-first Phase 24, canonical findings/report contracts in Phase 25, resource/parity hardening in Phase 26, and trace design in Phase 27.

## Key Findings

### Recommended Stack

Use the existing Go, DuckDB, SQLite, immutable Parquet, Tauri, React, Zustand, and TanStack Virtual stack without new runtime packages. DuckDB is sufficient for duplicate detection, composite-key matching, typed comparisons, tolerances, and findings materialization; a second dataframe or diff engine would duplicate semantics and threaten parity. Extend existing exporter/report paths and the current virtualized grid rather than adding a reporting framework or generic data-grid package.

**Core technologies:**
- **DuckDB SQL / existing `go-duckdb`:** compare and trace relations — supports full outer comparison, window/group operations, typed expressions, spill/resource controls, and the shared execution path.
- **Immutable Parquet snapshots:** findings and trace artifacts — scalable, pageable, exportable, and compatible with existing snapshot lifecycle and retention.
- **SQLite run metadata:** compact summaries, policies, provenance, and artifact references — keeps run listing bounded without creating a findings database.
- **Go standard library and existing exporter/report packages:** CSV/JSON/HTML serialization and exit-code integration — preserves self-contained offline reports and existing CLI contracts.
- **Existing React/Tauri/Zustand/TanStack Virtual UI:** bounded findings pages, side-by-side diff highlighting, and drill-through — reuses current server-backed grid patterns.

### Expected Features

The milestone must deliver a deterministic two-input compare step with positional composite keys, explicit key normalization, typed field mappings/transforms, null semantics, numeric absolute/relative tolerances, date/timezone policies, duplicate classification, stable categories (`match`, `value_discrepancy`, `missing`, `unexpected`, `duplicate_key`), canonical findings, summary counts, CSV/JSON/HTML reports, CI exit behavior, desktop diff investigation, edit-and-rerun, value trace, and a deterministic 100k-record benchmark/example.

**Must have (table stakes):**
- **Compare recipe and canonical semantics** — repeatable YAML workflow step for differently structured inputs.
- **Duplicate/null-safe keyed comparison** — classify invalid identity before value comparison; never arbitrarily pair duplicates.
- **Typed mappings, transforms, and tolerances** — preserve exact decimals and text IDs; make normalization and coercion explicit.
- **Findings, summaries, reports, and CI status** — one backend finding model consumed by CLI, UI, CSV/JSON/HTML, and exit codes.
- **Diff investigation loop** — bounded side-by-side UI, source-row drill-through, trace, and recipe edit/rerun.
- **100k benchmark/example** — prove runtime, memory, detection accuracy, repeatability, and defect coverage.

**Should have (competitive):**
- **Transformation-aware value trace** — explains original, intermediate, expected, actual, and failing rule.
- **Explainable normalization/tolerance** — shows raw and normalized values, effective tolerance, and timezone/type decisions.
- **Fast large-result drill-through** — server paging, stable ordering, filters, and lazy source/trace queries.
- **Actionable provenance** — input fingerprints, recipe/policy, run identity, source row IDs, and artifact references.

**Defer (v2+):**
- **Historical baselines/trends, approvals, exception management, and aggregate reconciliation** — valuable after row-level comparison is validated and explicitly outside this milestone.
- **Database-native/incremental comparison and hosted collaboration** — conflict with current local-first/connector scope.
- **Fuzzy/probabilistic matching or AI discrepancy explanations** — require an auditable candidate-review model and must not destabilize CI categories.

### Architecture Approach

Keep one persisted ordered primary pipeline. A compare step consumes the current primary dataset plus one named reference input, optionally applies a bounded inline ordered `reference_steps` list to the reference side, and produces a findings dataset as its step output. This preserves the no-DAG constraint and avoids referenced recipes. The runner should profile duplicate keys, generate a dedicated compare relation, materialize findings/traces as immutable artifacts, store summary/provenance in the run, and expose bounded findings/source/trace APIs. The UI renders backend classifications; it must not recalculate comparison semantics.

**Major components:**
1. **Typed workflow/recipe contract:** `OpCompare`, `CompareSpec`, mapping/policy validation, named input binding, and bounded reference-step validation in `workflow.v1`.
2. **DuckDB compare engine:** stable row identity, normalized key groups, duplicate-safe matching, typed field comparisons, tolerance rules, findings and trace relations.
3. **Runner and persistence integration:** compare execution in the shared server/headless path, immutable findings artifacts, compact `CompareResult`, retention roots, replay/provenance, and check-failure policy.
4. **Report/API boundary:** streamed CSV/JSON, bounded self-contained HTML, summary/findings/source-row/trace endpoints, stable keyset pagination.
5. **Desktop compare experience:** editor, summary, virtualized diff grid, cell highlights, drill-through, trace panel, and edit-and-rerun using existing workflow/run stores.
6. **Benchmark and hardening:** independent defect oracle, 100k fixture, resource/cancellation/retention tests, deterministic exports, and desktop/CLI parity tests.

### Critical Pitfalls

1. **SQL NULL and typed-value semantics:** define explicit key/value policies; default null-bearing keys to invalid/duplicate evidence, preserve null versus empty string, and test exact decimal/text/date behavior before implementation.
2. **Duplicate-key Cartesian joins:** profile both sides and classify duplicate groups before any full outer join; emit bounded duplicate findings with all relevant row references rather than multiplying rows.
3. **Unsafe coercion, tolerance, and timezone rules:** require explicit canonical types/transforms, preserve decimals, specify absolute/relative tolerance boundaries and naive timestamp policy, and report effective rules in findings.
4. **Unstable identity/order and ambiguous schemas:** add stable side-qualified source row IDs, explicit field identities, total finding ordering, and byte-stability tests; never use scan position or generated join aliases as durable identity.
5. **Unbounded artifacts and semantic drift:** keep findings in Parquet, stream full exports, bound HTML/UI payloads with suppression metadata, and route desktop and CLI through the same backend comparator and exit mapping.

## Implications for Roadmap

Based on research, suggested phase structure:

### Phase 24: Compare Contract and Core Engine
**Rationale:** Every downstream feature depends on unambiguous identity, type, null, tolerance, duplicate, and output semantics. Establish the contract before reports or UI so all consumers share one result model.
**Delivers:** Typed `CompareSpec` in `workflow.v1`; named two-input binding; bounded inline reference steps; stable source row identity; dedicated DuckDB compare SQL; duplicate-safe classification; canonical findings and summary fixtures.
**Addresses:** Compare step, composite keys, field transforms, typed equality, null/tolerance/timezone policies, duplicate categories, and canonical findings.
**Avoids:** NULL misclassification, Cartesian duplicate explosions, unsafe coercion, column collisions, row-position identity, and desktop/CLI divergence.

### Phase 25: Findings, Reports, CI, and Backend Query Contracts
**Rationale:** Once findings are authoritative, make them durable and consumable consistently by automation and future UI. Report and summary semantics must be fixed before visual presentation.
**Delivers:** Parquet findings/trace artifact references, compact run `CompareResult`, summary count invariants, deterministic ordering/keyset pagination, CSV/JSON streaming, bounded HTML, report provenance, compare check policy, and existing exit-code integration.
**Uses:** Existing DuckDB/Parquet artifact lifecycle, SQLite run metadata, exporter/report packages, and headless command path.
**Implements:** Findings/report boundary, retention roots, replay behavior, bounded findings/source APIs, and machine-readable contracts.
**Avoids:** Wrong discrepancy units, nondeterministic exports, unbounded JSON/HTML, findings lost on exit 3, and report/UI semantics diverging from the engine.

### Phase 26: Desktop Compare View and Investigation Loop
**Rationale:** The desktop experience should be built against stable findings and API contracts, not invent its own comparison logic. This phase closes the user loop from discrepancy to recipe correction.
**Delivers:** Compare step editor, summary screen, paged side-by-side diff grid, cell-level highlights, category/filter navigation, source-row drill-through, and edit-and-rerun while preserving immutable prior runs.
**Uses:** Existing React/Tauri routes, Zustand lifecycle state, GridView/useGridQuery/TanStack Virtual, and shared run APIs.
**Implements:** Desktop compare UI and finding-oriented workflow loop.
**Avoids:** Client-side full-result diffing, unstable row navigation, giant React state, and UI-side status arithmetic.

### Phase 27: Value Trace, Benchmark, and Release Hardening
**Rationale:** Trace requires retained snapshots and stable IDs; benchmark and parity validation need the complete execution/report/UI surface. Put these after the core contracts, then use them as the milestone gate.
**Delivers:** Lazy value trace across retained step snapshots, original/intermediate/expected/actual/rule display, deterministic 100k example/benchmark with independent oracle, peak memory/temp-disk/cancellation measurements, report golden tests, replay/retention tests, and desktop/CLI parity matrix.
**Uses:** Stable row/field IDs, `Run.StepDatasetIDs`, DuckDB resource controls, existing test infrastructure, and benchmark path identical to production execution.
**Implements:** Trace panel/backend and benchmark acceptance evidence.
**Avoids:** Per-cell re-execution, lineage leakage, memory/spill failures, incomplete trace claims, and release-time desktop/CLI drift.

### Phase Ordering Rationale

- Contract and row identity precede execution because duplicate, null, type, tolerance, and trace semantics cannot safely be inferred from SQL joins or display values.
- The findings artifact and report/CI contract precede the UI so CLI, reports, and desktop consume one canonical model; the UI remains presentation and investigation, not a second engine.
- Trace follows retained snapshot/identity design, while benchmark hardening follows the real compare path and artifact lifecycle rather than a benchmark-only implementation.
- The sequence respects the existing ordered-step model, `workflow.v1` YAML recipes, immutable snapshots, and one shared desktop/CLI execution path; it introduces no internal DAG or graph editor.

### Research Flags

Phases likely needing deeper research during planning:
- **Phase 24:** DuckDB SQL plan shape, row-identity propagation through existing operations, exact decimal/timestamp semantics, and recipe validation boundaries need focused implementation research and adversarial fixtures.
- **Phase 25:** Existing report/export/exit-code behavior and artifact retention need repository-specific integration validation, especially streaming and failure publication semantics.
- **Phase 27:** Benchmark methodology, DuckDB memory/spill behavior, cancellation cleanup, trace retention, and independent oracle design need measurement rather than assumption.

Phases with standard patterns (skip research-phase):
- **Phase 26:** Bounded server-backed React grid, Tauri route reuse, and edit/rerun state flow follow established project patterns once Phase 25 APIs are stable; a UI design/spec pass may still be useful, but broad domain research is unnecessary.

## Confidence Assessment

| Area | Confidence | Notes |
|---|---|---|
| Stack | HIGH | Repository inspection strongly supports reuse of Go/DuckDB/SQLite/Parquet/Tauri/React; exact dependency currency was not externally verified. |
| Features | MEDIUM | Multiple established comparison and data-quality patterns agree, but detailed semantics and priority need validation against Datamancer users and current roadmap acceptance. |
| Architecture | HIGH | Recommendations align with the existing ordered runner, named inputs, immutable snapshots, artifact model, and explicit no-DAG constraint. |
| Pitfalls | HIGH | Risks are grounded in current join/report/headless implementation details and standard SQL/reconciliation failure modes. |

**Overall confidence:** HIGH for direction and phase dependencies; MEDIUM for final user-facing semantics and performance thresholds.

### Gaps to Address

- **Exact compare YAML shape and backward-compatible validation errors:** settle during Phase 24 with representative recipes and machine-readable CLI expectations.
- **Stable row-ID propagation through row-removing joins/aggregates:** inspect each existing operation; define many-to-one provenance or explicitly mark trace unavailable rather than fabricate identity.
- **Findings cardinality and export envelope:** decide whether field findings and record findings are separate rows/relations, then lock summary denominators and truncation behavior in Phase 25.
- **Timestamp policy and supported type matrix:** validate against real migration fixtures, especially naive timestamps, DST boundaries, Unicode text, and exact decimals.
- **Performance/resource thresholds:** establish benchmark baselines and acceptable peak memory/temp-disk/cancellation behavior in Phase 27 using the production runner.
- **Report data exposure policy:** confirm local report redaction and CSV formula-injection handling before broad report sharing.

## Sources

### Primary (HIGH confidence)
- `/home/jake/workspace/refinery/.planning/PROJECT.md` — milestone scope, validated capabilities, no-DAG constraint, `workflow.v1`, immutable snapshots, and shared execution path.
- `/home/jake/workspace/refinery/.planning/research/STACK.md` — repository-aligned stack and integration recommendations.
- `/home/jake/workspace/refinery/.planning/research/ARCHITECTURE.md` — component boundaries, data flow, and build order.
- `/home/jake/workspace/refinery/.planning/research/PITFALLS.md` — implementation-specific semantic, scaling, security, and parity risks.
- `/home/jake/workspace/refinery/docs/architecture/overview.md`, `docs/ROADMAP.md`, and referenced backend/UI files — existing system contracts and phase intent.

### Secondary (MEDIUM confidence)
- `/home/jake/workspace/refinery/.planning/research/FEATURES.md` — comparison product landscape, table stakes, differentiators, and deferred features based on established tools and workflows.
- datacompy, Datafold/data-diff, Great Expectations, Soda, dbt audit patterns, table-comparison tools, and financial reconciliation workflows — comparative feature and semantics patterns; exact behavior requires validation.

### Tertiary (LOW confidence)
- None material; dependency version currency and external competitor details were not independently verified due to no web access.

---
*Research completed: 2026-12-16*
*Ready for roadmap: yes*
