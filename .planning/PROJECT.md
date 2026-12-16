# Datamancer

Datamancer is a local-first desktop app and headless runner for inspecting, cleaning, and rerunning tabular workflows. The existing Go/DuckDB backend, Tauri shell, and React UI are the implementation baseline; this is not a greenfield rewrite.

**Core Value:** A user can review a transformation once and repeat it on later inputs without mutating the source data or guessing what was published.

## Current Milestone: v0.2 Recurring Cleanup

**Goal:** Teach reconciliation with existing capabilities, make keyed corrections repeatable, and evaluate a bounded JSON Lines input path. `v0.2` is a GSD milestone identifier, not a release/version bump.

## Requirements

### Existing capabilities

- Shared desktop/CLI `workflow.v1` runner, named inputs, column contracts, snapshot-backed steps, data checks, and exports.
- Gallery recipes, run provenance and replay, and durable unattended runs. See [the product roadmap](../docs/ROADMAP.md) for historical phases and evidence. Some of that baseline is in the current uncommitted working tree.

### Active

- See [REQUIREMENTS.md](REQUIREMENTS.md) and [ROADMAP.md](ROADMAP.md) for phases 17–19.

### Out of Scope

- No general scripting, graph editor, plugin runtime, source write-back, orchestration, or production channel work in this milestone.
- Phase 10 remains a parallel release gate; Phase 16 stays on hold. Neither is an implementation dependency for the shortlist.

## Key Decisions

| Decision | Rationale |
|----------|-----------|
| Keep product phase IDs 17–19 | Align GSD tracking with the existing roadmap rather than renumbering historical phases. |
| Keep `docs/ROADMAP.md` and `docs/ROADMAP-PLAN.md` as product intent | `.planning/` tracks the active slice, acceptance evidence, and execution state without drafting a second backlog. |
| One shared execution path and immutable source snapshots | Protect desktop/CLI parity and reproducible runs. |
| Require representative input and bounded, explicit type semantics before implementing JSON Lines | Avoid turning a targeted import addition into a general importer rewrite. |
