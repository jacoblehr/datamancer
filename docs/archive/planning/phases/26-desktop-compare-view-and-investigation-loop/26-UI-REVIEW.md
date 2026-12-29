# Phase 26 — UI Review

**Audited:** 2026-12-18  
**Baseline:** `26-UI-SPEC.md` (approved UI design contract)  
**Screenshots:** not captured (no dev server on ports 3000, 5173, or 8080)  
**Interaction captures:** off (workflow.ui_interaction_capture is false)

---

## Pillar Scores

| Pillar | Score | Key Finding |
|--------|-------|-------------|
| 1. Copywriting | 3/4 | Most required copy is exact, but failed runs collapse into generic unavailable messaging and reference-step navigation lacks the contracted recipe link. |
| 2. Visuals | 2/4 | The workbench hierarchy is clear, but the drawer and finding rows are not implemented as robust interactive/dialog surfaces, and duplicate evidence is visually incomplete. |
| 3. Color | 3/4 | Semantic brand, danger, warning, success, and info tokens are used consistently; some dense states rely heavily on low-contrast gray metadata. |
| 4. Typography | 3/4 | Sizes stay within the contract, but the dense table/drawer uses `text-xs` broadly, weakening hierarchy and scanability. |
| 5. Spacing | 3/4 | Core spacing follows the 4px scale, with several arbitrary layout widths that make the dense workbench less predictable at narrow sizes. |
| 6. Experience Design | 2/4 | Loading/error/empty states exist, but failed-run handling, duplicate-group rendering, step navigation, and drawer interaction behavior have material gaps. |

**Overall: 16/24**

---

## Top 3 Priority Fixes

1. **Render failed and unmatched runs as distinct states** — users can lose the actual rerun error and cannot distinguish a failed rerun from a generally unavailable workbench — branch on terminal run status before the generic unavailable state and expose the selected run's error/details action.
2. **Render every returned source row in duplicate groups** — duplicate investigations currently show only the first expected/actual ordinal despite the contract requiring up to the bounded cap — iterate `expectedRowIds` and `actualRowIds` into separate aligned record groups and show totals/omissions.
3. **Make finding navigation and detail a real accessible interaction surface** — `Go to step…` only returns to the current transform editor, rows are focusable `<tr>` elements without button semantics, and the fixed drawer lacks dialog semantics/Escape handling — use a step chooser, interactive row semantics, and a focus-managed dialog/drawer.

---

## Detailed Findings

### Pillar 1: Copywriting (3/4)

- **WARNING** — `src/ui/src/views/workflow/CompareView.tsx:128-129`: failed/cancelled runs are rejected by `eligible` before their run error can be displayed. The UI-SPEC requires failed reruns to remain distinct and show their error, while this path only says `Compare workbench unavailable` / `A successful compare run is required...`.
- **WARNING** — `src/ui/src/views/transform/CompareOptions.tsx:157`: `reference_steps` are shown as operation names and explanatory text, but the contract calls for a link to edit them in the recipe panel. There is no actionable recipe link.
- **PASS** — `CompareView.tsx:133,136-138,141` contains the approved first-run, empty, findings-error, and source-row error copy, including `Run comparison`, `Retry loading findings`, and `Source rows could not be loaded...`.

### Pillar 2: Visuals (2/4)

- **WARNING** — `src/ui/src/views/workflow/CompareView.tsx:139`: findings rows are styled as clickable/focusable table rows, but have no `role="button"`, accessible name, or equivalent control semantics. This weakens the visual/interaction affordance for opening a finding.
- **WARNING** — `CompareView.tsx:141`: the source drawer aligns only `selected.expectedRowIds?.[0]` and `selected.actualRowIds?.[0]`. Duplicate groups therefore do not visually show all bounded records required by D-16; the drawer can look complete while silently omitting returned rows.
- **WARNING** — `CompareView.tsx:141`: the fixed source drawer is a custom `div`, not the existing dialog primitive, with no `role="dialog"`, `aria-modal`, focus trapping, or Escape behavior. This is especially risky at the `90vw` mobile width.
- **PASS** — `CompareView.tsx:131-140` establishes a clear hierarchy: title/primary CTA, rerun strip, summary cards, filters, findings table, and detail drawer.

### Pillar 3: Color (3/4)

