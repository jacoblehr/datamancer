# Datamancer roadmap

Datamancer is a local-first workbench to transform, compare and verify data. Transformation is the foundation,
reconciliation is the main use case, verification sets it apart, and the CLI is how it reaches users. Its main users
are engineers running data migrations, implementation consultants and data engineers.

The promise: take two differently structured datasets, establish how they relate, find and explain every discrepancy,
and produce a verification report you can run again. All of this happens without uploading data or writing a bespoke
application.

Earlier phases and audits are recorded in the [2026 roadmap](archive/ROADMAP-2026.md) and the
[historical planning archive](archive/planning/README.md).

## Now: dataset comparison (milestone v0.3)

Acceptance criterion: *a user can load two differently structured CSV files, transform them into comparable
representations, identify every declared discrepancy, export a report and save the whole process to run again.*

### Available in source builds

- A two-input **compare step** with composite key mappings, field transforms, and numeric tolerances.
- **Findings and reports** with summary counts, CSV and JSON findings exports through the backend, an HTML run report,
  and CI-compatible exit codes for rejected runs. Try the [customer comparison quickstart](../README.md#compare-two-customer-exports-from-the-cli).
- An opt-in desktop **Compare** tab. Start a separate comparison from **Compare with…** in the input grid, or open the migration rehearsal sample. Data is still the default view.
- Inspect and export findings from policy-rejected runs. Compare with the previous completed verification, inspect the recorded comparison rule, or save a readiness report without source values.
- A [100k-record CLI correctness benchmark](MIGRATION-PILOT.md#before-recruiting) covering named inputs, missing and duplicate keys, and exact versus tolerated differences.

### Still to validate or build

- Finish native desktop validation and the [user pilot](MIGRATION-PILOT.md). Measure time to first verdict, setup friction, and recipe reuse during a second rehearsal.
- Complete intermediate value tracing where the recorded rule and original rows do not explain a blocker. Compare selected findings against an eligible previous run today; full cross-run exception classification and grouping are not yet available.
- Work through the [desktop UX backlog](frontend/ux-backlog.md). Fix the date text format first, because it makes Profile mistype parsed dates, then the stale run status after a recipe changes.

In parallel, and required before a public release: run the [installed-app checks](RELEASE-CHECKS.md) on clean Linux
x64, macOS ARM64 and Windows x64 machines, then ship unsigned beta builds to a small group. Watch five to ten people
reconcile their own data and record where they get stuck.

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
