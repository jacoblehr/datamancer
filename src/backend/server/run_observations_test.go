package server

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"datamancer/src/backend/domain"
)

// Method: one workflow that trims codes runs on a first file and then on a
// second with new, worse, unchanged and fewer problems. Every listed count is
// checked against the rows the affected-rows route returns for the same output.

func observationFile(rows []string) string {
	return "code,note,email,joined,mixed,score\n" + strings.Join(rows, "\n") + "\n"
}

// observationRows are twenty clean rows; a test case edits some of them.
func observationRows() []string {
	rows := make([]string, 20)
	for i := range rows {
		rows[i] = fmt.Sprintf("c%d,n%d,p%d@example.test,2025-01-02,%d,10", i, i, i, i)
	}
	return rows
}

func observationLines(list []runObservation) []string {
	lines := []string{}
	for _, o := range list {
		lines = append(lines, strings.TrimSpace(fmt.Sprintf("%s %s %d %s", o.Column, o.Type, o.Rows, o.Change)))
	}
	slices.Sort(lines)
	return lines
}

func (f *publishFixture) observe(run domain.Run) runObservations {
	f.t.Helper()
	var result runObservations
	lifecycleRequest(f.t, f.s, http.MethodGet, "/runs/"+run.ID+"/observations", nil, &result)
	for _, o := range result.Still {
		var page struct{ Total int64 }
		lifecycleRequest(f.t, f.s, http.MethodPost, "/datasets/"+result.OutputDatasetID+"/affected-rows",
			map[string]any{"kind": o.Type, "column": o.Column}, &page)
		if page.Total != o.Rows {
			f.t.Errorf("%s %s: listed %d rows, rows view has %d", o.Column, o.Type, o.Rows, page.Total)
		}
	}
	return result
}

func TestRunObservationsListWhatIsStillWrongAgainstThePreviousRun(t *testing.T) {
	f := newPublishFixture(t)
	wf := f.workflow("observations")
	f.addStep(wf.ID, map[string]any{"op": "trim", "column": "code"})
	run := func(name string, rows []string) domain.Run {
		path := filepath.Join(f.dir, name)
		f.write(path, observationFile(rows))
		got := f.run(wf.ID, map[string]string{"_primary": f.importFile(path).ID})
		if got.Status != domain.RunStatusSucceeded {
			t.Fatalf("%s: %s %s", name, got.Status, got.Error)
		}
		return got
	}

	first := observationRows()
	first[0] = " c0 ,n0,bad,2025-01-02,0,10"
	first[1] = "c1, n1 ,p1@example.test,2025-01-02,1,10"
	first[2] = "c2, n2 ,p2@example.test,2025-01-02,2,10"
	first[3] = "c3,n3,also bad,02/01/2025,three,10"
	first[4] = "c4,n4,p4@example.test,02/01/2025,four,10"
	firstRun := run("first.csv", first)
	got := f.observe(firstRun)
	want := []string{
		"email invalid_email 2", "joined mixed_date_formats 2", "mixed mixed_types 2",
		"note leading_trailing_whitespace 2",
	}
	if lines := observationLines(got.Still); !slices.Equal(lines, want) {
		t.Errorf("first run still = %q, want %q", lines, want)
	}
	if lines := observationLines(got.Fixed); !slices.Equal(lines, []string{"code leading_trailing_whitespace 0"}) {
		t.Errorf("first run fixed = %q", lines)
	}
	if !got.Applicable || got.ComparisonFailed {
		t.Errorf("first run: %+v", got)
	}

	second := observationRows()
	second[0] = "c0,n0,bad,2025-01-02,0,10" // fewer invalid emails
	for i := 1; i <= 3; i++ {               // more padded notes
		second[i] = fmt.Sprintf("c%d, n%d ,p%d@example.test,2025-01-02,%d,10", i, i, i, i)
	}
	second[4] = "c4,n4,p4@example.test,02/01/2025,four,10"
	second[5] = "c5,n5,p5@example.test,02/01/2025,five,10" // same dates and types
	second[19] = second[18]                                // new duplicate
	secondRun := run("second.csv", second)
	got = f.observe(secondRun)
	want = []string{
		"duplicate_rows 2 new", "email invalid_email 1 fewer", "joined mixed_date_formats 2 same",
		"mixed mixed_types 2 same", "note leading_trailing_whitespace 3 more",
	}
	// A dataset-level observation has no column, so its line starts with the type.
	if lines := observationLines(got.Still); !slices.Equal(lines, want) {
		t.Errorf("second run still = %q, want %q", lines, want)
	}

	// An earlier output that cannot be read leaves the list, unlabelled.
	lost := secondRun.OutputDatasetID
	meta, err := f.s.dataset(lost)
	if err != nil {
		t.Fatal(err)
	}
	thirdRun := run("third.csv", second)
	if err := os.Remove(meta.SnapshotPath); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.store.DB().Exec(`DELETE FROM profiles WHERE dataset_id = ?`, lost); err != nil {
		t.Fatal(err)
	}
	got = f.observe(thirdRun)
	if !got.ComparisonFailed || len(got.Still) != 4 || got.Still[0].Change != "" {
		t.Errorf("unreadable earlier output: %+v", got)
	}
}

