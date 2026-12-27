# Phase 27: Value Trace, Benchmark, and Hardening

- **Status:** Proposed specification; implementation not approved here.
- **Depends on:** Phase 26 (desktop compare investigation).
- **Requirements:** TRACE-01, TRACE-02, BENCH-01, BENCH-02, BENCH-03.

## User outcome and scope

A migration reviewer can open a compare finding and explain how the two source values became the expected and actual values, and why the recorded rule produced that result. If the workflow loses row identity, the reviewer can see where the explanation stops. A repeatable, local, seeded 100k-record rehearsal demonstrates correctness and measures resource use through the production compare path, with matching desktop and CLI results.

Build on the existing compare investigation workflow and [CLI correctness benchmark](MIGRATION-PILOT.md#before-recruiting). The current benchmark measures wall time, max child RSS, and retained state; it does not by itself demonstrate time to first result or peak temporary disk use.

**Non-goals:** Reconstructing source-row lineage through aggregates or many-to-one joins; full cross-run exception classification or grouping; redesigning Compare or addressing unrelated desktop UX backlog; running the user pilot or satisfying the separate [installed-app release gate](RELEASE-CHECKS.md). This specification does not select a UI layout, CLI trace interface, storage design, or implementation plan.

## Acceptance criteria and evidence

| Area | Pass condition |
| --- | --- |
| Value trace | From a finding in a fixture with known transformations, inspect each side's original value and every changed intermediate value, in workflow order and identified by step. Verify the final expected and actual values and the recorded rule (including its tolerance when applicable) against fixture expectations. Include multiple changes separated by an unchanged step; the unchanged step must not appear as a value change. |
| Row identity | Exercise an aggregate and a many-to-one join that each break row identity. In each case the trace identifies the actual step where identity is lost and explains the limit; it does not select or imply a unique upstream row beyond that boundary. |
| 100k correctness | Run the seeded 100k-record fixture through the production compare path and publish an oracle-backed report. An independent oracle identifies expected findings by key and applicable field/category, not only by totals. Match every expected finding and detect every injected defect, with **zero missed defects and zero false findings**. Cover missing and duplicate keys, exact differences, and tolerated differences so a tolerated value is not treated as a blocker. |
| 100k scale | Record time to first result, total elapsed time, peak memory, and peak temporary disk usage during the run (not just disk use after it ends). The report identifies the build, environment, seed, fixture sizes, measurement boundaries, and command needed to reproduce it. The four measurements are required; resource and latency pass/fail budgets remain open. |
| Repeatability and retention | Re-run the same seed, inputs, and recipe; compare stable report content and finding order, with any run-specific metadata excluded explicitly. Reopen and replay an eligible retained run and verify the same evidence and result. Exercise the agreed retention boundary, verify expired or evicted artifacts are no longer available, and show that the product reports their unavailability without presenting stale evidence. |
| Cancellation | Cancel an in-flight benchmark run after work has begun. Verify a cancelled outcome distinct from completion or policy rejection, no successful publication or completed report from the interrupted attempt, and cleanup of that attempt's temporary files. Verify that eligible artifacts from earlier completed runs remain available and a subsequent run matches the oracle. Record cancellation-to-cleanup time without applying an unapproved threshold. |
| Desktop/CLI parity | Provide a matching sample migration project and desktop and CLI instructions. In both, open the differently shaped inputs, run the equivalent saved recipe, inspect the verdict and findings, and export the report. Compare both paths on the sample and on equivalent seeded benchmark inputs: the verdict, finding identities, categories, expected/actual values, summary counts, and stable report content must match. A policy rejection may be presented differently (desktop state vs. CLI exit status), but must mean the same thing and must not publish normal output. |

## Open questions

- What exactly does 100k count (per input or across both), what is the approved seed/defect mix, and how should the sample migration project relate to the benchmark fixture?
- What event counts as the first result, what processes and paths are in the measurement boundary, and what reference environment, run protocol, and latency/memory/disk budgets define acceptable scale?
- What evidence is retained for replay or trace inspection, for how long or under what quota, and what happens when original files move or change? Which report fields are legitimately run-specific?
- Which cancellation entry points must be covered, and what is the acceptable cancellation-to-cleanup time? Is explicitly labelled partial diagnostic evidence retained?
- Does CLI parity also require direct trace inspection or export? Which trace surfaces, export/redaction rules, and historical-run behavior for runs lacking trace evidence should be supported?

Sources: Phase 27 in the planning roadmap and [the tracked roadmap's “Still to validate or build” section](ROADMAP.md#still-to-validate-or-build).
