# Pitfalls Research

**Domain:** Dataset comparison/reconciliation in Datamancer's local-first Go/DuckDB workbench
**Researched:** 2026-12-16
**Confidence:** HIGH

This research is specific to adding the v0.3 Compare milestone to the existing shared runner, immutable snapshots, `workflow.v1` recipes, DuckDB execution, Tauri/React UI, and headless CLI. The current join implementation is useful precedent but is not a comparison engine: `src/backend/duckdb/combine.go` uses SQL equality, supports only inner/left joins, excludes right-side key columns, checks repeated reference keys separately, and orders by generated scan row numbers. Comparison must make these semantics explicit rather than inheriting them accidentally.

## Critical Pitfalls

### Pitfall 1: Treating SQL NULL semantics as comparison semantics

**What goes wrong:**

A SQL equality predicate does not match `NULL` to `NULL`, so two records whose key is absent become two unmatched records instead of one matched record. Value comparison also collapses several distinct states unless it distinguishes `NULL`, empty text, whitespace, and an actual value. The current `combineSQL` comment explicitly says null keys never match, and `RepeatedKeys` excludes rows with null key components; copying those rules into `compare` silently misclassifies data.

**Why it happens:**

Developers start with `l.key = r.key` and `IS DISTINCT FROM`-style expressions without first deciding whether null keys are invalid, equal, or always unmatched. SQL three-valued logic is easy to confuse with reconciliation policy.

**How to avoid:**

Define key and value policies in the recipe contract. Prefer rejecting null composite keys as duplicate/invalid-key findings unless the user explicitly selects a null-safe key policy. For values, classify `both null`, `left null`, `right null`, and `both non-null but different` separately, and test empty strings independently. Make the policy part of the normalized compare spec and report it.

**Warning signs:**

A fixture with `(id=NULL)` on both sides produces two missing/unexpected findings; summaries change when empty fields are imported; the UI displays null and blank as the same value; duplicate-key counts omit null-bearing keys.

**Phase to address:**

Phase 24 — compare contract and key/value semantics, before the DuckDB execution plan or UI.

---

### Pitfall 2: Letting duplicate keys multiply a FULL OUTER JOIN

**What goes wrong:**

A many-to-many key produces the Cartesian product for that key. One left row and three right rows become three joined rows; three by four become twelve. Findings then overstate discrepancies, source-row drill-through becomes ambiguous, and a 100k-record benchmark can unexpectedly become millions of rows.

**Why it happens:**

A full outer join is a convenient way to expose missing and unexpected rows, but it does not express reconciliation cardinality. Existing `checkJoinReference` protects the older lookup join only for the reference side and allows `matches: many`; it cannot be assumed to solve two-sided comparison duplicates.

**How to avoid:**

Profile both sides before joining. Materialize key groups and classify duplicate keys before value matching. Use an explicit cardinality policy (`one-to-one`, possibly deterministic one-to-many matching later), and never let an unconstrained full join generate the findings relation. For duplicate groups, emit bounded duplicate-key findings containing counts and representative/source row IDs, not a Cartesian expansion.

**Warning signs:**

Joined row count exceeds either input by orders of magnitude; a single key has repeated cell discrepancies; memory rises superlinearly with duplicate count; result ordering changes after a planner/version change.

**Phase to address:**

Phase 24 — compare engine/cardinality design, with adversarial duplicate fixtures.

---

### Pitfall 3: Comparing incompatible representations instead of canonical values

**What goes wrong:**

A decimal amount compared as `DECIMAL` on one side and `DOUBLE` on the other can differ due only to binary representation. Text IDs such as `00123` can be coerced to `123`, while trailing whitespace, case differences, Unicode composed/decomposed forms, and invisible characters create false discrepancies. Composite keys become especially fragile when each component has different normalization.

**Why it happens:**

DuckDB can implicitly cast expressions, and import inference intentionally keeps text IDs as text and exact decimals as decimals. A comparison implementation that relies on join-time coercion bypasses those project guarantees and hides the user's actual mapping/transform choice.

**How to avoid:**

Require field mappings to declare or compile a canonical comparison type and transform pipeline. Preserve raw values for display, but compare normalized values with explicit rules: exact decimal arithmetic for decimal/numeric fields, text normalization options for IDs, and no numeric coercion of text identifiers by default. Record the type, transform, collation/normalization, and formatting used in every finding.

