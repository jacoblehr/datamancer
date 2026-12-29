# Feature Research

**Domain:** Local-first dataset comparison and migration reconciliation
**Researched:** 2026-12-16
**Confidence:** MEDIUM

This research covers only the new v0.3 Compare features. Existing import, transform, join, checks, run comparison, HTML run reports, replay, keyed corrections, and sample reconciliation are treated as dependencies rather than re-researched. Recommendations are based on established patterns in datacompy, Datafold/data-diff, Great Expectations, Soda, dbt audit-style comparisons, table-comparison tools, and financial reconciliation workflows; exact behavior differs by product and should be validated against Datamancer's implementation constraints.

## Feature Landscape

### Table Stakes (Users Expect These)

| Feature | Why Expected | Complexity | Notes |
|---|---|---:|---|
| **Two-input compare recipe step** | Users need a repeatable, versioned comparison rather than an ad-hoc join or spreadsheet. | HIGH | Keep it an ordered `workflow.v1` step with named left/right inputs and immutable snapshots. Do not create a separate comparison workflow model. |
| **Explicit key mappings, including composite keys** | Migration datasets nearly always rename keys, and business identity may be `(account_id, line_no)` rather than one column. | HIGH | Map left key columns to right key columns positionally. Validate that every key column exists and that the composite tuple is unique or classify duplicates before value comparison. |
| **Deterministic key normalization** | Case, whitespace, and formatting differences otherwise appear as false missing/unexpected records. | MEDIUM | Recommend opt-in per key component: trim Unicode whitespace, case-fold, and optionally cast according to declared type. Never silently normalize all fields. Preserve raw key values in findings. |
| **Defined null-key semantics** | Null identifiers are common in imperfect exports and cannot safely match by accident. | MEDIUM | Default: a null in any key component is an invalid/duplicate-key finding, not a match. Offer an explicit `nulls_match` policy only when users opt in; null-to-null matching is risky for identity. |
| **Per-field mappings with pre-compare transforms** | Source and target columns commonly use different names, formats, sign conventions, or derived representations. | HIGH | A field mapping should identify left/right columns and apply the existing transform/expression vocabulary to each side before comparison. Record the transform in the recipe and trace. |
| **Clear value equality rules** | A comparison is not useful if users cannot explain why `1`, `1.0`, blank, null, and `2025-01-01Z` compare as they do. | HIGH | Recommend typed comparison after explicit mapping transforms; do not use display-string equality as the default. Document coercion and refusal cases. |
| **Null handling: null equals null, null differs from non-null** | This is the conventional database/data-quality expectation and makes missing values actionable. | LOW | Empty strings remain strings unless a transform maps them to null. Do not treat null, empty string, zero, and false as interchangeable. |
| **Numeric tolerance** | Floating-point exports and independently rounded calculations create harmless low-order differences. | MEDIUM | Support absolute and relative tolerance, with `abs(actual-expected) <= max(abs_tol, rel_tol * max(abs(expected), abs(actual)))`. Permit field-specific settings. Use exact DECIMAL comparison where available; avoid converting exact decimals to binary float. |
| **Dates and timestamps with explicit timezone policy** | Timezone and precision differences are frequent migration defects. | HIGH | Parse according to declared types. Normalize offset-bearing timestamps to UTC, compare at configured precision, and require an explicit policy for naive timestamps (reject, assume configured zone, or compare as local). Never assume local machine timezone silently. |
| **Discrepancy categories** | Engineers need to distinguish record absence from a changed value and a broken key. | MEDIUM | Use stable machine names: `match`, `value_discrepancy`, `missing` (left-only), `unexpected` (right-only), and `duplicate_key`. A duplicate key must not be hidden inside missing/unexpected counts. |
| **Finding rows with source identity** | “23 mismatches” is insufficient for fixing a migration. | MEDIUM | One finding row per affected key/field where practical; include category, normalized key, raw left/right keys, field, expected, actual, delta/tolerance, and source row references. For record-level findings, include a reason/detail code. |
| **Summary metrics** | CI and review require a compact answer before inspecting rows. | LOW | At minimum: left/right row counts, unique/duplicate/null-key counts, matched, value-discrepant, missing, unexpected, total findings, compared fields, tolerated differences, and elapsed time. Counts must have documented denominator semantics. |
| **CSV, JSON, and HTML reports** | CSV supports spreadsheet/exception handling, JSON supports CI and automation, and HTML supports human review. | MEDIUM | Reports should include recipe/input fingerprints, timestamp, comparison policy, summary, findings, and enough provenance to reproduce. HTML must not require a server or expose data outside the local report. |
| **CI exit-code contract** | A migration gate must fail predictably without parsing human output. | LOW | Preserve existing conventions: `0` no unacceptable findings; `3` comparison/check rejected or failed; `2` unresolved column mapping; `64` invalid CLI arguments; `1` operational/unexpected failure. Document whether tolerated differences still return `0` (recommend yes). No output publication on exit `3`. |
| **Desktop diff view** | A table-oriented visual diff is the fastest way to investigate a finding. | HIGH | Show side-by-side left/right rows, aligned mapped fields, changed cells highlighted, missing/unexpected rows clearly labeled, and duplicate keys grouped. Keep raw and normalized values distinguishable. |
| **Finding drill-through and edit-and-rerun** | Users need to fix the recipe, not manually edit data or reproduce a CLI command. | HIGH | Clicking a finding should open source rows and the relevant key/field mapping; edits apply to the recipe step, then rerun from immutable snapshots. Preserve prior run and report. |
| **Value trace** | Migration users need to answer “where did this value change?” rather than only see final inequality. | HIGH | Show original source value, every transform step, intermediate values, comparison-side expected/actual, comparison rule, and failing predicate. Reuse existing provenance/step IDs instead of inventing an unconnected trace model. |
| **100k-record benchmark and example project** | Performance and usability claims need a reproducible fixture with realistic defects. | MEDIUM | Include deterministic seed, defects by category, expected findings, accuracy checks, time-to-first-result, total runtime, peak memory, and rerun effort. The example should exercise renamed/composite keys, tolerances, missing/unexpected, duplicates, and trace. |

