---
phase: 19-json-lines-import
plan: '01'
requirements-completed: [JLI-01]
decision: no-go
completed: '2026-12-12'
---

# Phase 19 feasibility — no-go

**No implementation.** No representative non-sensitive JSON Lines fixture from a named producer, or a concrete recipe requiring that input, was supplied or found. The repository's `examples/` recipes use CSV; extension search in `examples/`, `docs/` and `src/backend/` found no `.jsonl`, `.ndjson` or compressed variants. Roadmap references specify the gate, not a producer or workflow. Do not substitute synthetic data for this prerequisite.

## Contract to evaluate if reopened

- Local, uncompressed UTF-8 only; one object per nonblank physical line. Accept CRLF and a final line without a newline. Record keys in first-seen order across records. Missing and explicit null are null; nested arrays and objects become compact JSON text. Reject duplicate object keys and identifiers colliding under the existing trim/case rules instead of silently renaming.
- Keep exact `BIGINT` values beyond `2^53` when in range. Ordinary fractional values may use finite `DOUBLE` semantics. For mixed integer/fractional, out-of-range integers, or mixed string/number columns, choose a documented lossless text fallback or explicit rejection; never silently round a large integer or coerce a JSON string because its characters look numeric.
- Reject malformed UTF-8, malformed JSON, trailing tokens, non-objects and oversized lines with one-based physical line numbers and no row contents. Report no inferred columns on empty input. Bound line and schema size, check cancellation, use stable staging, and fail without publishing any dataset or snapshot if a late row is invalid.

## Current staging probe (synthetic, not producer evidence)

A disposable Go probe used the current `duckdb.TypedProjection` on two staged VARCHAR records without changing source code:

| Case | Observed |
|---|---|
| Integer `9007199254740993` with an in-range integer second row | `BIGINT`; exact value retained. |
| Integer `9223372036854775808` with `5` | Inferred `DOUBLE`; exact integer fidelity is not guaranteed. |
| Integer `9007199254740993` with fractional `0.25` | Inferred `DOUBLE`; integer observed as `9.007199254740992e+15` (rounded). |
| `9007199254740993` with `not numeric` | Inferred text; lexeme retained. VARCHAR staging alone does not distinguish a numeric JSON string from a number. |
| Late text column where the first row was staged as null | Null then `new`; this does not test schema discovery. `StageRows` expects complete column names before appending records. |

No parser, malformed-line, resource-bound or representative import smoke tests ran: the producer prerequisite failed before implementation. `.json` behavior and extension dispatch were not changed. JLI-02 remains deferred. Reopen with a non-sensitive named producer sample and the intended recipe, then verify bounded schema discovery and numeric fallback on that data before any go decision.