**Warning signs:**

Leading-zero IDs disappear after import or compare; `10.10` and `10.1` display inconsistently; equal-looking Unicode strings compare unequal; a recipe succeeds only when source column order or inferred types happen to match.

**Phase to address:**

Phase 24 — field mapping/type contract; Phase 25 must verify it through findings and exports.

---

### Pitfall 4: Implementing float tolerances with unsafe arithmetic

**What goes wrong:**

A tolerance rule can fail at boundaries due to binary rounding, use an absolute tolerance where a relative tolerance is intended, mishandle negative values, or treat NaN/infinity as ordinary numbers. Comparing rounded display strings also creates false matches and false discrepancies. Decimal values may be converted to float merely because the tolerance code accepts `float64`.

**Why it happens:**

`abs(actual-expected) <= tolerance` looks sufficient, but tolerance is a domain rule, not just a numeric expression. The implementation often lacks a documented precedence between absolute and relative tolerance.

**How to avoid:**

Define exact semantics: absolute, relative, or both; zero/reference behavior; negative tolerance rejection; scale and rounding; NaN/infinity handling. Keep DECIMAL arithmetic in DuckDB or use exact decimal operations, and use a stable boundary test suite with values just below, at, and just above tolerance. Report the observed delta and applied tolerance.

**Warning signs:**

The same values classify differently between CLI and desktop; a value exactly at tolerance flips status; currency comparisons vary by CPU/platform; a tolerance makes null/non-null values match.

**Phase to address:**

Phase 24 — comparison semantics; Phase 26 — benchmark and cross-run parity tests.

---

### Pitfall 5: Comparing dates and timestamps without an explicit timezone policy

**What goes wrong:**

A timestamp with an offset, a naive local timestamp, and a DuckDB timestamp type can represent different instants while rendering similarly. Daylight-saving transitions can shift records across dates. Date-only fields may be incorrectly converted to midnight in the machine's local timezone.

**Why it happens:**

Importers and report formatting make values look comparable, while the source's timezone metadata is often absent. Developers normalize to the host timezone or compare formatted strings.

**How to avoid:**

Make date-only versus instant semantics explicit in field mappings. Require a timezone for naive timestamps or treat them as local wall-clock values without pretending they are instants. Normalize instants to UTC for comparison, retain original text/offset for findings, and test DST boundaries and date-only columns.

**Warning signs:**

CI and desktop disagree near midnight; failures appear only on machines in different timezones; a one-hour discrepancy is reported as a value mismatch without showing offsets.

**Phase to address:**

Phase 24 — canonicalization contract; Phase 25 — report/UI display of original and normalized values.

---

### Pitfall 6: Relying on accidental column names after joins and mappings

**What goes wrong:**

Left and right columns with the same name collide, are silently overwritten, or receive suffixes that the field mapping does not reference. The existing combine code generates `_right`, `_right_2`, etc. based on taken names, skips right key columns, and compares collisions case-insensitively for suffix allocation. Reusing this output shape for findings makes mappings brittle and makes a report's column identity unclear.

**Why it happens:**

A joined table is treated as the comparison model rather than maintaining side-qualified field identities. SQL `SELECT *` and generated aliases hide where a value originated.

**How to avoid:**

Represent fields as `(side, source column, canonical comparison name)` and generate a stable schema before execution. Never infer mapping from post-join display names. Preserve both original names and explicit aliases in findings, CSV/JSON, HTML, and trace records. Add collisions differing only by case and collisions with generated metadata names to contract tests.

**Warning signs:**

A mapping works until a new source column is added; `_right_2` appears in exported output; drill-through opens the wrong side; changing unrelated columns changes finding JSON keys.

**Phase to address:**

Phase 24 — recipe/schema design; Phase 25 — export schema contract.

---

### Pitfall 7: Assuming an outer join will fit in memory

**What goes wrong:**

Large outer joins, wide rows, high-cardinality keys, and duplicate groups can exceed the process memory budget or spill heavily to disk. The result may be slow, fail after partially materializing artifacts, or compete with immutable snapshot storage for disk space.

**Why it happens:**

Small previews hide the build-side hash table and intermediate relation costs. Existing bounded execution and snapshot protections do not automatically budget a comparison's findings, sort, and report phases.

