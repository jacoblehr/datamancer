# Phase 26: Desktop Compare View and Investigation Loop - Discussion Log

> **Audit trail only.** Do not use as input to planning, research, or execution agents.
> Decisions are captured in CONTEXT.md — this log preserves the alternatives considered.

**Date:** 2026-12-17
**Phase:** 26-desktop-compare-view-and-investigation-loop
**Areas discussed:** View location, Diff layout, Compare editor, Source-row evidence, Edit-and-rerun loop

The user asked for Claude's recommendations on all five areas and accepted them all.

---

## View location

| Option | Description | Selected |
| ------ | ----------- | -------- |
| New workbench mode | Full width, shown for a compare step with saved findings | ✓ |
| Inspector panel | Right side; too narrow for a side-by-side diff | |
| Separate tab | Tabs are used for datasets | |

**User's choice:** Recommendation accepted.

## Diff layout

| Option | Description | Selected |
| ------ | ----------- | -------- |
| One row per finding + record drawer | Matches the API; drawer shows the whole record side by side | ✓ |
| One row per record key | Needs a new grouped backend query | |

**User's choice:** Recommendation accepted.

## Compare editor

| Option | Description | Selected |
| ------ | ----------- | -------- |
| Dedicated form, read-only reference_steps | Inputs, key pairs, field table, include_matches, fail_on | ✓ |
| Dedicated form with nested reference_steps editing | Large new surface | |
| YAML only for reference_steps | | |

**User's choice:** Recommendation accepted.

## Source-row evidence

| Option | Description | Selected |
| ------ | ----------- | -------- |
| Raw imported rows by ordinal from the run's snapshots | All columns, mapped first; duplicates capped | ✓ |
| Rows just before the compare step | Overlaps Phase 27 trace | |

**User's choice:** Recommendation accepted.

## Edit-and-rerun loop

| Option | Description | Selected |
| ------ | ----------- | -------- |
| Full rerun + cleared/still present/changed status and count deltas | New run record; earlier runs read-only | ✓ |
| Preview-based rerun | Does not persist findings | |

**User's choice:** Recommendation accepted.

## Claude's Discretion

Component split, colours, field-dropdown source, drawer mechanics, duplicate cap, how the originating finding is
carried across the rerun, source-rows endpoint shape.

## Deferred Ideas

- Partial-key search.
- Editing `reference_steps` in the form.