// A renamed column's old name is not claimed as fixed, a removed column is not
// listed, and a run that published nothing has no output to check.
func TestRunObservationsFollowTheOutputColumns(t *testing.T) {
	f := newPublishFixture(t)
	wf := f.workflow("renamed")
	f.addStep(wf.ID, map[string]any{"op": "rename_columns", "params": map[string]any{"mapping": map[string]any{"note": "remark"}}})
	f.addStep(wf.ID, map[string]any{"op": "select_columns", "params": map[string]any{"mode": "drop", "columns": []string{"email"}}})
	rows := observationRows()
	rows[0] = "c0, n0 ,bad,2025-01-02,0,10"
	path := filepath.Join(f.dir, "renamed.csv")
	f.write(path, observationFile(rows))
	ds := f.importFile(path)
	got := f.observe(f.run(wf.ID, map[string]string{"_primary": ds.ID}))
	if lines := observationLines(got.Still); !slices.Equal(lines, []string{"remark leading_trailing_whitespace 1"}) {
		t.Errorf("still = %q", lines)
	}
	if len(got.Fixed) != 0 {
		t.Errorf("fixed = %+v", got.Fixed)
	}

	f.addStep(wf.ID, map[string]any{"op": "assert", "params": map[string]any{"check": "row_count", "min": 100}})
	failed := f.run(wf.ID, map[string]string{"_primary": ds.ID})
	if code, body := call(t, f.s, http.MethodGet, "/runs/"+failed.ID+"/observations", nil); code != http.StatusConflict {
		t.Errorf("rejected run: %d %s", code, body)
	}
}

// Method: "code" is padded and "other" is clean. Each recipe puts clean values
// under the name "code" without cleaning anything, so nothing may be reported
// as fixed, and the padded value is still listed where it now lives.
func TestRunObservationsDoNotCreditAReusedName(t *testing.T) {
	rename := func(mapping map[string]any) map[string]any {
		return map[string]any{"op": "rename_columns", "params": map[string]any{"mapping": mapping}}
	}
	drop := map[string]any{"op": "select_columns", "params": map[string]any{"mode": "drop", "columns": []string{"code"}}}
	for name, test := range map[string]struct {
		steps []map[string]any
		still []string
	}{
		"swap":               {[]map[string]any{rename(map[string]any{"code": "other", "other": "code"})}, []string{"other leading_trailing_whitespace 1"}},
		"renamed to dropped": {[]map[string]any{drop, rename(map[string]any{"other": "code"})}, []string{}},
		"derived again":      {[]map[string]any{drop, {"op": "derived", "outputColumn": "code", "params": map[string]any{"expression": "other"}}}, []string{}},
		"written over":       {[]map[string]any{{"op": "trim", "column": "other", "outputColumn": "code"}}, []string{}},
	} {
		t.Run(name, func(t *testing.T) {
			f := newPublishFixture(t)
			wf := f.workflow("reuse")
			for _, config := range test.steps {
				f.addStep(wf.ID, config)
			}
			path := filepath.Join(f.dir, "reuse.csv")
			f.write(path, "code,other\n a ,x\nb,y\n")
			run := f.run(wf.ID, map[string]string{"_primary": f.importFile(path).ID})
			if run.Status != domain.RunStatusSucceeded {
				t.Fatalf("%s %s", run.Status, run.Error)
			}
			got := f.observe(run)
			if lines := observationLines(got.Still); !slices.Equal(lines, test.still) {
				t.Errorf("still = %q, want %q", lines, test.still)
			}
			if len(got.Fixed) != 0 {
				t.Errorf("fixed = %+v", got.Fixed)
			}
		})
	}
}

// A comparison's output is its findings, which have no observations to list.
func TestRunObservationsSkipFindingsOutput(t *testing.T) {
	f := newPublishFixture(t)
	got, err := f.s.runObservations(t.Context(), &domain.Run{StepMetrics: []domain.StepMetrics{{Op: string(domain.OpCompare)}}})
	if err != nil || got.Applicable || len(got.Still) != 0 {
		t.Fatalf("findings output: %+v, %v", got, err)
	}
}