**How to avoid:**

Profile keys and counts before the join; reject or separately handle duplicate explosions; project only required key/field columns into the compare relation; use DuckDB-friendly materialized intermediates and explicit temp-space/memory limits; stream findings to an immutable artifact instead of collecting Go rows. Benchmark 100k records with wide values and defects, including low-disk behavior and cancellation cleanup.

**Warning signs:**

Memory is flat on clean fixtures but spikes on duplicate-heavy data; temp files consume the data directory; cancellation leaves staging files; the app UI freezes while CLI appears to run.

**Phase to address:**

Phase 26 — benchmark/resource safety, but require a bounded execution design in Phase 24 before implementation is accepted.

---

### Pitfall 8: Producing nondeterministic findings and reports

**What goes wrong:**

Hash joins, parallel scans, `row_number() OVER ()`, map iteration, and filesystem/input-map ordering can change finding order between runs. CSV diffs become noisy, report hashes change, and users cannot reliably compare CI artifacts. The current code sorts some report inputs and map keys, but that discipline must extend to findings and all exports.

**Why it happens:**

Row order is mistaken for identity, and stable ordering is postponed as a presentation concern. DuckDB does not promise order without an explicit `ORDER BY`.

**How to avoid:**

Assign stable source row IDs at snapshot/import time or use a documented deterministic surrogate. Define a total finding order: category, canonical composite key, side row IDs, field name, and stable tie-breakers. Sort before every export and paginate using that key, not an offset over an unstable query. Add byte-for-byte repeatability tests for desktop, CLI, CSV, JSON, and HTML.

**Warning signs:**

Identical runs produce different CSV line order or report hashes; pagination duplicates/skips findings; golden tests fail intermittently; `row_number() OVER ()` is used as a cross-run identity.

**Phase to address:**

Phase 25 — findings/report contract; Phase 26 — repeatability and parity verification.

---

### Pitfall 9: Letting findings and reports explode to an unusable size

**What goes wrong:**

A row-per-cell discrepancy can produce millions of findings, a huge JSON/HTML report, excessive React rendering, and high memory use in `bytes.Buffer`. The current HTML report is intentionally self-contained and is rendered in memory, which is appropriate for run summaries but unsafe for an unbounded detail report.

**Why it happens:**

“Each discrepancy is a row” is interpreted as every differing cell, even when a key has dozens of bad fields. There is no limit, sampling policy, or distinction between a durable findings artifact and a human summary.

**How to avoid:**

Store findings as a queryable snapshot/table, stream CSV/JSON exports, and keep HTML bounded to summary plus paginated/sample details. Add configurable maximum findings, per-key field limits, truncation metadata, and counts of suppressed rows. Make the CLI return a useful exit status even when detail export is intentionally capped; never silently truncate.

**Warning signs:**

The desktop tab attempts to render all rows; report generation doubles memory; export time scales with HTML size rather than input size; users see “100 findings” while only 100 of millions were saved.

**Phase to address:**

Phase 25 — findings/report architecture and limits; Phase 26 — large-defect benchmark.

---

### Pitfall 10: Summarizing the wrong unit of discrepancy

**What goes wrong:**

A summary can report “1,000 discrepancies” while meaning 1,000 cells, 100 records, 80 keys, and 20 duplicate groups. Missing/unexpected rows, duplicate keys, and value discrepancies are counted inconsistently. CI thresholds then become misleading and users cannot reconcile summary numbers with the findings table.

**Why it happens:**

Existing run metrics are row-oriented (`RowsIn`, `RowsOut`, and step metrics), while comparison needs several orthogonal units. A single `count(*)` is convenient but semantically ambiguous.

**How to avoid:**

Define and label counts separately: matched keys, matched records, missing keys/rows, unexpected keys/rows, duplicate key groups/rows, discrepancy records, discrepancy cells, and suppressed findings. Include the key cardinality policy and null policy in the summary. Test invariants such as category totals and unique-key counts against hand-built fixtures.

**Warning signs:**

A one-row/two-field defect changes the same headline count as a two-row/one-field defect; duplicate findings are counted as missing plus unexpected without explanation; report totals cannot be derived from exported findings.

**Phase to address:**

Phase 25 — findings model, summary, and CI exit contract.

---

### Pitfall 11: Making value tracing a second, expensive execution engine

