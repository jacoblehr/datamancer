# Refinery roadmap

Refinery exists so a person can review a cleanup once and repeat it safely on later files. Everything on this page is
judged against that, and against one question: has a real user needed it?

Earlier phases, audits and their evidence are kept in [archive/ROADMAP-2026.md](archive/ROADMAP-2026.md).

## Now: put it in front of users

1. **Installable builds.** Run the [installed-app checks](RELEASE-CHECKS.md) on clean Linux x64, macOS ARM64 and
   Windows x64 machines: install, open a sample, run, export, relaunch. Ship unsigned beta builds to a small group
   before signing, notarization and an update channel, which remain gates for a public release.
2. **Watch five to ten people use it** on their own recurring exports. Record where the second run confuses them
   (choosing inputs, mapping a renamed column, understanding drift and checks) and what they try to do that Refinery
   cannot.

No new features are scheduled until that evidence exists.

## Next: simplify further, guided by those sessions

These reduce what users and maintainers have to understand. Each needs a design decision before it starts.

| Candidate | Why |
|---|---|
| One **Suggestions** list per dataset or failed run | Suggest steps (workflow), per-issue fixes (Profile), value groups (map values) and Suggest a fix (failed run) all propose steps from the same scan. Cleanup presets are gone; whether the remaining contextual entry points should become one list depends on what users reach for. |
| **The recipe file is the workflow** | The desktop keeps workflows in SQLite and exports YAML; the CLI uses YAML and its own data directory (`~/.refinery-cli`). Making the YAML file the saved form would remove import/export, a second data directory, and much of the versioning UI (git or plain file history could take its place). |
| Fewer steps | Retire catalogued steps that a one-line SQL expression already covers (the cookbook has 18), keeping only the steps users actually pick. |

## Not doing

Removed in the 2026-12 simplification, and not coming back without a named user who needs them:
the built-in AI assistant and model providers (external agents can use `steps`, `test`, `inspect` and `run --dry-run`),
MySQL and PostgreSQL import and export, cron schedules inside the app (use the OS scheduler with
`refinery-backend run`), saved report templates and snapshot reports (the HTML run report remains), and the separate
Charts tab (charts are part of Profile). The CLI's `validate`, `preview`, `generate` and `schema` commands became
`test`, `run --dry-run`, `inspect --draft` and `steps --schema`.

Closed rather than parked: plugins and an extension runtime, query dashboards and saved metrics, JSON Lines import,
chained recipes, append or merge exports, regression and simulation steps, a hosted service, and source write-back.
