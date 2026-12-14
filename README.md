# Refinery

> *Clean messy data once. Replay it forever.*

Refinery is a **local-first data workbench** for exploring, cleaning, and transforming tabular data.
Refinery is for people who clean recurring exports: operations and finance teams can review and rerun a workflow in the desktop app, while analysts and data engineers can version the same recipe and run it from a terminal or CI. Save cleanup steps once, check what changed in the next file, and keep the source data untouched.

**Release status:** Refinery is available to build from source. Linux `.deb` packaging has an automated smoke test; macOS ARM64 and Windows x64 have bundle workflows but still need installed-app verification. Signed production releases and automatic updates are not available yet.

[Features](#features) · [Try a sample](#try-it) · [Automation](#automate-recurring-runs) · [Headless runs](#headless-runs) · [Build from source](#quick-start) · [Roadmap](#roadmap)

> Workflows are ordered lists of saved steps. Imports become immutable Parquet
> snapshots; DuckDB runs transforms, profiles and exports against them. The runner
> checks each input's schema and reports drift on rerun. See [resource limits](#resource-limits)
> for data sizes and the [roadmap](docs/ROADMAP.md) for what's next.

---

## Try it

Open **Refinery → Open sample** to try the guided [monthly orders workflow](examples/sample-orders/README.md).
The sample comes with a 12-step cleanup, a price list to join, and next month's export. The home screen also offers
[contact list cleanup](examples/sample-contacts/README.md), a [stock reorder report](examples/sample-inventory/README.md),
[bank statement reconciliation](examples/sample-reconciliation/README.md), and [support response triage](examples/sample-support/README.md).

| If you want to… | Start here |
|---|---|
| Combine two formats and check a weekly rerun | [Support response triage](examples/sample-support/README.md) appends email CSV and chat JSON, keeps missing reply times visible, and includes a companion summary recipe. |
| Learn a particular step or SQL expression | The [Step Lab](examples/step-lab/README.md) has six importable lessons with expected outputs and a map covering all 32 catalogued steps. |
| Try the workflow on a larger file | [Generate a million-row messy orders CSV](examples/sample-orders/LARGE-DATA.md) and run it through the same monthly orders workflow. |

![Refinery home screen with the built-in sample projects](docs/screenshots/sample-gallery.png)

Run the orders workflow, then switch to **Result** to see its output. The first export goes from 39 rows to 30.
Use **Runs** to compare it with the next month's run or save a self-contained HTML report. In **Recipe → Versions**,
compare an earlier YAML recipe with the current one or restore it as a new version.

![Monthly orders workflow with all 12 steps applied and the 30-row result](docs/screenshots/workflow.png)

[Screenshot: YAML version comparison and restore](docs/screenshots/recipe-versions.png)

## Automate recurring runs

In a workflow, open **Automate** and choose an inbox folder and filename pattern, such as `incoming-*.{csv,json,parquet}`. Run when
new files arrive, or check the folder on a schedule using a preset or a five-field cron expression in local time.
Existing files are skipped when you set up the inbox. **Run now** checks for new, settled files; use **Inbox jobs** to retry a specific attempt or approve a column mapping. An interrupted job never retries on its own. Check whether its output was published before retrying.

Refinery identifies a file version by its path, size, and modification time. It waits at least three seconds after the last modification. For reliable hand-off, write elsewhere on the same filesystem and rename the finished file into the inbox. After downtime, missed schedule times produce one catch-up scan, not separate runs at each missed time. Nonexistent local times are skipped at the spring clock change; repeated local times can each trigger a check in autumn, but a file version is not processed twice.

Automations use the workflow's selected reference datasets. Optionally write CSV, XLSX, or Parquet to a separate directory, with `{input}` or a date in the filename. Existing output is never overwritten: select a different destination or move the existing file before retrying. Publishing without replacement requires a destination filesystem that supports hard links.

![Automate inspector with a saved daily inbox schedule and a Run now button](docs/screenshots/automation.png)

The desktop checks while the app is open. To use those same settings without a window, close the app and run
`refinery-backend automate` against its data directory (`REFINERY_DATA_DIR`, default `~/.refinery`). Each data
directory allows one writer: the desktop, automation worker, headless run, and restore command refuse to open a
directory that's already in use. Stop the other process or use a different directory. Don't remove the internal
`.refinery-writer.lock` file; its presence doesn't mean a writer is active. For an independently managed job,
export a recipe and run it from your OS scheduler or CI.

## Headless runs

`workflow.v1` is the only supported recipe format. These YAML recipes run without the desktop app, using the same engine and column-matching rules:

```bash
refinery-backend run --recipe examples/monthly-customers.recipe.yaml \
  --input examples/monthly-customers-next.csv --out clean.csv --fail-on-drift
```

It keeps its own data directory (`~/.refinery-cli`, or `--data-dir`) so contracts, drift baselines and the step cache persist between runs. Supply the primary file as `--input FILE` and each named reference as `--input NAME=FILE`, for example `--input prices=prices.csv`.

If the recipe omits `inputs:` or leaves the primary input's columns unspecified, the first run captures its schema. Use a representative first file: later runs with the same recipe name, input key and data directory reuse that contract. Renaming a required column can then exit `2` rather than failing inside a step. Explicit recipe columns override the captured schema.

For a database destination, use `--target-file target.json` instead of `--out`. For example,
`{"type":"sqlite","filePath":"clean.db","table":"customers"}` creates or replaces the `customers` table.
Use `type: "postgres"` or `"mysql"` with a `dsn` and `table` for a server database; keep files containing credentials private.
`--report run-{yyyy-mm-dd}.html` writes a run report, including for rejected runs.

Exit codes: `0` success, `1` failure, `2` needs a column mapping decision, `3` rejected by a data check or by
`--fail-on-drift`, `64` invalid CLI arguments. Exit `3` leaves the destination and previous baseline untouched.
Drift is advisory without `--fail-on-drift`. In **Contract**, set an emptied-values limit (`max_emptied` on a recipe
column) to fail when the run reports more newly emptied values than allowed. This uses per-step net null increases,
not a count of distinct rows affected.

### Resource limits

Refinery processes snapshot-backed data in DuckDB, which can spill to disk for supported operations. At startup the
backend sizes its engine from the host and logs the result (`engine budget: …`): a quarter of physical memory
(256 MiB–8 GiB), half the CPUs (2–8 threads) and half the free disk space under the data directory for spill files
(1–64 GiB). These are cooperative limits, not an OS-level cap. Override them with `REFINERY_DUCKDB_MEMORY` (e.g.
`4GB`), `REFINERY_DUCKDB_THREADS` and `REFINERY_DUCKDB_SPILL`.

Reference measurement (Linux, 16 CPUs, 27 GB RAM, NVMe): a 1.3 GB, 20M-row CSV ran import, trim, lowercase, a full sort,
deduplication, group-by and export headlessly in about 34 s. On that snapshot, the first grid page took about 0.9 s
for a numeric sort or filter and 2.2 s for free-text search across all columns. These are measurements, not size or
speed guarantees. Reproduce them with `make bench-large` (`REFINERY_BENCH_ROWS` changes the size). Allow disk
space for snapshots, intermediate results and spill; the amount depends on the recipe and data.

Back up and restore: `refinery-backend restore <archive>` restores a backup from the app's sidebar into an empty data directory (`REFINERY_DATA_DIR`, default `~/.refinery`) while the app is closed. If the restore process is interrupted before it finishes publishing, rerun the restore against the same data directory; it rolls back the unfinished attempt before retrying. Do not remove the restore files manually.

`refinery-backend restore --verify <archive>` checks archive integrity, SQLite integrity and the presence of archived snapshots referenced by the database. It does not scan Parquet contents or verify snapshots outside the data directory. Invalid archives are rejected before publishing restored data.

### Scripts and assistants

Machine-readable commands let scripts, CI jobs and AI tools write and check recipes without guessing. None needs the desktop app, and none writes anywhere except standard output and a throwaway scratch directory.

| Command | What it does |
|---|---|
| `refinery-backend steps [--json]` | Lists every step with its parameters, an example and the [expression language](#expression-language). |
| `refinery-backend schema` | Prints a JSON Schema for `workflow.v1` recipes, generated from the same catalog. |
| `refinery-backend validate --recipe FILE [--json]` | Checks a recipe without data and reports errors by step number, step ID and field. Exit `0` valid, `1` invalid. |
| `refinery-backend inspect --input FILE [--samples]` | Prints row count, inferred column types, null and unique rates, patterns, detected issues and suggested steps as JSON. **No cell values** unless you add `--samples`. |
| `refinery-backend generate --input FILE [--out FILE] [--json]` | Drafts a recipe from an issue scan of the file: trim, lowercase, email validation, duplicate removal, plus a disabled date-parsing step where formats are mixed. Needs no model and reads no cell values. Problems it can't fix safely (mostly empty columns, mixed types, outliers) are listed for review. It never runs the recipe, so check the draft with `preview`. `--out` refuses to overwrite a file. The desktop app offers the same draft as **Draft from scan** next to *Cleanup presets*: preview each proposed step, then add the ones you want. With `--ai` the draft is refined by a model (see [Optional AI assistant](#optional-ai-assistant)). |
| `refinery-backend preview --recipe FILE --input FILE [--limit N]` | Runs the recipe on a scratch copy and prints JSON: rows in and out for every step, values emptied, drift, and the first `N` result rows (default 10, at most 100). Exit codes match `run`. |
| `run … --json`, `test … --json` | Add a JSON summary on stdout. Exit codes and stderr messages are unchanged. |

`preview` and `inspect` use a temporary data directory, so they never change a contract, baseline or step cache. `preview` returns result rows, so use it only with data you are willing to show the caller. The catalog is checked by tests against the engine's operation list and against every shipped example recipe.

#### Optional AI assistant

Off by default; nothing leaves your computer until you set a provider up and approve a request. In **Draft from scan**, choose **Set up…** and pick one:

- **Claude or ChatGPT subscription:** Refinery runs your own logged-in `claude` or `codex` command. Subscriptions do not include API access, and Refinery never sees or stores your login. `claude` runs with every tool disabled; `codex` has no such switch, so it runs in a read-only sandbox and can still read files on your computer.
- **OpenAI-compatible server or API:** OpenAI, OpenRouter, or a local server such as Ollama or LM Studio (a local address keeps data on your computer, and *Local only* refuses anything else).
- **Anthropic API:** needs an API key, billed separately from a Claude subscription.

API keys go in the operating system's keychain, or are read from an environment variable you name; they are never in the settings file, recipes, backups or logs. If the system has no keychain, use the environment variable.

Before the first request the app shows the exact text it will send: the file's columns, inferred types, null and unique rates, detected problems, the step catalog and the starting draft. **No cell values are sent**, and the app refuses to send a profile that contains them. The server rejects a request whose text differs from the one you were shown. The model only proposes steps: a reply that fails validation is retried once and then reported, never used, and you still preview and add each step yourself.

From a terminal: `refinery-backend generate --input FILE --ai claude --goal "ready to import"` (or `--ai codex`, or `--ai openai --model M --base-url http://localhost:11434/v1`, or `--ai anthropic --model M --key-env ANTHROPIC_API_KEY`). It prints what it is sending to stderr. Whether a provider writes good recipes is unproven beyond a small first experiment; see [Phase 22](docs/ROADMAP.md#phase-22--assisted-step-suggestions-byok).

#### Expression language

`derived` and `filter_rows` steps take a **SQL expression**, written with `lang: sql`:

```yaml
- {id: total, type: transform, op: derived, outputColumn: line_total,
   params: {lang: sql, expression: "round(quantity * unit_price, 2)"}}
- {id: billable, type: transform, op: filter_rows,
   params: {lang: sql, expression: "status IN ('paid', 'shipped') AND unit_price > 0"}}
```

It is typed: arithmetic (`+ - * /`, `//` for integer division, `%`), `AND` / `OR` / `NOT`, comparisons, `IN`, `BETWEEN`, `LIKE`, `CASE`, `coalesce`, `CAST` / `TRY_CAST`, and string, number and date functions such as `lower(trim(name))`, `year(d)` or `date_diff('day', a, b)`. Text goes in single quotes and `=` tests equality; double quotes name a column. An empty value is NULL and propagates (`NULL * 2` is NULL, and `qty <= 5` is not true when `qty` is empty); use `coalesce(qty, 0)` to say what an empty value should mean. In a filter, an empty result counts as not true, so *keep* drops those rows and *remove* keeps them. See `examples/line-totals.recipe.yaml`.

**Common cleaning as one step.** Most cleaning that might call for its own step is a single `derived` expression, and the editor's **Insert an example** picker (and `refinery-backend steps --json`, under `cookbook`) lists 18 tested ones: keep only digits, collapse repeated spaces, first characters, join columns, fill from another column, round an amount, number from text with a currency symbol, divide without failing on zero, parse a day/month/year date, year and month, days between dates, label by threshold, strip accents, domain of an email, treat empty text as missing, and filters for a date window, a list of values and "present". Each is run against the engine by a test. What an expression cannot do is work across rows (fill down, rank, running totals, unpivot); those would be new steps, added when a real workflow needs one.

A SQL expression is parsed by DuckDB and accepted only if every part is on an allow-list, so it cannot read files or the environment, run subqueries, aggregates or window functions, or use anything that changes between runs (`random`, `now`, `current_date`, `uuid`): a replayed run must reproduce the original. Use a fixed date instead of today's. `refinery-backend steps --json` lists the allowed functions, and `validate` checks an expression before any data is read; a misspelled column is reported when the step previews or runs, with DuckDB's suggestion.

Every `derived` and `filter_rows` step must set `params.lang: sql`. The earlier classic language is no longer supported. Rewrite old expressions before adding the flag: use `=` instead of `==`, `CASE` instead of `if(a, x, y)`, and `coalesce` when a missing value should count as empty text or zero.

### Suggest a fix for a failed run

When a run fails, **Suggest a fix** (under the failed run in **Runs**) explains the failure from what the run recorded: the failed check, rows in and out of every step, and values each step emptied. It reads no cell values, uses no model, and changes nothing until you add a step.

- **Duplicate keys** (unique check): proposes removing duplicates by those columns before the check, and points at a join that grew the row count.
- **Fill rate** (not-null check): names the step that emptied the column and how many values; also offers a placeholder fill, labelled as inventing data.
- **Row count**: points at the step that removed or added the most rows.
- **Other errors**: guidance for a missing column, a mapping decision or an emptied-values limit; nothing is invented for errors it doesn't recognise.

A proposed step is added right before the step that failed. Run again to see whether it worked. Model-assisted fixes are not built.

### Recipe regression cases

`refinery-backend test --recipe FILE --cases DIR` runs a recipe against case folders, each with a `case.json` (inputs, expected exit code, expected output CSV), and prints a row diff on failure. See `examples/sample-reconciliation/cases`.

## Architecture

```
src/
  ui/          TypeScript + React (Tauri frontend)
  backend/     Go — business logic, file I/O, ordered step execution
src-tauri/     Tauri (Rust) — OS shell, IPC bridge, native windows
```

> **Note:** Tauri requires its Rust crate at `src-tauri/` (CLI convention).  
> Architecture docs refer to this layer as `src/tauri/`.

### IPC flow

```
React UI  ──invoke()──▶  Tauri command  ──HTTP──▶  Go sidecar (localhost)
```

The Go backend binds to a random loopback port and hands the Tauri shell the port and a fresh per-launch token. The shell proxies backend calls with that token; the frontend also authenticates its live event stream. SQLite holds workflow, run, and dataset metadata; tabular snapshots live in Parquet.

---

## Quick Start

### Prerequisites

| Tool | Version |
|------|---------|
| Node.js | 20.19+ or 22.12+ (Vite 8 requirement) |
| Go | ≥ 1.26.12 |
| Rust | stable (via `rustup`) |
| Tauri CLI | `npm install` installs it |

### Install dependencies

```bash
npm install          # JS / Tauri CLI
go mod download      # Go deps
```

### Dev mode

```bash
npm run dev          # Rebuilds the Go sidecar, then starts Tauri + UI hot-reload
```

### Run tests

```bash
go test ./...        # Go unit tests
npm test             # Frontend tests (Vitest)
make test-db         # Database exporter tests against MySQL and Postgres (needs Docker)
make bench-large     # Opt-in large-data benchmark (see Resource limits)
```

For the local bug-finding pilot, use `make test-properties`, `make test-fuzz`, and `make test-mutation`.
See the [testing guide](docs/GENERATIVE-TESTING-PLAN.md) for scope, schedules, results, and replay instructions.

### Production build

```bash
npm run build        # Rebuilds the Go sidecar, then bundles the Tauri app
```

Linux produces a `.deb`. The [native bundle workflow](.github/workflows/desktop-bundles.yml) is configured for
macOS ARM64 DMG and Windows x64 NSIS candidates; see [release checks](docs/RELEASE-CHECKS.md) for build requirements.
These candidates are not signed production releases and do not auto-update.

---

## Project Structure

```
src/
  backend/
    domain/      Core types: Dataset, Workflow, Step, Run, Binding, Issue, Artifact
    profiler/    Auto-profiling + issue detection
    importer/    File and database importers
    transform/   Column and row transforms
    binding/     Schema matching, approval validation, canonical column mappings
    workflow/    Deterministic saved-step plan compilation
    exporter/    File and database exporters
    store/       SQLite metadata store
    scheduler/   Concurrent job queue with priority classes
    recipe/      YAML workflow recipe serialisation
    automation/  Inbox matching and cron schedules
    backup/      Data-directory archives and restore
    report/      Standalone HTML run reports
    samples/     Embedded projects and data
    server/      HTTP IPC server
    events/      WebSocket event hub
    duckdb/      DuckDB SQL engine integration
    sqlident/    Identifier quoting for external SQL databases
    datalock/    One-writer lock on the data directory
    sysinfo/     Memory and disk budgets for the engine
    catalog/     Step catalog, recipe JSON Schema and per-step recipe validation
    main.go      Sidecar entry point (desktop, `run`, `test`, `restore`, `automate`)
    testcmd.go   `refinery-backend test`: recipe regression cases
    generate/    Draft recipes from an issue scan (no model)
    diagnose/    Explain a failed run and propose fixes from its record
    assist/      Optional model providers (API, local, subscription CLI), key storage, refinement
    agent_cmds.go  `steps`, `schema`, `validate`, `inspect`, `generate`, `preview`
  ui/
    src/
      api/       IPC wrappers (one file per backend domain)
      store/     Zustand state stores
      hooks/     Shared React hooks (run stream, step cursor, backend events)
      components/  Shared UI components
      views/     Full-page views (Home, Workspace, Workflow, Profile, Chart, Grid, …)
      types/     Shared TypeScript types
src-tauri/
  src/
    main.rs      Tauri entry point
    lib.rs       App setup + plugin registration
    commands.rs  invoke_backend Tauri command
    sidecar.rs   Go sidecar lifecycle management
```

---

## Data Model

| Term | Meaning |
|------|---------|
| **Dataset** | Immutable snapshot of tabular data |
| **Step** | A single transformation (filter, rename, parse, …) |
| **Workflow** | Ordered steps and their input contracts |
| **Run** | One execution of a Workflow against its bound inputs |
| **Schema Binding** | Mapping that reconciles a new file's columns to a saved Workflow's schema |
| **Issue** | Auto-detected data quality problem with a suggested fix |
| **Artifact** | A result attached to a run, such as its output dataset |
| **Recipe** | YAML serialisation of a Workflow for sharing or version control |

---

## Features

| Area | Available today |
|---|---|
| **Import** | CSV, TSV, XLSX, JSON, and Parquet; SQLite, MySQL, and PostgreSQL tables or queries. Preview worksheet selection and delimited-file options before saving a snapshot in a project or workflow. |
| **Export** | CSV, XLSX, Parquet, or a table in SQLite, MySQL, or PostgreSQL. A database export creates or replaces the named table. The headless runner also supports dated file and report names. |
| **Profile and visualize** | Column types and patterns, null and distinct rates, numeric summaries and percentiles, top values, string lengths, duplicate rows, candidate keys, and suggested fixes. Charts include histograms, categorical counts, and date distributions. |
| **Explore data** | Paged grid with search, filters, sorting, column pinning, arrow-key navigation, full cell values (including JSON), and compact rows. Turn grid filters or sorting into reusable steps. |
| **Build workflows** | Save and reorder steps, inspect data before or after a step, and preview how an edit or toggle changes the result. Turn suggested fixes and cleanup presets into editable steps. The original data stays unchanged. |
| **Rerun safely** | Remember a primary input and named references. Contracts define types, required fields, and aliases. The CLI keeps the first captured primary schema when none is declared, so a later column rename can ask for review. Compare schema, values, and statistics against prior successful runs and set drift policies per column. |
| **Inspect runs** | Follow live progress and review input mappings, step counts, and comparisons. Failed checks name the step; duplicate-key and fill-rate checks can show sample row positions without exposing cell values. Replay a successful run with its captured recipe and snapshots. View reusable reports inline or export them to HTML. |
| **Share and version** | Import and export `workflow.v1` YAML recipes. Compare saved recipe revisions and restore one as a new revision without rewriting run history. Revision numbers track edits, not the recipe file format. Use named references to make recipes portable. |
| **Automate** | Watch an inbox pattern or use presets and five-field cron schedules in local time. Review mappings or retry specific inbox jobs, and publish templated output files without overwriting an existing file. Run the inbox worker without a window, or run standalone recipes from a shell, scheduler, or CI. |
| **Learn by example** | Guided projects cover monthly orders, contact cleanup, inventory, [bank reconciliation](examples/sample-reconciliation/README.md), and [support triage](examples/sample-support/README.md). |
| **Manage projects and storage** | See disk usage and preview cleanup, which preserves run inputs, outputs, and check evidence. Each data directory allows one writer. Verify a backup archive before restoring it, and retry an interrupted restore without manually clearing the destination. |

### Step catalog

See the [Step Lab coverage map](examples/step-lab/README.md#operation-coverage-map) for a runnable recipe using each step.

- **Text cleanup:** trim, lowercase, uppercase, title case, find/replace, fill blanks, and map values with suggested groups for similar spellings.
- **Parsing and extraction:** parse dates, numbers, currency, booleans, and JSON; extract domains or regex matches; split text; validate email addresses, URLs, or regex patterns.
- **Reshape:** filter, deduplicate, sort, slice, select/drop/reorder columns, rename, and cast. Join on keys (inner or left) or union by column name.
- **Summarize:** group and calculate counts, distinct counts, sums, averages, minima, and maxima. Pivot explicit categories into named columns so missing categories don't change the schema.
- **Apply corrections:** [replace one text field by exact key](docs/KEYED-CORRECTIONS.md) from a bound reference snapshot. Preview the change count and reject ambiguous keys without editing the source.
- **Compute:** use typed SQL expressions for derived columns and row filters, or write a SQL step against `input` in an isolated DuckDB sandbox without file or network access.
- **Enforce quality:** stop a run on duplicate keys, insufficient fill rate, row-count bounds, or an exceeded emptied-values limit. Headless runs can also refuse to publish on input drift.

## Roadmap

Distribution is the next release priority. The remaining gates are clean-machine install and workflow checks, platform signing and macOS notarization, and a verifiable update path. See [release checks](docs/RELEASE-CHECKS.md) for the verification matrix and [Features](#features) for what's available today.

| Status | Roadmap item | Scope |
|---|---|---|
| Next | [10. Release readiness](docs/ROADMAP.md#phase-10--release-readiness) | Clean-machine installation checks and signed, verifiable upgrades. |
| Done | [20–21. Grid filter fix, recipe regression cases](docs/ROADMAP.md#phase-20--grid-filter-blankliteral-fix) | Blank and literal marker values filter separately; `refinery-backend test` checks recipes against case folders. |
| Evaluation pending | [22. Assisted step suggestions (BYOK)](docs/ROADMAP.md#phase-22--assisted-step-suggestions-byok) | Scan-based drafts and optional bring-your-own-provider refinement are built. The assistant is off by default; its quality beyond a small initial experiment is unproven. |
| Done | [23. Operation and expression expansion](docs/ROADMAP.md#phase-23--operation-and-expression-expansion) | Typed SQL expressions and a tested cookbook; additional operations require a demonstrated workflow need. |
| On hold | [16. Plugin architecture](docs/ROADMAP.md#phase-16--plugin-architecture-on-hold) | Pilot one isolated, versioned extension with explicit permissions and desktop/CLI parity. |
| Deferred | [19. JSON Lines import](docs/ROADMAP.md#phase-19--json-lines-import) | Revisit when a representative producer and fixture are available. |

The [reviewed backlog](docs/ROADMAP.md#reviewed-backlog-not-scheduled) and [ideas to explore](docs/ROADMAP.md#new-ideas-to-explore) are unscheduled. Candidates include headless input preflight, exception handoffs, run quality trends, and deeper backup verification.

See the [detailed roadmap](docs/ROADMAP.md) for completed phases, dependencies, and acceptance criteria, and [release checks](docs/RELEASE-CHECKS.md) for package and recipe parity verification.

## Licence

Refinery is free software under the [GNU Affero General Public License, version 3 only](LICENSE) (`AGPL-3.0-only`). Copyright (c) 2026 Jake Lehr. You may use, study, modify and redistribute it under those terms; a modified version that you distribute, or offer to users over a network, must be offered to them under the same licence with its source. The "Refinery" name is not licensed for use on modified versions. Third-party components keep their own licences; see [licensing notes](docs/LICENSING.md).