**What goes wrong:**

The compare view cannot explain a value because intermediate snapshots were discarded, or tracing re-runs every workflow step for every clicked cell. Tracing becomes slow, inconsistent with the original run, and expensive for repeated drill-through. OpenLineage is not enough: the existing lineage event intentionally records schemas and statistics, not cell values.

**Why it happens:**

Lineage is treated as a generic substitute for row-level provenance. Existing step outputs and run artifacts provide dataset-level provenance, but not necessarily stable row/column identity through filters, joins, and row-removing transforms.

**How to avoid:**

Design traceability with compare: stable source row IDs, side-qualified field IDs, step artifact references, and a compact provenance index for values required by findings. Capture transform expressions and intermediate values at execution time where feasible, rather than guessing later. Keep tracing separate from OpenLineage payloads so sensitive cell values are not emitted externally. Bound trace depth and show unavailable reasons explicitly.

**Warning signs:**

A trace result differs after source files change; tracing a single finding performs a full run; joins have no way to identify which duplicate source row contributed; cell values appear in lineage JSON or logs.

**Phase to address:**

Phase 27 — value tracing, after the compare findings identity/artifact model is stable.

---

### Pitfall 12: Letting desktop and CLI comparison semantics drift

**What goes wrong:**

The desktop preview uses one normalization or tolerance implementation while `RunHeadlessInputs` uses another. Exit code 3, report contents, ordering, input binding, and reference snapshot selection then disagree, undermining the project's key decision of one shared execution path.

**Why it happens:**

The UI implements convenient local filtering/highlighting, while the CLI adds a separate report query or serializer. Existing `RunHeadlessInputs` imports inputs, captures/reuses contracts, executes the shared server path, and exports artifacts; bypassing that path for compare is an attractive shortcut.

**How to avoid:**

Keep compare spec compilation, canonicalization, classification, findings storage, summary, and exit-code decisions in Go/backend code used by both modes. The React view should query findings and render them, not recalculate statuses. Add contract tests that run the same recipe through desktop APIs and headless CLI, compare summary plus ordered findings, and verify named reference input provenance.

**Warning signs:**

Preview says match but CI fails; desktop reports a different missing count; a rerun selects a stale reference approval; CLI JSON and UI JSON use different field names; a frontend test contains comparison arithmetic.

**Phase to address:**

Phase 24 — shared compare execution path; Phase 26 — explicit parity matrix and end-to-end tests.

---

## Technical Debt Patterns

| Shortcut | Immediate Benefit | Long-term Cost | When Acceptable |
|---|---|---|---|
| Reuse `combineSQL` output as the compare result | Fast first prototype | Inherits inner/left-only behavior, null-key mismatch, right-column suffixes, and duplicate-row multiplication | Only for a throwaway SQL spike; never as the persisted findings model |
| Cast all numeric values to `DOUBLE` | One tolerance implementation | Loses exact decimal behavior and creates currency boundary defects | Only for explicitly approximate scientific fields with documented semantics |
| Use current row position as source identity | No schema changes | Breaks after sorting/filtering and makes traces/reports non-reproducible | Never for persisted findings or lineage |
| Render all findings into the existing self-contained HTML buffer | Simple export integration | Memory and report-size failure on large defect sets | Acceptable only for bounded sample/detail pages with truncation metadata |
| Recalculate comparison statuses in React | Responsive local highlighting | Desktop/CLI drift and duplicated type/null rules | Never; UI may calculate presentation-only formatting |

## Integration Gotchas

| Integration | Common Mistake | Correct Approach |
|---|---|---|
| Existing DuckDB join/snapshot layer | Assume SQL join cardinality and output column aliases define reconciliation semantics | Build a compare-specific canonical relation and findings schema; use snapshots for stable side row identity |
| Importer/type inference | Re-infer or coerce imported IDs/decimals during comparison | Reuse inferred schema and require explicit mapping transforms; preserve raw text and exact decimal values |
| `workflow.v1` and named reference inputs | Add ad hoc compare configuration outside recipe compilation or bind only the primary input | Version/validate compare spec in the workflow compiler and use the same input contract/reference provenance path as `RunHeadlessInputs` |
| Server reports/exports | Append unbounded finding details to `report.Write` and `bytes.Buffer` | Keep HTML summary bounded; stream CSV/JSON from a findings artifact and expose truncation/count metadata |
| OpenLineage | Put row values and cell-level trace data into lineage events | Keep external lineage schema/statistics only; expose trace through local run artifacts with access controls |
| Tauri/React grid | Fetch and render every finding, then perform client-side sorting | Paginate a deterministically ordered backend query and use server-provided summary/statuses |

