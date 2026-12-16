# Phase 24: Compare Contract and Core Engine - Discussion Log

> **Audit trail only.** Do not use as input to planning, research, or execution agents.
> Decisions are captured in CONTEXT.md — this log preserves the alternatives considered.

**Date:** 2026-12-16
**Phase:** 24-compare-contract-and-core-engine
**Areas discussed:** Step output, Fields compared, Finding row shape, Duplicate and null keys

The user replied "proceed as recommended", accepting the recommended option in every area.

---

## Step output

| Option | Description | Selected |
|--------|-------------|----------|
| Replace dataset with findings | Like join/aggregate; later steps act on findings; matches counted, not output, by default | ✓ |
| Compare must be the last step | Simpler, but blocks filtering or sorting findings in the recipe | |
| Output all records including matches | Complete, but large and noisy | |

**User's choice:** Recommended (replace with findings; matches counted, optional `include_matches`).

---

## Fields compared

| Option | Description | Selected |
|--------|-------------|----------|
| Same-named columns automatically, plus `fields:` and `ignore:` | Little configuration; renames and transforms explicit; one-sided columns listed in summary | ✓ |
| Only explicitly mapped fields | Most explicit, but verbose for wide tables | |
| Fail on any one-sided column | Strict, but breaks common partial migrations | |

**User's choice:** Recommended.

---

## Finding row shape

| Option | Description | Selected |
|--------|-------------|----------|
| One row per differing field, plus one row per missing/unexpected/duplicate record | Filterable by field; maps onto the diff view | ✓ |
| One row per record listing differing fields | Compact, but harder to filter and export | |

**User's choice:** Recommended.

---

## Duplicate and null keys

| Option | Description | Selected |
|--------|-------------|----------|
| Hold back all rows in the group; one finding per group with reason; never fail immediately | No row multiplication; failing left to `fail_on` (Phase 25) | ✓ |
| Compare the first row and report the rest | Arbitrary pairing; rejected by research | |
| Fail immediately like join | Consistent with join, but hides the other findings | |

**User's choice:** Recommended.

---

## Claude's Discretion

- Exact YAML parameter names and typed spec normalisation.
- Source row ID scheme.
- Key normalisation option names.
- Field transforms via existing typed SQL expressions.
- Whether `reference_steps` may contain steps needing another named input.
- Validation messages and catalog text.

## Deferred Ideas

None.
