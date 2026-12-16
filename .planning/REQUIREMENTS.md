# Requirements: Datamancer

**Defined:** 2026-12-12
**Core Value:** Review a transformation once and repeat it safely on later inputs.

## v0.2 Requirements

### Reconciliation walkthrough

- [x] **REC-01**: Desktop sample and exported CLI recipe produce identical known statement-side reconciliation statuses from synthetic statement and named ledger inputs.
- [x] **REC-02**: The walkthrough demonstrates a compatible next-period alias and a duplicate-ID rejection that preserves an existing export.

### Repeatable keyed corrections

- [x] **COR-01**: A saved step previews and applies a one-column text replacement by exact text key from a bound correction snapshot, preserving source snapshots, schema and row order.
- [x] **COR-02**: Invalid, missing and ambiguous keys reject the step before a corrected result or export can be published.
- [x] **COR-03**: Desktop and CLI results agree, and replay uses the original correction snapshot even after the selected input changes.

### JSON Lines import

- [x] **JLI-01**: Record a bounded feasibility decision with representative input, schema/type expectations, and malformed-input behavior; document a no-go rather than implementing if the gate fails.

Conditional scope: on a go decision, track **JLI-02** as an active requirement: shared desktop/CLI `.jsonl`/`.ndjson` import produces matching rows, while malformed input reports a physical line number and leaves no partial published snapshot. **JLI-02 is deferred** following the [documented no-go](phases/19-json-lines-import/19-01-SUMMARY.md).

## Traceability

| Requirement | Phase | Status |
|-------------|-------|--------|
| REC-01 | Phase 17 | Complete |
| REC-02 | Phase 17 | Complete |
| COR-01 | Phase 18 | Complete |
| COR-02 | Phase 18 | Complete |
| COR-03 | Phase 18 | Complete |
| JLI-01 | Phase 19 | Complete — no-go |