## Performance Traps

| Trap | Symptoms | Prevention | When It Breaks |
|---|---|---|---|
| Full join before duplicate profiling | Explosive row counts and hash-table memory | Profile both key sets and classify duplicates first | A few thousand duplicate rows can multiply into millions |
| Selecting all source columns into the comparison relation | High memory and spill for wide CSV/Parquet inputs | Project keys, mapped fields, stable row IDs, and required trace columns only | Wide rows and 100k+ records |
| Go-side collection of findings | Large heap, GC pauses, stalled UI/CLI | Materialize/query in DuckDB and stream exports/pages | Hundreds of thousands of cell findings |
| Offset pagination over an unstable result | Duplicate/skipped rows across pages | Stable total ordering plus keyset pagination | Any concurrent/parallel query or large result |
| Per-cell trace re-execution | One click triggers a full workflow run | Persist/index provenance during execution and batch trace requests | Noticeable even at 10k rows; unacceptable at 100k |
| Self-contained HTML for all details | Huge files and `bytes.Buffer` allocation | Summary/sample HTML, separate streamed detail export | Large defect rates, especially all-values-wrong fixtures |

## Security Mistakes

| Mistake | Risk | Prevention |
|---|---|---|
| Include raw compared values in OpenLineage events or logs | Sensitive identifiers/data leave the local boundary | Keep lineage value-free; redact logs and make trace local-artifact access explicit |
| Embed unescaped CSV/JSON/HTML values in reports | Formula injection in spreadsheet consumers or HTML injection in exported reports | Escape HTML, safely encode JSON, and prefix/neutralize spreadsheet formula-leading cells where CSV is intended for Excel |
| Use source values as SQL identifiers or interpolated SQL | Broken queries or injection through column names/recipe values | Continue using identifier/literal quoting helpers and parameterize values; validate mappings before execution |
| Let report output paths or trace endpoints bypass existing guards | Overwriting arbitrary files or exposing another run's data | Reuse server export/path validation, authorize run/artifact IDs, and test traversal/symlink cases |

## UX Pitfalls

| Pitfall | User Impact | Better Approach |
|---|---|---|
| Show only “different” without null/type/tolerance reason | Users cannot fix mappings or trust the result | Show raw left/right, normalized values, type, transform, tolerance, and classification reason |
| Hide duplicate-key findings among missing/unexpected rows | Users try to fix the wrong records | Give duplicates a first-class category with both side counts and sample rows |
| Display one ambiguous “discrepancy count” | CI result and screen appear contradictory | Label key, row, cell, duplicate, and suppressed counts separately |
| Open a source row by unstable result index | Drill-through lands on the wrong record after rerun | Navigate by immutable snapshot ID plus stable source row ID |
| Fail on report truncation without explanation | Users think comparison was incomplete or broken | Show limits, suppressed totals, and a link to queryable/streamed findings |

## "Looks Done But Isn't" Checklist

- [ ] **Null policy:** Verify null/null keys and values, empty strings, and whitespace are classified according to an explicit recipe policy.
- [ ] **Duplicate policy:** Verify duplicates are profiled on both sides before joining and cannot create a Cartesian findings explosion.
- [ ] **Type contract:** Verify decimal precision, text IDs with leading zeros, trailing whitespace, case, Unicode normalization, and date/timezone behavior with fixtures.
- [ ] **Tolerance:** Verify exact-boundary, negative, zero, NaN/infinity, absolute, relative, and decimal cases.
- [ ] **Schema identity:** Verify colliding/case-variant column names retain side-qualified source identity in findings and reports.
- [ ] **Determinism:** Verify repeated runs produce byte-stable ordered CSV/JSON/HTML for identical snapshots.
- [ ] **Counts:** Verify summary totals distinguish keys, rows, cells, duplicate groups, and suppressed findings and reconcile with the findings artifact.
- [ ] **Scale:** Verify 100k records, wide rows, duplicate-heavy data, all-row defects, low disk, cancellation, and cleanup.
- [ ] **Tracing:** Verify a trace is tied to immutable snapshots and stable row/field IDs and does not leak into external lineage.
- [ ] **Parity:** Verify desktop preview, desktop rerun, headless CLI, exit code 3, and all exports use the same backend classification.