### Recommended Comparison Semantics

These are the concrete defaults to implement rather than leaving behavior to database engine quirks.

- **Key matching:** map key components positionally; normalize only policies explicitly declared per key; compare the normalized tuple. Preserve raw tuples for display. A key tuple with any null is `duplicate_key`/invalid-key evidence and does not match by default. Duplicate normalized tuples on either side are `duplicate_key`; do not pair rows arbitrarily. A duplicate finding should include all participating source row references.
- **Text values:** compare after declared transforms. Default comparison is exact Unicode text after the transform; no implicit trim/case-fold on non-key fields. Offer explicit case/whitespace normalization as transforms.
- **Types/coercion:** compare compatible typed values, not formatted strings. Permit safe widening such as integer to decimal; do not silently coerce arbitrary text to numbers, dates, booleans, or identifiers. If coercion is requested, show the transformed value in the trace and report conversion failures as a comparison error/finding rather than inventing equality.
- **Numbers:** exact decimal values remain decimal. For floating values, use field policy with absolute and/or relative tolerance. Report raw values, absolute delta, relative delta when defined, and the effective tolerance. A zero expected value uses absolute tolerance only to avoid an undefined relative interpretation.
- **Dates/times:** compare instants for timezone-aware timestamps after UTC normalization. Compare dates as calendar dates, not midnight instants. For naive timestamps, require a configured timezone or reject the field mapping. Normalize precision explicitly (for example, milliseconds); truncation/rounding must be visible in the trace.
- **Field result:** `equal`, `tolerated`, or `different`; `tolerated` should be visible in summaries even though it does not fail the comparison. Field-level differences roll up to one `value_discrepancy` record finding while retaining child field findings.
- **Direction:** call left-only rows `missing` and right-only rows `unexpected`, and label the sides in the report (`missing_from_right`, `unexpected_in_right`) to avoid ambiguity. The recipe should define which input is expected/actual for wording and exit decisions.

