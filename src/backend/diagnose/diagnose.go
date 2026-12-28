// Package diagnose explains why a run failed and proposes fixes, using only
// what the run recorded: the failed check, per-step row counts and the values
// each step emptied. It reads no cell values and changes nothing; a proposed
// step is only added when the user chooses to add it.
package diagnose

import (
	"fmt"
	"sort"
	"strings"

	"datamancer/src/backend/domain"
)

// StepProposal is a step the user may add, in the form the workflow editor saves.
type StepProposal struct {
	Name   string         `json:"name"`
	Config map[string]any `json:"config"`
}

// Suggestion is one possible fix. Step is set when the fix is a step to add;
// otherwise it is advice to act on by hand.
type Suggestion struct {
	Title       string        `json:"title"`
	Explanation string        `json:"explanation"`
	Step        *StepProposal `json:"step,omitempty"`
	// InsertBeforeStepID is where Step belongs: before the step that failed.
	InsertBeforeStepID string `json:"insertBeforeStepId,omitempty"`
}

// Diagnosis is the explanation and the suggestions, best first.
type Diagnosis struct {
	Summary string `json:"summary"`
	// Evidence lists facts taken from the run, so each claim can be checked.
	Evidence    []string     `json:"evidence"`
	Suggestions []Suggestion `json:"suggestions"`
}

// Diagnose explains a failed run. It returns nil for a run that did not fail.
func Diagnose(run *domain.Run, wf *domain.Workflow) *Diagnosis {
	if run == nil || run.Status != domain.RunStatusFailed {
		return nil
	}
	d := &Diagnosis{Evidence: []string{}, Suggestions: []Suggestion{}}
	names := stepNames(wf)
	switch failure := run.CheckFailure; {
	case failure != nil && failure.Check == "unique":
		d.unique(run, failure, names)
	case failure != nil && failure.Check == "not_null":
		d.notNull(run, failure, names)
	case failure != nil && failure.Check == "nonblank":
		d.Summary = fmt.Sprintf("The not-blank check on %s failed: %s.", strings.Join(failure.Columns, ", "), strings.TrimPrefix(failure.Summary, "check failed: "))
	case failure != nil && failure.Check == "row_count":
		d.rowCount(run, failure, names)
	case failure != nil && failure.Check == "unique_reference":
		d.uniqueReference(failure)
	case failure != nil:
		d.Summary = failure.Summary
	default:
		d.generic(run)
	}
	d.emptiedEvidence(run, names)
	if len(d.Suggestions) == 0 {
		d.Suggestions = append(d.Suggestions, Suggestion{
			Title:       "Open the run's input and the failed step",
			Explanation: "Nothing in this run's record points to a specific fix. Check the input snapshot and the step's settings.",
		})
	}
	return d
}

func stepNames(wf *domain.Workflow) map[string]string {
	names := map[string]string{}
	if wf == nil {
		return names
	}
	for _, step := range wf.Steps {
		names[step.ID] = step.Name
	}
	return names
}

func label(names map[string]string, m domain.StepMetrics) string {
	if name := names[m.StepID]; name != "" {
		return fmt.Sprintf("%q", name)
	}
	if m.Name != "" {
		return fmt.Sprintf("%q", m.Name)
	}
	return m.Op
}

