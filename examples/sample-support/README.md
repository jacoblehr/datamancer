# Sample: support response triage

A support lead receives a weekly email CSV and chat JSON export. Combine them into one queue, review late first replies, and keep tickets with missing timings visible. The data is synthetic. The response targets are examples, not a live SLA clock: reply minutes come from the inputs, with no dependence on the current time.

| Input | What it demonstrates |
|---|---|
| `email-week-1.csv` and `chat-week-1.json` | Five tickets from two formats. Chat fields arrive in a different order and include a `queue_note` that the final report excludes. One email has no reply time. |
| `email-week-2.csv` and `chat-week-2.json` | A second batch with exact-boundary, late, and unknown-priority cases. |
| `cases/duplicate-id/chat-with-duplicate.json` | A chat ticket reuses an email ticket's ID. The run stops instead of choosing one silently. |

The recipe appends rows by column name, requires non-empty and unique ticket IDs across both channels, and keeps only the review columns. Urgent tickets are on time at **60 minutes or less**, and normal tickets at **240 minutes or less**. Missing or negative reply times and unknown priorities become `needs_review` instead of disappearing from the report. A missing **column** is a binding problem; a missing **value** in an otherwise valid column is a ticket to review.

## Desktop

1. Open **Home → More samples → Support response triage**. Check that **Next run uses** shows `email-week-1.csv` as the primary input and `chat-week-1.json` as the `chat` reference.
2. Click **Run**. The result contains five tickets (three email and two chat). `SUP-102` is `late` and `SUP-103` is `needs_review`. Inspect the other rows or export the result as CSV.
3. Select both week-two files and run again. `SUP-201` is `on_time` at exactly 60 minutes, `SUP-203` is `late` at 61 minutes, and `SUP-205` stays in the output as `needs_review`.
4. To try the failure path, import `cases/duplicate-id/chat-with-duplicate.json` as the `chat` input and switch the primary back to week one. Run and look for **Ticket IDs must be unique across channels** in **Runs**. No new output is published. Investigate the source before deciding whether the duplicate should be removed.

## CLI and regression cases

From the repository root, with `datamancer-backend` on `PATH`:

```bash
sample=examples/sample-support
work=$(mktemp -d)
datamancer-backend run --recipe "$sample/triage.recipe.yaml" \
  --input "$sample/email-week-1.csv" --input "chat=$sample/chat-week-1.json" \
  --out "$work/triage.csv" --data-dir "$work/data"
datamancer-backend test --recipe "$sample/triage.recipe.yaml" --cases "$sample/cases"
```

The two weekly cases compare complete CSV output, including row order and blank reply times. The duplicate-ID case expects exit `3` and no output. The expected weekly files are in [week 1](cases/week-1/expected.csv) and [week 2](cases/week-2/expected.csv).

To turn the detailed queue into counts for a team review, run the companion recipe on the exported CSV. This is a separate example, not a second workflow preinstalled in the gallery:

```bash
datamancer-backend run --recipe "$sample/response-summary.recipe.yaml" \
  --input "$work/triage.csv" --out "$work/summary.csv" --data-dir "$work/data"
```

```csv
channel,response_status,tickets
chat,on_time,2
email,late,1
email,needs_review,1
email,on_time,1
```

Remove the temporary directory when you are done: `rm -r -- "$work"`.
