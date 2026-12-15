# Simulated focus groups: recurring workflows

These are four task walkthroughs, not interviews, demand estimates, or observed human behavior. Each round separates what the product did from what an imagined participant might do. The evidence comes from shipped synthetic data, browser tests with a real Go backend and a substitute Tauri bridge, and CLI runs against a temporary directory. The browser checks do not verify installation, OS dialogs, or a real model provider.

## Round 1 — Operations: run this month's export without reusing the wrong price list

**Task:** Open **Monthly orders**, run January, then rerun with both February files. Review the differences. Finally, try March's file with the missing SKU field.

- **Observed:** January produced 30 rows from 39; February produced 31 from 43 with both February inputs selected, and surfaced input changes. The existing sample browser test also reaches a successful February run by changing only the primary input. The app has a separate **Reference prices** selector: leaving it alone retains the earlier snapshot. In March, **Schema Binding** reports the missing `sku` and disables confirmation. The run does not start. See the [sample](../examples/sample-orders/README.md), [browser walkthrough](../src/ui/e2e/sample.spec.ts), and [input controls](../src/ui/src/views/workflow/InputsSection.tsx).
- **Simulated interaction:** A coordinator picks February's orders, sees February's name at the top, and presses **Run** without noticing that prices are still January's. Seeing “Succeeded” could read as approval of the chosen pair, not just successful execution. In March they look for a way to replace the file, not for an explanation of the confidence percentage.
- **Action:** Test a compact input summary next to **Run**: selected primary and named references, with a clear path to change either. When a required column is absent, name the affected file and column and make “choose another file” or “map an equivalent column” discoverable. Do not infer a reference by date, force replacement every month, or auto-map a missing key. In a real session ask the participant to name both selected files before running, then explain what March did and what they would do next.

## Round 2 — Finance: hand off exceptions without handing over the ledger

**Task:** Run January's statement reconciliation, identify which transactions need work, and give a colleague enough information to act. Then try the duplicate-ID input.

- **Observed:** January's standard result includes the matched row as well as `TX-B` (`missing_in_ledger`) and `TX-C` (`amount_mismatch`). The duplicate fixture failed its uniqueness check; the browser test opened **Runs → Suggest a fix**, explicitly added deduplication, and reran. That successful rerun proves a check can be cleared, not that dropping duplicates is the correct accounting decision. See the [sample and outputs](../examples/sample-reconciliation/README.md) and [failed-run browser test](../src/ui/e2e/fix-suggestion.spec.ts).
- **Simulated interaction:** A reviewer looks for a short sendable list, not a report containing every matched transaction and both amounts. On the failed run, an operator under time pressure might take the suggested step as an instruction rather than check the source for a duplicated or legitimately repeated transaction.
- **Action:** First trial an existing recipe/export path restricted to `transaction_id` and `status`, with the sending analyst explicitly approving the fields. The receiving reviewer should identify the two expected exceptions and their next action without seeing amounts or the matched row. On the duplicate task, ask whether they would correct the source, investigate, or adopt a deduplication rule, and why. Prioritize clearer advice if the suggested step is read as approval. Consider a new export control only if the existing path repeatedly prevents a clean handoff. Keep ledger-only reconciliation outside the test.

## Round 3 — Data engineering: distinguish a bad recipe from bad inputs in CI

**Task:** Take the saved reconciliation recipe to CI and decide whether an incoming batch is ready without publishing it.

- **Observed:** `validate` exited `0` without reading a source. Scratch `preview` with the named ledger exited `0` for January and for February's configured alias, `2` for an unrecognized rename, and `1` when the ledger input was omitted. The shipped `test --cases` suite passed. Thus the current commands can distinguish those outcomes, but `preview` runs transforms; syntax validation and fixture regression do not check a new batch's binding. See [script commands](../README.md#scripts-and-assistants) and the [reconciliation CLI example](../examples/sample-reconciliation/README.md#cli).
- **Simulated interaction:** The engineer starts with the copied run command, tries `validate` before wiring up input mounts, then realizes a valid recipe is not a readiness check. For a small monthly CSV, scratch preview solves the problem; for a costly batch, running the whole workflow to diagnose a missing input is unnecessary work.
- **Action:** Document `validate` → `test --cases` → `preview` with the three exit outcomes and named-reference CLI syntax. Test the documented path before adding a command. If transform cost or readiness ambiguity remains a real blocker, prototype binding only: report ready, unmapped required column, and missing named reference without executing a transform, persisting a contract/baseline, or publishing output. Do not build a second validator or scheduler.

## Round 4 — Recipe authors: preview a useful draft and spot a plausible bad one

**Task:** Start with **Draft from scan**, inspect a proposed change, and compare it with an expression example or optional **Refine with AI**. In the inventory task, an unreadable `on_hand` value must remain visible for review.

- **Observed:** Browser checks covered scan draft → preview → add, typed SQL → preview → save, and assistant setup → exact prompt review → explicit send → add using a local stand-in. These verify controls, not model quality. The [Phase 23 notes](ROADMAP.md#phase-23--operation-and-expression-expansion) record the concrete semantic risk: `on_hand <= reorder_point` drops the unreadable row unless missing values are handled deliberately.
- **Simulated interaction:** A non-SQL author accepts a readable suggestion after seeing that it runs, but does not know which row disappeared. A SQL author prefers a worked example and a result check to a longer draft. Neither gains time if reviewing suggestions takes longer than editing the scan draft.
- **Action:** Use fixtures with an expected retained key and expected rejected keys, not just a successful preview. Test whether authors can detect the lost inventory row before accepting the draft, then compare correctness, unintended changes and correction time against scan-only. Reuse the picker and existing preview before considering more steps or broader AI. No provider, feature, or sample-data-sharing expansion is warranted by this walkthrough.

## Next real sessions

Recruit people who already repeat these tasks, starting with operations and finance. Give them a goal and the synthetic files, not a click script. Record completion without help, points where they ask for help, correctness of results, and whether they can explain a blocked run or the provenance of an exported result. For the engineer and author rounds, also log which command or baseline they use and why. Browser checks passed for the six scripted paths (including a one-off March block check); browser logs showed background profile-fetch rejections during the run, which were not isolated or reproduced in the native app. Native installation and real-provider output remain untested by this exercise.

The [ranked shortlist](ROADMAP.md#ranked-shortlist) converts these hypotheses into work and evidence gates. Passing a scripted walkthrough is not a substitute for observing a real participant.
