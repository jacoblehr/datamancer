# Datamancer roadmap

Datamancer is a local-first workbench to understand, prepare and check recurring exports: the file you receive again
and again. It also compares two datasets, for reconciliation and migration verification. Its main users are engineers
running data migrations, implementation consultants and data engineers.

The promise: open one export, see what is wrong with it, fix and check it, publish output that passes, and run the same
workflow on the next file. All of this happens without uploading data or writing a bespoke application.

Earlier phases and audits are recorded in the [2026 roadmap](archive/ROADMAP-2026.md) and the
[historical planning archive](archive/planning/README.md).

## Now: preparing recurring exports

The preparation flow is on `main` and in the v0.1.2 Linux prerelease. The macOS and Windows downloads are still v0.1.0,
which does not have it. The [README](../README.md#prepare-a-recurring-export) walks through it.

### Preparation

- **Open one file** (CSV, TSV, XLSX, JSON or Parquet) without creating a workflow first, then **Profile** it.
- **Affected rows** for whitespace, high-blank-rate and exact-duplicate observations.
- **Previewed fixes.** Applying the first one creates a workflow. The source file is not changed.
- **Checks** for unique keys, filled or nonblank values and row counts. A run that fails one is not published.
- **Publish output** from a passing run to CSV, XLSX or Parquet.
- **Run on a new file** in the desktop. A missing column that no step reads is left out and listed; one that a step
  needs asks for a mapping. Command-line, scheduled and watched-folder runs still require every column.

### Comparison and migration verification

Comparison stays supported. Existing recipes keep working.

- A two-input **compare step** with composite key mappings, field transforms and numeric tolerances.
- **Findings and reports**: summary counts, CSV and JSON findings exports, an HTML run report, a readiness report
  without source values, and CI-compatible exit codes for rejected runs. See the
  [command-line quickstart](../README.md#compare-two-customer-exports-from-the-cli).
- An opt-in desktop **Compare** tab, reached from **Compare two exports** on Home or **Compare with…** on a dataset.
- A [100k-record CLI correctness benchmark](MIGRATION-PILOT.md#before-recruiting).

### Still to validate or build

- **Keyboard and contrast defects in the preparation flow** on the Linux desktop (found on v0.1.2 in a container):
  Shift+Tab leaves modal dialogs; below about 1440 px wide, focus can land on controls hidden under the Runs panel;
  focus is lost after removing a step; and some warning, error and confirm-button text is under 4.5:1.
- **Desktop validation.** v0.1.2 has only been checked in a Debian 13 container. Run the
  [installed-app checks](RELEASE-CHECKS.md) on real desktops, including macOS ARM64 and Windows x64.
- **User evidence.** Watch five to ten people use their own data and record where they get stuck; the
  [migration pilot](MIGRATION-PILOT.md) is the protocol for the comparison side.
- Complete intermediate value tracing where the recorded rule and original rows do not explain a blocker. Compare
  selected findings against an eligible previous run today; full cross-run exception classification and grouping are
  not yet available.
- Work through the [desktop UX backlog](frontend/ux-backlog.md).

## Later

- **Verification:** declarative constraints, checks that span datasets, aggregate reconciliation, referential
  integrity, saved comparison baselines and fingerprints for inputs and recipes.
- **Professional reconciliation:** exception classification, approved discrepancy rules, historical trends,
  approval workflows, database connectors and reusable domain templates.

Each of these needs evidence from real users before it is scheduled.

## Simplification candidates

These reduce what users and maintainers have to understand. Each needs a design decision before it starts.

| Candidate | Why |
|---|---|
| One **Suggestions** list per dataset or failed run | Suggest steps (workflow), per-issue fixes (Profile), value groups (map values) and Suggest a fix (failed run) all propose steps from the same scan. Cleanup presets are gone; whether the remaining contextual entry points should become one list depends on what users reach for. |
| Fewer steps | Retire catalogued steps that a one-line SQL expression already covers (the cookbook has 18), keeping only the steps users actually pick. |

## Not doing

Removed in the 2026-12 simplification, and not coming back without a named user who needs them:
the built-in AI assistant and model providers (external agents can use `steps`, `test`, `inspect` and `run --dry-run`),
MySQL and PostgreSQL import and export, cron schedules inside the app (use the OS scheduler with
`datamancer-backend run`), saved report templates and snapshot reports (the HTML run report remains), and the separate
Charts tab (charts are part of Profile). The CLI's `validate`, `preview`, `generate` and `schema` commands became
`test`, `run --dry-run`, `inspect --draft` and `steps --schema`. In-app recipe versions and recipe export are gone:
a project is a folder, each workflow is a recipe file in its `workflows/` folder, and git keeps the history.

Out of scope for the product direction: general workflow orchestration, managed cloud ETL, a large connector catalogue,
spreadsheet replacement, BI dashboards, a custom programming language, a plugin marketplace or WASM extensions, a
chatbot as the primary interface, enterprise governance and real-time streaming. A graph editor is never required
for simple workflows.

Closed rather than parked: plugins and an extension runtime, query dashboards and saved metrics, JSON Lines import,
chained recipes, append or merge exports, regression and simulation steps, a hosted service, and source write-back.
