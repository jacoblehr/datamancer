---
phase: "26"
slug: "desktop-compare-view-and-investigation-loop"
status: draft
shadcn_initialized: false
preset: none
created: "2026-12-18"
---

# Phase 26 — UI Design Contract

> Visual and interaction contract for the desktop compare editor and investigation loop. Reuses the existing Datamancer UI tokens and patterns; no new design system is introduced.

---

## Design System

| Property | Value |
|----------|-------|
| Tool | none — existing manual Tailwind token system |
| Preset | not applicable |
| Component library | none; reuse local primitives such as `Dialog`, `Field`, `GridPager`, `UnsavedChangesNotice`, `btn-*`, `panel`, and `badge-*` |
| Icon library | `lucide-react` 1.91.0 resolved from `package-lock.json` (dependency range in `src/ui/package.json` is `^1.14.0`) |
| Font | System sans stack (`ui-sans-serif`, system-ui, Segoe UI, Roboto, Ubuntu, Cantarell, Noto Sans); `ui-monospace` for keys, values, and recipe-like data |

Local UI inventory provenance: Enumerated by `find src/ui/src/components src/ui/src/views -type f \( -name '*.tsx' -o -name '*.ts' \) | sort | wc -l` — 122 local UI source files — `local-ui-source@workspace` — 2026-12-18.

Known reusable local primitives from that inventory: `Dialog`, `Field`, `GridPager`, `UnsavedChangesNotice`, `ExpressionOptions`, `DatasetSelect`, `panel`, `btn-*`, and `badge-*`. This is a non-exhaustive inventory of known-good local primitives, not a closed component allowlist.

The project has no `components.json` and no shadcn initialization. Do not add shadcn or a third-party registry for this phase.

---

## Spacing Scale

Declared values (multiples of 4), matching `tailwind.config.ts` and existing component usage:

| Token | Value | Usage |
|-------|-------|-------|
| xs | 4px | Icon gaps, compact inline padding, cell accents |
| sm | 8px | Form control gaps, badges, table cell padding |
| md | 16px | Default control spacing, table row padding, drawer content |
| lg | 24px | Compare sections and panel padding |
| xl | 32px | Editor/table layout gaps |
| 2xl | 48px | Major workbench separation only |
| 3xl | 64px | Page-level spacing; avoid in the dense compare workbench |

Non-spacing control dimensions: icon-only controls retain a 44px minimum effective hit area when required by accessibility; dense grid rows retain the established 28px (`h-7`) or 22px compact control height. These are control dimensions, not spacing tokens. Findings page size is fixed at 100 per locked decision.

---

## Typography

| Role | Size | Weight | Line Height |
|------|------|--------|-------------|
| Body | 14px (`text-sm`) | 400 | 1.5 |
| Label / table metadata | 12px (`text-xs`) | 400 | 1.5 |
| Heading / section title | 14px (`text-sm`) | 600 | 1.2 |
| Display / workbench title | 18px (`text-lg`) | 600 | 1.2 |

Use `text-2xs` (11px) only for existing uppercase section labels, badges, pagination metadata, and keyboard hints. Use size, color, and spacing—not extra weights—to distinguish metadata from headings. Use tabular numerals for counts and monospace text for keys and raw values. The contract uses only weights 400 and 600; do not introduce additional weights or ad hoc font sizes.

---

## Color

Values are theme variables from `src/ui/src/index.css`; the light theme swaps their RGB values, so components must use semantic Tailwind tokens rather than hex or raw palettes.

| Role | Value | Usage |
|------|-------|-------|
| Dominant (60%) | `surface` — dark `rgb(16 17 19)`, light `rgb(246 247 249)` | Workbench background, page background, table body |
| Secondary (30%) | `surface-raised` / `surface-overlay` — dark `rgb(25 27 31)` / `rgb(36 39 45)` | Cards, editor sections, toolbar, drawer, filters, table header |
| Accent (10%) | `brand` / `brand-hover` — dark `rgb(45 212 191)` / `rgb(94 234 212)`; light `rgb(15 118 110)` / `rgb(17 94 89)` | Primary Run comparison action, active workbench mode/tab, focused controls, links such as “Open findings” and “Edit mapping”, selected filter state |
| Destructive | `danger` — dark `rgb(239 68 68)`, light `rgb(185 28 28)` | Error findings, failed loads/runs, destructive confirmation only; never use for ordinary discrepancy decoration outside error status |