### Differentiators (Competitive Advantage)

| Feature | Value Proposition | Complexity | Notes |
|---|---|---:|---|
| **Transformation-aware, cell-level trace** | Explains a discrepancy through the same recipe users edit, replacing bespoke SQL/Python debugging. | HIGH | Strongest Datamancer differentiator. Show step IDs/names, before/after values, and the exact comparison policy. Avoid tracing only final SQL expressions. |
| **One comparison model in desktop and CI** | A consultant can investigate visually and then run the identical recipe in a migration pipeline. | HIGH | The shared Go/DuckDB runner and YAML recipe are strategic assets. JSON output and HTML should be generated from the same finding model as the UI. |
| **Explainable tolerance and normalization** | Prevents “green because fuzzy” distrust by showing why a value passed. | MEDIUM | Display effective absolute/relative tolerance, normalized values, timezone conversion, and whether a difference was exact or tolerated. |
| **Fast drill-through for large comparisons** | Makes 100k-row comparisons usable without loading all findings into the browser. | HIGH | Paginate findings, filter by category/key/field, stream or query report data, and fetch source rows on demand. Do not render a giant client-side diff. |
| **Deterministic synthetic migration benchmark** | Gives users confidence that comparison scales and gives maintainers a regression guard. | MEDIUM | Measure detection precision/recall against injected defects, not just runtime. Include low-memory and repeat-run measurements. |
| **Actionable report provenance** | Makes a report defensible in migration sign-off: exact input snapshots, recipe, policies, counts, and run identity. | MEDIUM | Existing run provenance/reporting can be extended. Keep source data local and avoid embedding entire datasets by default. |
| **Finding-oriented workflow loop** | Turns a report into a repair queue: open finding, inspect source, edit mapping/transform, rerun, see whether it cleared. | HIGH | This is more valuable than a generic spreadsheet-like diff. Keep edits in the recipe; never mutate source snapshots. |

### Anti-Features (Commonly Requested, Often Problematic)

| Feature | Why Requested | Why Problematic | Alternative |
|---|---|---|---|
| **Implicit “smart” matching/fuzzy keys** | It appears to reconcile records when IDs changed or are dirty. | Non-deterministic pairings create false matches, hide missing records, and are difficult to defend in migration sign-off. | Require declared keys and transforms. Defer fuzzy matching until there is a reviewable candidate-pair and approval model. |
| **Match duplicate keys arbitrarily by row order** | Produces a complete-looking diff quickly. | Row order is not identity; results change after sorting and can conceal one-to-many errors. | Classify duplicate normalized keys separately and show all source rows. |
| **Global silent normalization/coercion** | Reduces configuration and apparent noise. | It turns real defects into matches and makes reports irreproducible across data types/timezones. | Make normalization and coercion explicit, typed, and traceable per key/field. |
| **One universal tolerance for every field** | Simple UI and fewer settings. | Currency, counts, rates, timestamps, and identifiers have different correctness rules; a global tolerance masks defects. | Require field policies, with optional recipe-level defaults only as an explicit convenience. |
| **Fuzzy/AI-generated discrepancy categories or explanations** | Attractive for large exception queues. | Categories become unstable and cannot be used reliably as CI gates; explanations may expose or invent sensitive values. | Stable machine categories plus deterministic reason codes and user-authored labels later. |
| **Full dataset embedding in every HTML report** | Makes reports self-contained. | Huge reports leak sensitive data, consume memory, and are difficult to share safely. | Embed summary and bounded finding details; keep source references local and offer explicit redacted/full export modes later. |
| **Interactive cloud dashboard or server-side comparison** | Enables collaboration and historical views. | Contradicts local-first scope, increases deployment/security burden, and is not needed to validate the core compare loop. | Keep reports/files local; defer collaboration and historical trend storage. |
| **Spreadsheet-style manual correction of compared values** | Lets users “make the report pass.” | It breaks provenance and can hide migration defects by changing evidence rather than the recipe/source. | Edit mappings/transforms or source preparation steps, rerun, and retain prior run evidence. |
| **Unbounded all-pairs diff details** | Gives maximum detail. | Memory and browser cost grows with data size; duplicate keys can explode output. | Aggregate by finding, paginate, cap embedded details, and provide source-row drill-through. |