func (d *Diagnosis) unique(run *domain.Run, f *domain.RunCheckFailure, names map[string]string) {
	keys := strings.Join(f.Columns, ", ")
	d.Summary = fmt.Sprintf("The uniqueness check on %s failed: %s.", keys, strings.TrimPrefix(f.Summary, "check failed: "))
	if m, ok := rowGrowth(run, "join"); ok {
		d.Evidence = append(d.Evidence, fmt.Sprintf("Step %s took %d rows in and produced %d.", label(names, m), m.RowsIn, m.RowsOut))
		d.Suggestions = append(d.Suggestions, Suggestion{
			Title:       "Check the reference input's keys",
			Explanation: "A join repeats a row for every match. If the reference has several rows per key, the join creates the duplicates; make the reference unique on its key, or deduplicate it before joining. (A join set to keep every match allows this; the default refuses a reference with repeated keys.)",
		})
	}
	if len(f.Columns) > 0 {
		keep := make([]any, len(f.Columns))
		for i, c := range f.Columns {
			keep[i] = c
		}
		d.Suggestions = append(d.Suggestions, Suggestion{
			Title:       "Remove duplicates before the check",
			Explanation: "Keeps the first row for each " + keys + " and drops the rest. It discards data silently, so compare the row counts. Edit the step to keep the last row instead.",
			Step: &StepProposal{Name: "Remove duplicates by " + keys, Config: map[string]any{
				"op": "dedup_rows", "params": map[string]any{"columns": keep, "keep": "first"}}},
			InsertBeforeStepID: f.StepID,
		})
	}
	d.Suggestions = append(d.Suggestions, Suggestion{
		Title:       "Fix the source or relax the check",
		Explanation: "If these duplicates are real errors, correct them in the source file. If repeated keys are allowed, remove or change the check.",
	})
}

// uniqueReference explains a join that refused a reference repeating a key.
func (d *Diagnosis) uniqueReference(f *domain.RunCheckFailure) {
	keys := strings.Join(f.Columns, ", ")
	d.Summary = "The join stopped because its reference input repeats a key: " + strings.TrimPrefix(f.Summary, "check failed: join: ")
	d.Suggestions = append(d.Suggestions,
		Suggestion{
			Title:       "Make the reference unique on " + keys,
			Explanation: "Correct the duplicate rows in the reference file, or deduplicate it on " + keys + " in the workflow that produces it. Each input row then matches at most one reference row.",
		},
		Suggestion{
			Title:       "Keep every match",
			Explanation: "If one input row should appear once per matching reference row, edit the join and choose to keep every match (matches: many). The result then has more rows than the input.",
		})
}

func (d *Diagnosis) notNull(run *domain.Run, f *domain.RunCheckFailure, names map[string]string) {
	column := strings.Join(f.Columns, ", ")
	d.Summary = fmt.Sprintf("The fill-rate check on %s failed: %s.", column, strings.TrimPrefix(f.Summary, "check failed: "))
	for _, m := range run.StepMetrics {
		for _, c := range f.Columns {
			if n := m.NewNulls[c]; n > 0 {
				d.Evidence = append(d.Evidence, fmt.Sprintf("Step %s emptied %d value(s) in %s.", label(names, m), n, c))
				d.Suggestions = append(d.Suggestions, Suggestion{
					Title:       fmt.Sprintf("Fix the step that emptied %s", c),
					Explanation: fmt.Sprintf("%s could not read %d value(s), so they became empty. Use \"Show up to 10 failing row numbers\" to find them, then adjust that step (for a date, set its format) or clean the values first.", label(names, m), n),
				})
			}
		}
	}
	if len(f.Columns) == 1 {
		d.Suggestions = append(d.Suggestions, Suggestion{
			Title:              "Fill empty values with a placeholder",
			Explanation:        "Adds a step that replaces empty values in " + column + " with \"unknown\". This invents data: edit the value after adding, or choose a better fix if a real default exists.",
			Step:               &StepProposal{Name: "Fill empty " + column, Config: map[string]any{"op": "fill_null", "column": f.Columns[0], "params": map[string]any{"value": "unknown"}}},
			InsertBeforeStepID: f.StepID,
		})
	}
	d.Suggestions = append(d.Suggestions, Suggestion{
		Title:       "Lower the required fill rate",
		Explanation: "If some empty values are acceptable, edit the check and lower its minimum percentage.",
	})
}