Semantic status tokens: `danger` for `different` / missing / unexpected / duplicate findings and load failures; `warning` for `tolerated` cells, effective-tolerance notices, unsaved changes, and rerun count changes; `success` for cleared findings and successful runs; `info` for neutral loading/reference metadata. Use low-opacity backgrounds (`/10`–`/20`) with the matching text/border token for cell highlights so the data remains readable in both themes.

Accent reserved for: the primary run action, active mode/tab, keyboard focus rings, selected filter chips, and navigation/action links. Finding status colors are semantic and do not count as accent usage.

---

## Copywriting Contract

| Element | Copy |
|---------|------|
| Primary CTA | `Run comparison` |
| Empty state heading | `No findings for this run` |
| Empty state body | `This comparison returned no findings, or no findings match the current filters. Clear the filters or choose another run.` |
| Error state | `Findings could not be loaded. Check the backend connection and try again.` with a `Retry loading findings` action; source-row failures say `Source rows could not be loaded. Retry to view the recorded input snapshot.` |
| Destructive confirmation | None in this phase. Editing mappings and rerunning never deletes or mutates an earlier run; manual compared-value editing is explicitly unavailable. |

Additional fixed labels: `Expected` for the current dataset, `Actual` for the named reference input, `Different`, `Tolerated`, `Missing`, `Unexpected`, `Duplicate key`, `Original source rows`, `Edit field mapping`, `Edit key mapping`, `Go to step…`, `Save and run`, `Cleared`, `Still present`, and `Changed`.

---

## UI Considerations

Applicable state considerations (probe: 44 across 6 surfaces — findings table, summary/filters, record drawer, compare editor, rerun loop, run picker): 44 resolved explicit, 0 backstop, 0 unresolved

| Category | Element(s) | Status | Resolution / Reason |
|----------|------------|--------|---------------------|
| empty | findings list, compare editor | ✅ covered | A saved compare step with no findings shows the documented empty copy; an editor with no keys or mappings shows explicit empty rows with `Add key` / `Add mapping` actions. |
| loading | findings list, source-row drawer, run picker, editor reference columns | ✅ covered | Use existing shimmer/skeleton treatment for table rows and inline `Loading…` status; disable paging/filter submit while loading and retain the last stable content where possible. |
| error | findings list, source-row drawer, editor save, rerun | ✅ covered | Show an inline `role=alert` error using `danger` styling, preserve entered form values, and offer `Retry loading findings` or `Save and run` again without silently discarding changes. |
| populated | summary, category chips, findings table, side-by-side record drawer | ✅ covered | Summary counts sit above the table; findings render as bounded backend pages of 100; selected finding opens the full aligned expected/actual record view. |
| partial | missing/unexpected/duplicate findings, one-sided columns, partial source rows | ✅ covered | Render an explicit `Absent` side rather than a blank cell; list one-sided columns as neutral metadata; show duplicate groups up to the configured cap with total count. |
| overflow | findings table, source-row drawer, composite keys, long values | ✅ covered | The workbench scrolls horizontally for wide tables; cells and headers truncate with title/tooltips; drawer content scrolls independently; long keys remain readable in monospace with wrapping only in detail view. |
| zero-one-many | category chips, key pairs, field mappings, findings pages | ✅ covered | Singular/plural copy uses `1 finding` vs `N findings`; zero key/mapping rows show add affordances; one row remains visually stable; many rows scroll within the editor section. |
| long-text | raw values, field names, step names, errors | ✅ covered | Use truncation in dense table cells and tooltips for full values; wrap source values and errors in the drawer; preserve field/step names without layout overflow. |
| empty | run history / compare entry points | ✅ covered | If no saved run has compare findings, hide or disable `Open findings` and explain that a successful compare run is required. |
| loading | rerun status strip | ✅ covered | Keep the current run visible while the new run is pending/running, show the existing live status treatment, then switch to the new run only after persisted findings are available. |
| error | rerun / source snapshot unavailable | ✅ covered | A failed rerun remains a distinct run and displays its error; the originating finding state is not claimed as cleared. |
| populated | vs-previous-run strip | ✅ covered | After rerun, show per-category count deltas and the originating finding status: `Cleared`, `Still present`, or `Changed`. |
| partial | filters and exact composite keys | ✅ covered | Category, field, and one exact-match input per key column remain independently visible; no partial-key search is implied. |
| overflow | editor sections and drawer | ✅ covered | Keep the compare form in transform mode with vertically scrollable sections; use a full-width compare workbench and a bounded detail drawer rather than squeezing columns. |
| zero-one-many | summary counts | ✅ covered | Always show all summary categories, including zero counts, so absence is distinguishable from unavailable data. |
| long-text | source snapshot values | ✅ covered | Show all source columns with mapped/compared columns pinned first; values wrap in the detail view and can be copied using the established cell interaction pattern. |
| empty | vs-previous-run strip (first or earliest run) | ✅ covered | With no previous run, hide count deltas and show `First run, nothing to compare against`; no Cleared/Still present/Changed status is shown. |
| partial | vs-previous-run strip (unmatched step) | ✅ covered | If the new run has no findings for the compare step (step removed or renamed, or the run failed before compare), show `Can't compare with the previous run: the compare step has no findings in this run` with a link to the run's error. Never show `Cleared`. |
| zero-one-many / overflow | run picker | ✅ covered | Newest first; each entry shows run time, status and its compare counts; cap at 50 with `Show older runs`; reuse the existing `RunHistory` list. |
| populated | originating finding status | ✅ covered | `Changed` = same key and field but a different category or field result, or different expected/actual values. `Still present` = identical category, field result and values. `Cleared` = no finding for that key and field in the new run's compare step. |