## Feature Dependencies

```text
Existing immutable snapshots + named inputs + shared runner
    └──requires──> Compare recipe schema and two-input execution
                       ├──requires──> Key/field mappings and explicit policies
                       │                  └──requires──> typed normalization/coercion rules
                       ├──requires──> Duplicate-safe key index
                       └──produces──> canonical findings + summary
                                          ├──enhances──> CSV/JSON/HTML reports + CI exit codes
                                          ├──enhances──> desktop diff view and drill-through
                                          │                  └──enhances──> edit-and-rerun
                                          └──enhances──> value tracing

Canonical findings + deterministic defect generator ──requires──> 100k benchmark/example
```

### Dependency Notes

- **Compare execution requires existing named inputs and snapshots:** left/right data must be reproducible and available to both desktop and headless modes.
- **Duplicate classification precedes value comparison:** a non-unique key cannot safely establish row identity, so value mismatches for those rows must not be presented as authoritative.
- **Field transforms precede comparison and trace:** the comparison engine needs a canonical typed value plus the transform chain that produced it.
- **Reports, UI, and exit codes must consume one finding model:** otherwise desktop and CI can disagree about counts or category semantics.
- **Drill-through requires source row references:** retain stable snapshot/row locators through transforms, including when steps filter, join, or reorder rows. If an operation destroys one-to-one lineage, trace it as a derived relation rather than fabricating a source row.
- **The benchmark depends on the final semantics:** its expected findings must be generated from an independent oracle, not from the implementation under test.

## MVP Definition

### Launch With (v1)

- [ ] **Deterministic two-input compare step** — core milestone value and reusable in recipes/CI.
- [ ] **Composite key and field mappings with explicit transforms** — supports differently structured migration exports.
- [ ] **Duplicate/null-key classification and stable categories** — prevents false reconciliation.
- [ ] **Typed comparison with null, numeric tolerance, and timezone/precision rules** — makes results trustworthy.
- [ ] **Canonical findings plus summary** — one contract for CLI, UI, and reports.
- [ ] **CSV/JSON/HTML export and exit codes** — makes results useful to humans and automation.
- [ ] **Desktop side-by-side diff, source drill-through, edit-and-rerun** — closes the investigation loop.
- [ ] **Basic value trace** — shows original/intermediate/final values and failing comparison rule.
- [ ] **Deterministic 100k benchmark and example project** — proves the feature on representative data.

### Add After Validation (v1.x)

- [ ] **Saved comparison baselines and historical trends** — add after users demonstrate recurring comparisons; explicitly out of current v0.3 scope.
- [ ] **Aggregate/reconciliation rules** — useful for accounting totals, but requires design beyond row identity.
- [ ] **Review/approval and exception classification** — add when real users need a managed exception queue.
- [ ] **More report controls (redaction, templates, bounded detail selection)** — add based on report-sharing needs.
- [ ] **Candidate matching assistance** — only with deterministic candidate lists and explicit human approval.

### Future Consideration (v2+)

- [ ] **Database-native comparison and incremental comparison** — conflicts with current connector/local-first scope and needs new resource semantics.
- [ ] **Collaborative hosted review** — security/governance burden is outside the product direction.
- [ ] **Probabilistic/fuzzy record linkage** — requires an auditable match-review workflow, not a hidden compare option.

