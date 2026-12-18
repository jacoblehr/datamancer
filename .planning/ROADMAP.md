# Roadmap: Datamancer

## Overview

v0.3 Compare delivers a deterministic, local-first comparison workflow for two differently structured datasets. The milestone moves from an explicit compare contract and shared engine through durable findings, reports, CI behavior, and desktop investigation, then closes with value tracing, a production-scale benchmark, and parity hardening. Phase 10 installable-build checks remain a parallel release gate and are not a dependency of this milestone. Previous milestone history is recorded in [MILESTONES.md](MILESTONES.md); the v0.2 roadmap is archived at [milestones/v0.2-ROADMAP.md](milestones/v0.2-ROADMAP.md).

## Phases

- [x] **Phase 24: Compare Contract and Core Engine** - Compare two named inputs with typed, duplicate-safe, tolerance-aware semantics. (completed 2026-12-16)
- [x] **Phase 25: Findings, Reports, CI, and Backend Contracts** - Persist, query, export, and gate canonical comparison findings. (completed 2026-12-17)
- [ ] **Phase 26: Desktop Compare View and Investigation Loop** - Configure comparisons and investigate, correct, and rerun findings in the desktop app.
- [ ] **Phase 27: Value Trace, Benchmark, and Hardening** - Explain transformed values and prove scale, accuracy, retention, and desktop/CLI parity.

## Phase Details

### Phase 24: Compare Contract and Core Engine
**Goal**: Users can define and run a deterministic compare step that transforms, matches, classifies, and compares two differently structured datasets with explicit typed policies.
**Depends on**: Nothing
**Requirements**: CMP-01, CMP-02, CMP-03, CMP-04, CMP-05, CMP-06, CMP-07, CMP-08, CMP-09
**Success Criteria** (what must be TRUE):
  1. User can add a compare step with a named reference input and inline reference steps, then run the same recipe from desktop and CLI with identical results.
  2. User can map composite keys and differently named fields, apply explicit per-side transforms and key normalization, and receive deterministic matching without implicit normalization.
  3. User sees records classified exactly once as match, value discrepancy, missing, unexpected, or duplicate key, with duplicate and null-key evidence handled before matching.
  4. User can rely on typed null, empty-string, decimal, ID, date, timezone, and absolute/relative tolerance semantics, including rejection of undeclared naive timestamps.
**Plans**: 4/4 plans complete
- [x] 24-01-PLAN.md
- [x] 24-02-PLAN.md
- [x] 24-03-PLAN.md
- [x] 24-04-PLAN.md

### Phase 25: Findings, Reports, CI, and Backend Contracts
**Goal**: Users and automation can retain, inspect, export, and gate authoritative comparison findings without losing them on failed runs.
**Depends on**: Phase 24
**Requirements**: FND-01, FND-02, FND-03, FND-04, FND-05, FND-06
**Success Criteria** (what must be TRUE):
  1. User can inspect each discrepancy with its category, normalized and raw keys, field values, delta, effective tolerance, and source row IDs, alongside complete run summary counts.
  2. User can export identical-input findings as streamed byte-identical CSV and JSON, and receive a self-contained bounded HTML report containing policy and input/recipe fingerprints.
  3. User can choose failing finding categories; a run that contains a configured failure exits with code 3 while its findings remain available.
  4. User can replay and compare runs with findings retained and addressable through stable, bounded backend queries and pagination.
**Plans**: TBD

### Phase 26: Desktop Compare View and Investigation Loop
**Goal**: Desktop users can configure a comparison and move from a bounded visual discrepancy to source evidence, a recipe correction, and a fresh result.
**Depends on**: Phase 25
**Requirements**: VIEW-01, VIEW-02, VIEW-03, VIEW-04, VIEW-05
**Success Criteria** (what must be TRUE):
  1. User can configure inputs, keys, field mappings, and tolerances in the desktop compare editor without editing YAML.
  2. User can view summary counts, filter findings by category, field, and key, and page through a side-by-side diff with differing cells highlighted.
  3. User can open a finding and see the original source rows from both inputs linked to that discrepancy.
  4. User can edit the relevant mapping or step from a finding, rerun the comparison, and see whether it cleared while earlier runs remain unchanged.
**Plans**: 10/10 plans executed (8 executed, 2 gap closures)
Plans:
**Wave 1**
- [x] 26-01-PLAN.md — Add bounded run-scoped source-row evidence and typed findings APIs

**Wave 2** *(blocked on Wave 1 completion)*
- [x] 26-02-PLAN.md — Build the lossless desktop compare editor

**Wave 3** *(blocked on Wave 2 completion)*
- [x] 26-03-PLAN.md — Deliver the compare workbench and immutable investigation loop

**Wave 4** *(blocked on Wave 3 completion)*
- [x] 26-04-PLAN.md — Wire compare findings entry points and bounded run history

**Wave 5** *(blocked on Wave 4 completion)*
- [x] 26-05-PLAN.md — Close originating-finding rerun status with exact-key matching

**Wave 6** *(blocked on Wave 5 completion)*
- [x] 26-06-PLAN.md — Retain historical run selection and add unmatched-step messaging

**Wave 7** *(blocked on Wave 6 completion)*
- [x] 26-07-PLAN.md — Wire the compare CTA, unmatched terminal selection, and async ownership guards

**Wave 8** *(blocked on Wave 7 completion)*
- [x] 26-08-PLAN.md — Consolidate compare investigation state and close direct-rerun/history context gaps

**Wave 9** *(blocked on Wave 8 completion)*
- [x] 26-09-PLAN.md — Prevent stale compare evidence during input-context transitions

**Wave 10** *(blocked on Wave 9 completion)*
- [x] 26-10-PLAN.md — Normalize backend findings metadata at the UI API boundary
**UI hint**: yes

### Phase 27: Value Trace, Benchmark, and Hardening
**Goal**: Users can explain compared values through their transformations, while the complete production path is proven accurate, repeatable, resource-bounded, and parity-safe at 100k records.
**Depends on**: Phase 26
**Requirements**: TRACE-01, TRACE-02, BENCH-01, BENCH-02, BENCH-03
**Success Criteria** (what must be TRUE):
  1. User can inspect a compared value's original value, each changed intermediate value, expected and actual values, and the rule that decided the result.
  2. User is told which step breaks row identity for aggregates or many-to-one joins instead of being shown a fabricated trace path.
  3. User can run the seeded 100k-record example and see time-to-first-result, total time, peak memory, temp disk, and an oracle-backed report showing every injected defect detected with no false findings.
  4. User can open the matching sample migration project and follow desktop and CLI instructions to reconcile its differently shaped files end to end.
  5. User can rely on deterministic reports, replay/retention behavior, cancellation cleanup, and identical desktop/CLI results under the benchmark and hardening checks.
**Plans**: TBD

## Progress

| Phase | Plans Complete | Status | Completed |
|-------|----------------|--------|-----------|
| 24. Compare Contract and Core Engine | 4/4 | Complete    | 2026-12-16 |
| 25. Findings, Reports, CI, and Backend Contracts | 3/3 | Complete    | 2026-12-17 |
| 26. Desktop Compare View and Investigation Loop | 10/10 | In Progress | - |
| 27. Value Trace, Benchmark, and Hardening | 0/TBD | Not started | - |