---

## Visual Hierarchy

The primary visual anchor is the findings table in the full-width compare workbench: summary counts and filter chips establish context above it, the table's key/field columns lead each row, and the selected row opens the secondary record-detail drawer. The `Run comparison` action is the primary toolbar action; semantic finding highlights support scanning but never compete with the table or selected finding detail.

## Interaction Contracts

- **Entry and navigation:** Add `compare` as a full-width workbench mode only when the selected step is a compare step and a saved run has findings. Expose `Open findings` from the compare-step badge, run bar, and eligible runs inspector. Preserve the selected run and step when switching between transform and compare modes.
- **Filters and paging:** Category chips are both count displays and filters. Field selection and exact-match inputs for every key column update the backend query and reset offset to zero. Use the backend's exact full normalized composite key semantics; do not implement partial-key matching. Page findings, not grouped records, at 100 rows per page.
- **Diff semantics:** Table columns are key columns, field, expected, actual, delta, and tolerance. `different` cells use danger highlight; `tolerated` cells use warning highlight and show delta plus effective tolerance. Missing/unexpected rows show a labelled absent side; duplicate rows show `duplicate`/`null_key` reason and row count.
- **Finding detail:** Selecting a finding opens a drawer or equivalent right-side detail panel. It requests all findings for the exact key plus run-scoped raw source rows. Align expected and actual by mapped column, pin compared columns first, highlight every differing cell, and never read current files for historical evidence.
- **Editor:** Configure the compare step in transform mode with named-input picker, reorderable key pairs, normalization toggles, automatic same-name fields, ignore/tolerance controls, add-mapping rows with reusable expression controls, `include_matches`, and `fail_on`. Show `reference_steps` read-only with a recipe link. Round-trip unrendered params unchanged.
- **Edit loop:** From a finding, `Edit field mapping`, `Edit key mapping`, or `Go to step…` opens the appropriate transform editor location. If edits are unsaved, use `UnsavedChangesNotice`; save before running. Rerun creates a new immutable run. After persisted results arrive, show count deltas and the originating finding's cleared/still-present/changed status.
- **Keyboard and accessibility:** Reuse `Dialog` focus trapping and Escape behavior for modal surfaces; provide visible focus rings from the global theme; label every input and icon-only action; make table rows and drawer actions keyboard reachable; expose loading/error/status updates with `role=status` or `role=alert`.
- **No destructive data editing:** Compared values and historical findings are read-only. Corrections happen only by editing the recipe mapping/step and creating a new run.

## Registry Safety

No registry is used. The project has no shadcn initialization and no third-party component blocks are permitted for this phase.

## Checker Sign-Off

- [x] Dimension 1 Copywriting: PASS
- [x] Dimension 2 Visuals: PASS
- [x] Dimension 3 Color: PASS
- [x] Dimension 4 Typography: PASS
- [x] Dimension 5 Spacing: PASS
- [x] Dimension 6 Registry Safety: PASS
- [x] Dimension 7 Inventory Provenance: PASS

**Approval:** approved 2026-12-17 (gsd-ui-checker, revision 2)