- **PASS** — audited compare surfaces use semantic tokens (`brand`, `danger`, `warning`, `success`, `info`, and surface tokens); no hardcoded hex/rgb colors were found in the audited files.
- **WARNING** — `CompareView.tsx:139-141` uses gray text for most table metadata and non-differing source values (`text-gray-300/400/500`) while the table is entirely `text-xs`; on the dark theme this creates a weak distinction between field labels, values, and secondary metadata. Promote column labels/metadata to the established surface/text hierarchy rather than relying on gray shades alone.
- **PASS** — different/tolerated states correctly use danger/warning treatments in `valueClass` and `findingStateLabel` at `CompareView.tsx:25-37`, matching the contract's semantic status colors.

### Pillar 4: Typography (3/4)

- **PASS** — audited compare files use `text-xs`, `text-sm`, and `text-lg` plus `font-semibold`, matching the declared contract's 12/14/18px and 400/600-weight direction.
- **WARNING** — `CompareView.tsx:139-141` applies `text-xs` across headers, cells, drawer values, actions, and metadata. This keeps the workbench dense but gives the table and source detail too little typographic hierarchy for long field names and raw values.
- **WARNING** — `CompareOptions.tsx:146-157` puts many labels, controls, fail-on categories, and read-only reference content in a uniformly small treatment; section headings exist, but control grouping would scan better with stronger label/value differentiation while staying within the approved scale.

### Pillar 5: Spacing (3/4)

- **PASS** — `CompareView.tsx:131-141` and `CompareOptions.tsx:143-158` predominantly use the declared `p-2/p-3/p-4`, `gap-2/gap-3`, and `space-y-2/4` scale.
- **WARNING** — `CompareView.tsx:139` introduces `min-w-[900px]`; `CompareView.tsx:141` uses `w-[min(720px,90vw)]` and `grid-cols-[minmax(120px,1fr)_1fr_1fr]`. These arbitrary dimensions are defensible for overflow behavior, but they are not tokenized and make the layout harder to tune consistently across the desktop/mobile contract.
- **WARNING** — `CompareOptions.tsx:143-157` renders a long single-column editor with repeated bordered cards and nested controls but no explicit bounded section scrolling or responsive grouping beyond local grids. At narrower widths this is likely to become a tall, control-heavy surface.

### Pillar 6: Experience Design (2/4)

- **BLOCKER** — `CompareView.tsx:44,128`: `eligible` requires `run.status === 'succeeded'`, so a failed terminal rerun cannot render its failure state or preserve a useful compare context. This contradicts the plan/UI-SPEC requirement that failed reruns remain distinct and never falsely claim `Cleared`.
- **WARNING** — `CompareView.tsx:141`: duplicate source evidence is fetched but only the first side-qualified row is rendered; the required bounded duplicate-group investigation is incomplete.
- **WARNING** — `WorkflowView.tsx:349-357`: `onGoToStep={() => setMode('transform')}` does not list earlier steps or navigate to a chosen step as required by D-17; it merely opens the current selected step's editor.
- **WARNING** — `CompareView.tsx:133`: `!run.previousRunId || !previousSummary` renders `First run, nothing to compare against` even when a previous run exists but its summary failed to load or is unavailable. That conflates “first run” with “previous evidence unavailable.”
- **WARNING** — `CompareView.tsx:141`: source-detail retry is available, but the drawer has no dialog semantics/focus management/Escape close behavior, and the selected table row is a non-button `<tr>` with keyboard handling only for Enter.
- **PASS** — `CompareView.tsx:69-126` includes request ownership guards, loading roles, alert roles, retry actions, stable page content during list loading, and selected-detail reset on run/step changes.

---

## Files Audited

- `.planning/phases/26-desktop-compare-view-and-investigation-loop/26-UI-SPEC.md`
- `.planning/phases/26-desktop-compare-view-and-investigation-loop/26-CONTEXT.md`
- `.planning/phases/26-desktop-compare-view-and-investigation-loop/26-01-SUMMARY.md` through `26-10-SUMMARY.md`
- `.planning/phases/26-desktop-compare-view-and-investigation-loop/26-01-PLAN.md` through `26-10-PLAN.md`
- `src/ui/src/views/workflow/CompareView.tsx`
- `src/ui/src/views/workflow/compareInvestigation.ts`
- `src/ui/src/views/transform/CompareOptions.tsx`
- `src/ui/src/views/TransformView.tsx`
- `src/ui/src/views/WorkflowView.tsx`
- `src/ui/src/components/StepStack.tsx`
- `src/ui/src/components/RunHistory.tsx`
- `src/ui/src/views/workflow/RunBar.tsx`
- `src/ui/src/views/workflow/RunsPanel.tsx`

Registry audit was skipped because the project has no `components.json` / shadcn initialization, and the UI-SPEC declares no third-party registries.
