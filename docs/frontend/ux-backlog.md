# Desktop UX backlog

Open findings from the desktop UI audit (the running app, driven through the Playwright bridge in
`src/ui/e2e/fixtures.ts`, at 1440, 1024 and 800 px). Items already fixed are listed at the end for context. Each open
item says what was observed, why it matters, and the direction we expect to take. **Defect** means the UI shows something
wrong or misleading. **Friction** means it works but costs effort or attention. **Redesign** means a structural change
that needs a design decision first.

## Defects

### Dates are printed with Go's default time format

- **Seen:** after **Parse date**, Profile's top values read `2025-01-19 00:00:00 +0000 UTC` and the column reads
  "string · stored as date". The grid shows `2025-01-01T00:00:00Z` for date-only values.
- **Why:** dates come out in three different formats, and the profile gets the column type wrong. That undermines the
  product's claim to preserve types.
- **Cause:** the `datamancer_text` UDF (`src/backend/duckdb/udf.go`) and the Go cell path both use `fmt.Sprint` on
  `time.Time`. Profiling (`duckdb/profile.go`, `goTextSQL`) classifies that text, and the result does not match the date
  patterns.
- **Direction:** pick one text form for dates: `YYYY-MM-DD` at midnight UTC, RFC 3339 otherwise. Use it in both
  engines and in the reference oracle (`src/backend/reference`). This changes the output of text steps that run on date
  columns, so it needs a release note and updates to the parity tests. Don't patch it only in the UI.

### Profile misreads the compare findings table

- **Seen:** profiling the result of a compare step labels `delta` as "boolean · stored as float" and
  `actual`/`expected` as "boolean · stored as string".
- **Why:** with only a few distinct values the inference guesses wrong. Profiling a findings table is also of little
  use; the Compare tab is the right view.
- **Direction:** when the cursor is on a compare step, point Profile to Compare instead. Separately, require enough
  evidence before inferring a boolean.

### Status goes stale after the workflow changes

- **Seen:** after a step is edited, the run bar still says *Succeeded* and Home still says *Ran just now*, although the
  recipe no longer matches that run.
- **Direction:** compare the recipe hash in the run's provenance with the current recipe. If they differ, show
  "Recipe changed since this run" in the run bar and on Home.

### Internal error text reaches people

- **Seen:**
  - "step \"New step\": transform: op is required"
  - "compare findings matched fail_on"
  - the input contract ID (`main`) in the column review heading
- **Direction:** map backend error codes to plain sentences at the API boundary. Keep the raw text behind a "copy
  details" control.

## Friction

- **Ctrl+K only navigates.** Typing "trim" finds nothing. The palette should add steps (pre-filled from the selected
  column), jump to columns, switch views and run.
- **Editing a saved step reopens the operation picker.** A saved Trim offers eleven category chips and every other
  operation. **Save step** is enabled with no changes, and **Preview** is a separate button even on small local data.
  Edit a step's own parameters inline, preview live, and only offer "Change operation…" on request.
- **The walkthrough advances on clicks, not outcomes.** "Run next month's file" became current after one step was
  clicked. Tick each item when its result happens, such as a run on `orders-2025-02`.
- **Mode controls are scattered:**
  - Data / Profile / Compare in the header
  - Input / Result in the grid bar
  - the selected step
  - four right-hand panels
  - Details in the run bar

  While a step is being edited neither Data nor Profile is selected. The orders sample jumps to Result after a run;
  compare workflows stay on Input. **Compare with…** disappears in Result mode.
- **Duplicated controls and data:**
  - two add-step buttons (heading "+" and the dashed button)
  - several **New workflow** buttons on screen at once
  - clicking a cell opens a full profile panel that repeats the Profile tab
- **The Recipe panel never shows the recipe.** Show the YAML (read-only, with "Open in editor") beside the headless
  command.
- **Run history rows** give seven actions the same visual weight. Lead with **Open findings** / **Output** and put the
  rest in a menu.
- **Right-clicking a cell does nothing.** A context menu could offer filter to this value, exclude it, make it a step, or
  copy it.
- **Field auto-mapping in Compare setup** needs both the same name and the same type, so `email` and `qty`/`quantity`
  are left as *Not compared*. Match names case-insensitively and by common aliases, and flag a type difference instead
  of dropping the field.
- **Type glyphs** (`T # ~ D`) are cryptic. Use short labelled badges, or keep the glyphs and give them a legend
  tooltip.
- **There is no `prefers-reduced-motion` handling.** The card stream-in animations and the live scan overlay always run.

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
