# Phase 25: Findings, Reports, CI, and Backend Contracts - Discussion Log

> **Audit trail only.** Do not use as planning, research, or execution input. Decisions are captured in `25-CONTEXT.md`.

**Date:** 2026-12-17  
**Phase:** 25 — Findings, Reports, CI, and Backend Contracts  
**Areas discussed:** Authoritative findings, HTML report, CI failure output, backend filters and pagination

The user asked for recommendations across the four areas and approved the proposed decisions together.

| Area | Approved recommendation | Alternative considered |
|---|---|---|
| Authoritative findings | Save each compare step's original findings; downstream transforms do not affect reports, history, or CI. | Use the transformed pipeline output. |
| HTML report | Show full totals and a deterministic, bounded sample that represents every nonempty discrepancy category, with shown and omitted counts. | Show only the first findings in canonical order. |
| CI failure output | Save findings, print triggering steps/categories and run ID, then exit `3`; reports require an explicit request. | Automatically generate a report on gate failure. |
| Backend filters and pagination | Filter by category, field, and exact normalized composite key; page the saved per-step result in canonical order. | Also support partial-key search in the initial release. |

## Planner's Discretion

Persistence and retention wiring, pagination mechanics, CLI formatting, and the HTML sampling details are left to planning within the approved behavior.

## Deferred Ideas

- Revisit partial-key search only if the desktop investigation workflow shows a need.
