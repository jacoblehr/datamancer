# Requirements: Datamancer v0.3 Compare

**Defined:** 2026-12-16
**Core value:** Take two differently structured datasets, find and explain every discrepancy, and repeat the
verification on new data.
**Acceptance criterion:** A user can load two differently structured CSV files, transform them into comparable
representations, identify every declared discrepancy, export a report and save the whole process to run again.

Research: [.planning/research/SUMMARY.md](research/SUMMARY.md) (semantics defaults in
[FEATURES.md](research/FEATURES.md#recommended-comparison-semantics)).

## v0.3 Requirements

### Compare step

- [x] **CMP-01**: User can add a `compare` step to a `workflow.v1` recipe that compares the current dataset (expected)
  with a named reference input (actual).
- [x] **CMP-02**: User can transform the reference side inside the compare step with an inline `reference_steps` list
  using existing step types (no separate pipeline, no DAG).
- [x] **CMP-03**: User can match records on one or more key columns, mapped positionally between differently named
  sides.
- [x] **CMP-04**: User can declare per-key normalisation (trim, case, cast); nothing is normalised implicitly.
- [x] **CMP-05**: User can map fields between differently named columns and apply an existing expression or transform
  to either side before comparison.
- [x] **CMP-06**: User can set absolute and/or relative numeric tolerance per field; values within tolerance are
  reported as `tolerated`, distinct from equal and different.
- [x] **CMP-07**: Every record is classified into exactly one of `match`, `value_discrepancy`, `missing`, `unexpected`,
  `duplicate_key`; duplicate and null keys are classified before matching and never multiply rows.
- [x] **CMP-08**: Comparison is typed: null equals null and differs from empty string; decimals stay exact; IDs stay
  text; dates compare as calendar dates; naive timestamps require a declared timezone or the recipe is rejected.
- [x] **CMP-09**: The compare step runs identically from the desktop and `datamancer-backend run`, producing identical
  results.

### Findings and reporting

- [x] **FND-01**: Each discrepancy is a findings row with category, normalised key, raw keys, field, expected, actual,
  delta, effective tolerance and source row IDs.
- [x] **FND-02**: Each run has summary counts: rows per side, unique/duplicate/null keys, matched, discrepant, missing,
  unexpected, tolerated, and fields compared.
- [x] **FND-03**: User can export findings as CSV and JSON, streamed and byte-identical for identical inputs.
- [x] **FND-04**: User can export a self-contained HTML report with summary, bounded findings, comparison policy, and
  input and recipe fingerprints.
- [x] **FND-05**: User can declare which categories fail the run (`fail_on`, default all except `match` and
  `tolerated`); a failing comparison exits with code 3 and still keeps its findings.
- [x] **FND-06**: Findings are kept with the run so run history, replay and run comparison continue to work.

### Desktop compare view

- [ ] **VIEW-01**: User can configure a compare step (inputs, keys, field mappings, tolerances) in the desktop app
  without editing YAML.
- [ ] **VIEW-02**: User sees the summary counts and can filter findings by category, field and key.
- [ ] **VIEW-03**: User sees findings side by side with differing cells highlighted, paged from the backend.
- [ ] **VIEW-04**: User can open a finding to see the original source rows from both inputs.
- [ ] **VIEW-05**: User can edit a mapping or step from a finding, rerun, and see whether the finding cleared; earlier
  runs stay unchanged.

### Value trace

- [ ] **TRACE-01**: For a compared value, user sees the original source value, each step that changed it with
  before/after values, expected and actual, and the rule that decided the result.
- [ ] **TRACE-02**: Where a step breaks row identity (aggregate, many-to-one join), the trace states that and names the
  step instead of showing a fabricated path.

### Benchmark and example

- [ ] **BENCH-01**: A seeded generator produces a 100k-record legacy/replacement pair with injected defects in every
  category and an expected-findings oracle.
- [ ] **BENCH-02**: The benchmark runs through the production runner and reports time to first result, total time, peak
  memory and temp disk, with 100% detection of injected defects and no false findings.
- [ ] **BENCH-03**: An example project (`examples/sample-migration`) in the home gallery reconciles two differently
  shaped files end to end, with a desktop and CLI README.

## Future Requirements

Deferred to later milestones; each needs user evidence first.

- Historical baselines and trends.
- Exception classification and approved discrepancy rules.
- Aggregate reconciliation and cross-dataset invariants.
- Database-native or incremental comparison and database connectors.
- Trace through aggregates and many-to-one joins.

## Out of Scope

| Feature | Reason |
|---------|--------|
| Positional or fuzzy key matching | Non-deterministic pairings cannot be defended in migration sign-off. |
| One global tolerance for every field | Masks defects; fields need their own policies. |
| Manual editing of compared values | Breaks provenance; fixes belong in the recipe. |
| Full datasets embedded in HTML reports | Size and data-exposure risk; reports embed bounded findings. |
| AI-generated categories or explanations | Unstable categories cannot gate CI. |
| Internal DAG or graph editor | Compare is a step with a named second input. |

## Traceability

| Requirement | Phase | Status |
|-------------|-------|--------|
| CMP-01 | Phase 24 | Complete |
| CMP-02 | Phase 24 | Complete |
| CMP-03 | Phase 24 | Complete |
| CMP-04 | Phase 24 | Complete |
| CMP-05 | Phase 24 | Complete |
| CMP-06 | Phase 24 | Complete |
| CMP-07 | Phase 24 | Complete |
| CMP-08 | Phase 24 | Complete |
| CMP-09 | Phase 24 | Complete |
| FND-01 | Phase 25 | Complete |
| FND-02 | Phase 25 | Complete |
| FND-03 | Phase 25 | Complete |
| FND-04 | Phase 25 | Complete |
| FND-05 | Phase 25 | Complete |
| FND-06 | Phase 25 | Complete |
| VIEW-01 | Phase 26 | Gaps Found |
| VIEW-02 | Phase 26 | Gaps Found |
| VIEW-03 | Phase 26 | Gaps Found |
| VIEW-04 | Phase 26 | Gaps Found |
| VIEW-05 | Phase 26 | Gaps Found |
| TRACE-01 | Phase 27 | Pending |
| TRACE-02 | Phase 27 | Pending |
| BENCH-01 | Phase 27 | Pending |
| BENCH-02 | Phase 27 | Pending |
| BENCH-03 | Phase 27 | Pending |

---
*Requirements defined: 2026-12-16*