## Recovery Strategies

| Pitfall | Recovery Cost | Recovery Steps |
|---|---|---|
| Incorrect null/type/tolerance semantics | HIGH | Freeze affected recipe/run versions, add policy fixtures, invalidate affected findings, and rerun from immutable input snapshots with an explicit engine/spec version |
| Duplicate join explosion | HIGH | Stop/kill the run, discard uncommitted result, profile key groups, replace join with duplicate classification, and regenerate findings without Cartesian expansion |
| Nondeterministic reports | MEDIUM | Add stable snapshot row IDs and total ordering, regenerate exports, and use run/spec hashes rather than prior line positions as identity |
| Findings/report size failure | MEDIUM | Preserve the findings artifact if complete, add bounded pagination/streaming and suppression metadata, then regenerate presentation exports |
| Missing or misleading trace | HIGH | Do not reconstruct from mutable source files; rerun with provenance capture enabled from the original snapshots and mark old traces unavailable |
| Desktop/CLI drift | HIGH | Route both paths through the backend comparator, compare parity fixtures, and reject the release until summary, findings, ordering, and exit status agree |

## Pitfall-to-Phase Mapping

| Pitfall | Prevention Phase | Verification |
|---|---|---|
| NULL key/value semantics | Phase 24: compare contract/engine | Null-safe fixture matrix and explicit policy in run metadata |
| Duplicate-key multiplication | Phase 24: cardinality and findings engine | One-to-many, many-to-many, null-key, and duplicate-group tests with bounded output |
| Type/normalization mismatch | Phase 24: field mappings and canonicalization | Decimal, ID, whitespace, case, Unicode, and date/timezone golden tests |
| Float tolerance edge cases | Phase 24: comparison rules | Boundary/property tests and exact decimal preservation tests |
| Column collisions | Phase 24: canonical field schema | Case-variant/collision mappings and stable export schema tests |
| Findings ordering | Phase 25: findings/report contract | Byte-stable repeated CSV/JSON/HTML exports and keyset pagination tests |
| Findings explosion/report size | Phase 25: artifact/export limits | Suppression/streaming tests; Phase 26 100k all-defect benchmark |
| Misleading summaries/CI codes | Phase 25: summary and exit contract | Count invariants, category reconciliation, and exit code 3 tests |
| DuckDB memory/spill | Phase 26: benchmark/resource safety | Peak memory, temp disk, cancellation, low-disk, and cleanup measurements |
| Value tracing cost/identity | Phase 27: tracing | Trace from immutable snapshots, multi-step transforms, joins, and unavailable-data cases |
| Desktop/CLI parity drift | Phase 24 shared path; Phase 26 parity gate | Same recipe/input produces identical ordered findings, summary, exports, and status in both modes |

## Sources

- `/home/jake/workspace/refinery/.planning/PROJECT.md` — v0.3 scope, shared execution path, immutable snapshots, exact decimals/text IDs, and CI exit code requirements.
- `/home/jake/workspace/refinery/docs/ROADMAP.md` — compare, findings/report, compare view, value tracing, and 100k benchmark phase intent.
- `/home/jake/workspace/refinery/src/backend/duckdb/combine.go` — current SQL join semantics, null-key behavior, duplicate reference checks, generated aliases, and explicit ordering.
- `/home/jake/workspace/refinery/src/backend/dbvalue/decimal.go` — exact DECIMAL display/scale handling that must not be replaced by float formatting.
- `/home/jake/workspace/refinery/src/backend/server/headless.go` — shared multi-input headless runner, input contracts, named references, immutable run flow, and export behavior.
- `/home/jake/workspace/refinery/src/backend/server/lineage.go` — schema/statistics-only OpenLineage output; cell values are intentionally excluded.
- `/home/jake/workspace/refinery/src/backend/server/handlers_report.go` and `/home/jake/workspace/refinery/src/backend/report/report.go` — current in-memory self-contained HTML report and sorted input/report conventions.

---
*Pitfalls research for: Datamancer v0.3 Compare*
*Researched: 2026-12-16*
