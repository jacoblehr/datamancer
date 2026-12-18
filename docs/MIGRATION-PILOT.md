# Migration rehearsal pilot

This is a test protocol, not customer validation. Comparison is opt-in: the app and each new workflow still open in Data.

## Before recruiting

Produce candidate bundles and verify installation on clean machines using [Release checks](RELEASE-CHECKS.md). Record the candidate commit. The browser suite does not validate native file pickers, bundle signing or save dialogs.

Run the synthetic check on Linux (Python 3 and a built backend):

```sh
go build -o target/bin/datamancer-backend ./src/backend
python3 scripts/benchmark-compare.py target/bin/datamancer-backend
```

This checks rejection, no normal publication on rejection, report creation, category counts and exact/tolerated findings. It measures wall time, max child RSS and retained state for the fixture, not live migrations or peak disk usage.

## Native rehearsal checks

1. On each installed build, open **Migration rehearsal** from More samples. Run with Data selected. Verify Data stays selected and the run says **Verified with blockers**. Open Compare; find customer `C-002`, inspect both original records, export findings, and save a readiness report. Confirm the readiness report omits customer IDs and balance values. Rerun unchanged and verify the previous rejected comparison is recognized.
2. From a normal workflow's input grid, use **Compare with…** to select an imported dataset and create a separate comparison. Confirm the original workflow is unchanged. Test cancellation and the file picker with the formats the cohort uses.

## Sessions

Recruit 5–10 implementation consultants or engineers with export-based migrations, a real approval decision and a second rehearsal scheduled. Watch users run on their own machine without collecting source files or raw findings. Obtain consent before recording workflow observations.

| Moment | Observe |
|---|---|
| First install | OS, install failures, whether the two-export flow is discoverable. |
| First verdict | Time from launch to correctly scoped verdict; whether identity keys are usable; mapping errors and excluded fields. Include abandonments. |
| Investigation | Can the user explain the blocker from the original source rows and recorded rule? Does the approver understand the coverage and policy without the engineer narrating? |
| Next rehearsal | Did they reuse the recipe? What did they reconfigure? Did they share the report or use it in a real go/no-go decision? Compare effort with their existing process. |
| Follow-up | Would they commit to using it on another engagement, at a price? Ask for a commitment rather than a rating. |

## Decision

Target: most qualified users reach a correctly scoped verdict in under 15 minutes unassisted; no seeded blocker passes unnoticed; most participants who reach a second rehearsal reuse the recipe. Count install and setup failures in the cohort. Record real decision/report use and paid follow-on commitments separately from intent.

If a deterministic ID-crosswalk problem blocks several pilots, test a narrow solution. If most require live database access or bespoke entity resolution, reconsider the export-based segment. If the first run works but teams don't return, don't expand the workbench on the strength of activation alone.