func (d *Diagnosis) rowCount(run *domain.Run, f *domain.RunCheckFailure, names map[string]string) {
	d.Summary = "The row-count check failed: " + strings.TrimPrefix(f.Summary, "check failed: ") + "."
	if m, ok := biggestDrop(run); ok {
		d.Evidence = append(d.Evidence, fmt.Sprintf("Step %s took %d rows in and kept %d.", label(names, m), m.RowsIn, m.RowsOut))
		d.Suggestions = append(d.Suggestions, Suggestion{
			Title:       "Check the step that removed the most rows",
			Explanation: fmt.Sprintf("%s removed %d of %d rows. If that is more than you expect, its filter or its key is wrong for this input.", label(names, m), m.RowsIn-m.RowsOut, m.RowsIn),
		})
	}
	if m, ok := rowGrowth(run, ""); ok {
		d.Evidence = append(d.Evidence, fmt.Sprintf("Step %s took %d rows in and produced %d.", label(names, m), m.RowsIn, m.RowsOut))
		d.Suggestions = append(d.Suggestions, Suggestion{
			Title:       "Check the step that added rows",
			Explanation: label(names, m) + " produced more rows than it received, which is usually a join matching several rows per key.",
		})
	}
	d.Suggestions = append(d.Suggestions, Suggestion{
		Title:       "Compare with the input size",
		Explanation: fmt.Sprintf("This run read %d rows. If the file is the wrong size, the input is wrong; if it is right, the check's bounds may need updating.", run.Metrics.RowsIn),
	})
}

func (d *Diagnosis) generic(run *domain.Run) {
	msg := strings.TrimSpace(run.Error)
	d.Summary = "The run failed."
	if msg != "" {
		d.Summary = "The run failed: " + firstLine(msg) + "."
	}
	lower := strings.ToLower(msg)
	switch {
	case strings.Contains(lower, "not found") && strings.Contains(lower, "column"):
		d.Suggestions = append(d.Suggestions, Suggestion{
			Title:       "A step refers to a column this input does not have",
			Explanation: "Check the column name in the failing step. If the input renamed it, add the new name as an alias in the input contract so runs match it.",
		})
	case strings.Contains(lower, "emptied"):
		d.Suggestions = append(d.Suggestions, Suggestion{
			Title:       "A step emptied more values than the contract allows",
			Explanation: "Find the step that blanked values (see the evidence), fix its parsing, or raise the column's emptied-values limit if the loss is acceptable.",
		})
	case strings.Contains(lower, "binding") || strings.Contains(lower, "mapping"):
		d.Suggestions = append(d.Suggestions, Suggestion{
			Title:       "The input's columns need a mapping decision",
			Explanation: "Open the run's input mapping, confirm which file column matches each expected column, then run again.",
		})
	}
}

func (d *Diagnosis) emptiedEvidence(run *domain.Run, names map[string]string) {
	if run.CheckFailure != nil && run.CheckFailure.Check == "not_null" {
		return // already reported per column
	}
	for _, m := range run.StepMetrics {
		cols := make([]string, 0, len(m.NewNulls))
		for c, n := range m.NewNulls {
			if n > 0 {
				cols = append(cols, fmt.Sprintf("%s (%d)", c, n))
			}
		}
		sort.Strings(cols)
		if len(cols) > 0 {
			d.Evidence = append(d.Evidence, fmt.Sprintf("Step %s emptied values in %s.", label(names, m), strings.Join(cols, ", ")))
		}
	}
}

// rowGrowth finds a step that produced more rows than it received, optionally
// of one op.
func rowGrowth(run *domain.Run, op string) (domain.StepMetrics, bool) {
	for _, m := range run.StepMetrics {
		if (op == "" || m.Op == op) && m.RowsOut > m.RowsIn {
			return m, true
		}
	}
	return domain.StepMetrics{}, false
}

// biggestDrop finds the step that removed the largest share of its rows.
func biggestDrop(run *domain.Run) (domain.StepMetrics, bool) {
	var best domain.StepMetrics
	found, bestShare := false, 0.0
	for _, m := range run.StepMetrics {
		if m.RowsIn == 0 || m.RowsOut >= m.RowsIn {
			continue
		}
		if share := float64(m.RowsIn-m.RowsOut) / float64(m.RowsIn); share > bestShare {
			best, bestShare, found = m, share, true
		}
	}
	return best, found
}

func firstLine(text string) string {
	line, _, _ := strings.Cut(text, "\n")
	if len(line) > 200 {
		line = line[:200] + "…"
	}
	return strings.TrimRight(line, ".")
}