## Feature Prioritization Matrix

| Feature | User Value | Implementation Cost | Priority |
|---|---|---:|---:|
| Two-input compare + composite keys | HIGH | HIGH | P1 |
| Explicit field transforms and typed equality | HIGH | HIGH | P1 |
| Duplicate/null-key handling | HIGH | MEDIUM | P1 |
| Stable findings and summary | HIGH | MEDIUM | P1 |
| CSV/JSON/HTML reports | HIGH | MEDIUM | P1 |
| CI exit codes | HIGH | LOW | P1 |
| Desktop diff and drill-through | HIGH | HIGH | P1 |
| Edit-and-rerun | HIGH | HIGH | P1 |
| Value trace | HIGH | HIGH | P1 |
| Benchmark/example | MEDIUM | MEDIUM | P1 |
| Aggregate reconciliation | HIGH for finance users | HIGH | P2 |
| Exception approvals/history | MEDIUM | HIGH | P2 |
| Fuzzy matching | MEDIUM | HIGH | P3 |
| Hosted collaboration | LOW for current users | HIGH | P3 |

**Priority key:**
- P1: Must have for v0.3 Compare acceptance criterion
- P2: Valuable after the row-level compare loop is validated
- P3: Future consideration; deliberately excluded from this milestone

## Competitor Feature Analysis

| Feature | Typical ecosystem behavior | Our Approach |
|---|---|---|
| Row/table comparison | datacompy-style tools compare keyed columns and produce human-readable summaries; data-diff tools emphasize scalable database/table diffs. | A recipe-native two-input step over local snapshots, with the same engine in desktop and CLI and explicit mapping for differently structured files. |
| Data-quality assertions | Great Expectations, Soda, and dbt tests emphasize declarative checks and pass/fail outcomes; they are strong for one dataset or modeled relations. | Use comparison-specific findings and side-by-side source evidence, while reusing existing check/exit-code conventions. |
| dbt audit-style reconciliation | Common patterns compare old/new models using keys and changed columns, often via SQL macros. | Make mappings, tolerances, normalization, and traces first-class YAML semantics rather than requiring users to write SQL. |
| Visual table comparison | Beyond Compare and database comparison products emphasize aligned rows, changed cells, and navigation through differences. | Provide cell-level highlights plus category filters and source-row drill-through, without requiring a separate desktop-only comparison format. |
| Financial reconciliation | Tools commonly distinguish matched, unmatched, duplicate, tolerance, and exception states, with sign-off workflows. | Adopt stable match/missing/unexpected/duplicate/value-discrepancy categories now; defer approvals and historical exception management. |
| Reports and automation | Most tools provide summaries and exports; CI integrations typically rely on exit status or machine-readable output. | Produce one canonical finding model as CSV/JSON/HTML and preserve existing `0/2/3/64` exit-code conventions. |

## Sources

- Datamancer `PROJECT.md`, `README.md`, `docs/ROADMAP.md`, `docs/guides/headless.md`, and `examples/sample-reconciliation/` (current product constraints and existing capabilities).
- datacompy concepts: keyed dataframe comparison, column mapping, absolute/relative tolerances, and human-readable comparison reports. Exact API behavior should be checked before implementation.
- Datafold/data-diff concepts: scalable table diffs, key-based row identity, column-level differences, and database-oriented execution. Exact CLI/report semantics vary by version.
- Great Expectations and Soda concepts: declarative expectations/checks, structured validation results, and machine-readable outcomes; these are complementary patterns rather than direct row-diff designs.
- dbt comparison/audit-helper patterns: old-vs-new model comparisons, primary-key assumptions, and changed-column reporting.
- Beyond Compare, SQL Server Data Compare, and financial reconciliation tools: side-by-side diff navigation, cell highlighting, duplicate/unmatched classifications, tolerances, and exception-oriented review.

---
*Feature research for: Datamancer v0.3 Compare*
*Researched: 2026-12-16*
