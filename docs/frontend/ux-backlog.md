# Desktop UX backlog

Open findings from the desktop UI audit (the running app, driven through the Playwright bridge in
`src/ui/e2e/fixtures.ts`, at 1440, 1024 and 800 px). Items already fixed are listed at the end for context. Each open
item says what was observed, why it matters, and the direction we expect to take. **Defect** means the UI shows something
wrong or misleading. **Friction** means it works but costs effort or attention. **Redesign** means a structural change
that needs a design decision first.

## Open

- **Mode controls are still spread out.** Data / Profile / Compare sit in the header, Input / Result in the grid bar,
  and four panels on the right. A run that succeeds shows its Result; a comparison held back by its gate stays where
  it was, because Compare is opt-in (see `e2e/compare.spec.ts`). Making both show their outcome the same way is part of
  redesign 1 below.

## Redesign (needs a design decision)

1. **Workflow screen layout.**
   - **Now:** a tab bar, a workflow header and a grid bar stacked on top of each other, beside a 224 px project sidebar
     and a 300 px step column.
   - **Proposal:**
     - a single command bar
     - the step list as the timeline, with Input and Result as its two ends (replacing the Input/Result toggle)
     - one Data / Profile / Changes control in the same place on every tab
     - Contract, Runs, Automate and Recipe merged into one workflow sheet
2. **Typed step creation.**
   - "+" or Ctrl+K opens a field where "trim" or "uppercase email" creates a step for the selected column with a live
     preview.
   - Nothing is saved until confirmed. Today, unconfigured steps are discarded when the editor closes, but they are
     still written to the recipe file while the editor is open.
3. **Compare as a reconciliation table.**
   - One row per key, with legacy ↔ replacement columns for each mapped field and differing cells highlighted.
   - The run outcome uses one vocabulary everywhere: Ready, Blocked, Error.
4. **Home as a launcher.**
   - Recent projects as dense rows showing the last outcome.
   - **Open file**, **Compare two exports** and **New project** at the same visual weight.
   - Samples in one row, drop a file anywhere in the window.
   - The hero, the "Local-first" pill and the licence footer move to About.

## Fixed in this audit
- **Dates** print one way everywhere (`transform.Text`): `YYYY-MM-DD` at midnight UTC, RFC 3339 otherwise. A parsed
  date profiles as a date. Text steps on date columns see this form (a behaviour change for those steps).
- **Profile** needs at least one value of a type before inferring it (a single float was read as boolean), and with
  the cursor on a compare step it points to Compare.
- **Stale status:** the run bar and Home say "Recipe changed since this run" when the run's recipe fingerprint differs
  from the workflow's.
- **Error text:** known backend messages read as sentences, others lose Go package prefixes, and run errors offer
  "Copy details". A blocked comparison says which findings held back the output. Column review names inputs, not IDs.
- **Ctrl+K** runs the workflow, switches views, goes to a column, and adds a column step ("trim email").
- **Step editor:** a saved step shows its operation with "Change operation…", Save waits for a change, and the
  preview follows the form without a Preview button.
- **Walkthrough** items tick when their result is on screen (a profile, a step's data, a run on every 2025-02 input).
- **Data** stays selected while a step is edited; **Compare with…** is offered at every cursor point.
- **Duplicates removed:** one Add step button, New workflow only in the top bar and sidebar, and the grid's column
  inspector shows a summary with a link to Profile.
- **Recipe panel** shows the recipe YAML read-only, with Open in editor.
- **Run history** rows lead with Open findings and Output; the other actions are under More.
- **Cell menu** (right-click or Shift+F10): show only or hide a value, make either a step, or copy it.
- **Compare setup** maps fields across case and common spellings, and flags pairs whose types differ.
- **Type glyphs** have a legend in their tooltip; **reduced motion** stops stream-in, scan and pulse animations.

- An unconfigured new step is discarded when the editor closes instead of breaking the workflow
  (`e2e/add-step.spec.ts`).
- **Compare findings:**
  - Missing and Unexpected rows say which side lacks the record.
  - Values drop the engine type tag (`DOUBLE:250.0` → `250.0`), and DECIMAL padding is trimmed.
  - The source drawer lines records up by the key and field mapping.
- **Blocked runs:** a run held back by its compare gate reads *Verified with blockers* in the run bar, Runs panel and
  history, and *Found blockers* on Home. It no longer shows *Failed* with the raw gate error.
- Compare and aggregate steps no longer report their nulls as emptied values.
- Disabled buttons look disabled (the base button styles had no disabled state).
- The grid's selection tools are icon buttons, so they no longer collide with the toolbar.
- The Import menu closes on Escape and draws above the workbench header.
- Filter values and inspector values show leading, trailing and repeated whitespace.
- **Suggest steps:** says when nothing is new, folds steps already in the workflow, and has a Cancel button.
- **Column review:**
  - It leads with the columns that need a decision and folds exact matches into one line.
  - A blocked run offers **Choose another input** instead of a disabled button.
- **Compare setup:** proposes an unambiguous shared key and labels the legacy and replacement sides.
- **Compare filters:** the five count cards became a row of filter chips.
- **Profile:** the four summary cards became one line, without the average null rate.
- **Column inspector:** no longer shows alphabetical min and max for text, or repeats the distribution as top values.
- The workflow title uses the space available.
- **Recipe panel:** wraps its path and command, and words the drift option the same way as Automate.
