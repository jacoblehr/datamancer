package diagnose

import (
	"strings"
	"testing"

	"datamancer/src/backend/domain"
)

func failed(check string, columns []string, summary string, metrics ...domain.StepMetrics) *domain.Run {
	return &domain.Run{Status: domain.RunStatusFailed, StepMetrics: metrics, Metrics: domain.RunMetrics{RowsIn: 100},
		CheckFailure: &domain.RunCheckFailure{StepID: "check", StepName: "Unique id", Check: check, Columns: columns, Summary: summary}}
}

func titles(d *Diagnosis) string {
	var out []string
	for _, s := range d.Suggestions {
		out = append(out, s.Title)
	}
	return strings.Join(out, " | ")
}

func TestSucceededRunHasNoDiagnosis(t *testing.T) {
	if Diagnose(&domain.Run{Status: domain.RunStatusSucceeded}, nil) != nil || Diagnose(nil, nil) != nil {
		t.Error("only a failed run is diagnosed")
	}
}

func TestUniqueFailureProposesDedupBeforeTheCheck(t *testing.T) {
	run := failed("unique", []string{"id", "month"}, "check failed: 3 duplicate value(s) of id, month (expected 0)")
	d := Diagnose(run, nil)
	var add *Suggestion
	for i := range d.Suggestions {
		if d.Suggestions[i].Step != nil {
			add = &d.Suggestions[i]
		}
	}
	if add == nil || add.Step.Config["op"] != "dedup_rows" || add.InsertBeforeStepID != "check" {
		t.Fatalf("expected a dedup step before the check: %+v", d.Suggestions)
	}
	cols, _ := add.Step.Config["params"].(map[string]any)["columns"].([]any)
	if len(cols) != 2 || cols[0] != "id" || cols[1] != "month" {
		t.Errorf("dedup columns = %v", cols)
	}
	if !strings.Contains(d.Summary, "3 duplicate") || strings.Contains(d.Summary, "check failed:") {
		t.Errorf("summary = %q", d.Summary)
	}
}

func TestUniqueFailureAfterAJoinBlamesTheJoinFirst(t *testing.T) {
	run := failed("unique", []string{"id"}, "check failed: 5 duplicate value(s) of id (expected 0)",
		domain.StepMetrics{StepID: "j", Name: "Add prices", Op: "join", RowsIn: 40, RowsOut: 52})
	d := Diagnose(run, nil)
	if !strings.HasPrefix(titles(d), "Check the reference input's keys") {
		t.Errorf("suggestions: %s", titles(d))
	}
	if len(d.Evidence) == 0 || !strings.Contains(d.Evidence[0], "40 rows in and produced 52") {
		t.Errorf("evidence: %v", d.Evidence)
	}
}

func TestNotNullFailureNamesTheStepThatEmptiedTheColumn(t *testing.T) {
	run := failed("not_null", []string{"amount"}, "check failed: amount is 80.6% filled in, below the required 100%",
		domain.StepMetrics{StepID: "p", Name: "Parse amounts", Op: "parse_currency", RowsIn: 36, RowsOut: 36, NewNulls: map[string]int64{"amount": 7}},
		domain.StepMetrics{StepID: "t", Name: "Trim", Op: "trim", NewNulls: map[string]int64{"other": 2}})
	d := Diagnose(run, nil)
	if len(d.Evidence) != 1 || !strings.Contains(d.Evidence[0], `"Parse amounts" emptied 7 value(s) in amount`) {
		t.Fatalf("evidence: %v", d.Evidence)
	}
	if !strings.HasPrefix(titles(d), "Fix the step that emptied amount") {
		t.Errorf("suggestions: %s", titles(d))
	}
	var fill *Suggestion
	for i := range d.Suggestions {
		if d.Suggestions[i].Step != nil {
			fill = &d.Suggestions[i]
		}
	}
	if fill == nil || fill.Step.Config["op"] != "fill_null" || !strings.Contains(fill.Explanation, "invents data") {
		t.Errorf("the placeholder fill must be labelled as inventing data: %+v", fill)
	}
}

func TestRowCountFailurePointsAtTheStepThatDroppedRows(t *testing.T) {
	run := failed("row_count", nil, "check failed: 2 rows, expected at least 10",
		domain.StepMetrics{StepID: "a", Name: "Trim", Op: "trim", RowsIn: 100, RowsOut: 100},
		domain.StepMetrics{StepID: "f", Name: "Only paid", Op: "filter_rows", RowsIn: 100, RowsOut: 2})
	d := Diagnose(run, nil)
	if len(d.Evidence) == 0 || !strings.Contains(d.Evidence[0], `"Only paid" took 100 rows in and kept 2`) {
		t.Errorf("evidence: %v", d.Evidence)
	}
	for _, s := range d.Suggestions {
		if s.Step != nil {
			t.Errorf("a row-count failure has no safe step to add: %+v", s)
		}
	}
}

func TestOtherFailuresGetGuidanceNotInventedFixes(t *testing.T) {
	d := Diagnose(&domain.Run{Status: domain.RunStatusFailed, Error: `step "x": column "amt" not found`}, nil)
	if !strings.Contains(titles(d), "refers to a column") {
		t.Errorf("suggestions: %s", titles(d))
	}
	d = Diagnose(&domain.Run{Status: domain.RunStatusFailed, Error: "disk full"}, nil)
	if len(d.Suggestions) != 1 || d.Suggestions[0].Step != nil {
		t.Errorf("an unrecognised error must not produce a step: %+v", d.Suggestions)
	}
	if !strings.Contains(d.Summary, "disk full") {
		t.Errorf("summary = %q", d.Summary)
	}
}

func TestDiagnoseRepeatedReferenceKey(t *testing.T) {
	run := &domain.Run{Status: domain.RunStatusFailed, CheckFailure: &domain.RunCheckFailure{
		StepID: "j", Check: "unique_reference", Columns: []string{"sku"},
		Summary: "check failed: join: prices.csv has 1 key value(s) on sku that appear on more than one row (2 rows)"}}
	d := Diagnose(run, nil)
	if d == nil || !strings.Contains(d.Summary, "repeats a key: prices.csv") || len(d.Suggestions) != 2 ||
		!strings.Contains(d.Suggestions[1].Explanation, "matches: many") {
		t.Fatalf("diagnosis: %+v", d)
	}
}
