package server

import (
	"bytes"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"datamancer/src/backend/backup"
	"datamancer/src/backend/domain"
)

// TestCompareDesktopHeadlessParity proves that compare is evaluated by the
// shared backend runner rather than by either caller surface. The fixture is
// deliberately non-vacuous: it contains a tolerated field, a discrepancy,
// missing/unexpected rows, duplicate and null keys, renamed composite keys,
// reference preparation, and per-side expressions.
func TestCompareDesktopHeadlessParity(t *testing.T) {
	dir := t.TempDir()
	expectedPath := filepath.Join(dir, "expected.csv")
	actualPath := filepath.Join(dir, "actual.csv")
	if err := os.WriteFile(expectedPath, []byte("customer_id,region,first_name,last_name,balance_cents\n001,US,Alice,Smith,1000\n002,US,Bob,Jones,2050\n003,US,Carol,Doe,3000\n,US,Null,Expected,4000\n004,US,Duplicate,One,5000\n004,US,Duplicate,Two,5000\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(actualPath, []byte("external_id,region,full_name,balance\n001,us,Alice Smith,10.00\n002,us,Bob Jones,20.60\n005,us,Eve Roe,50.00\n,us,Null Actual,40.00\n004,us,Duplicate One,50.00\n004,us,Duplicate Two,50.00\n"), 0600); err != nil {
		t.Fatal(err)
	}
	recipe := `version: workflow.v1
name: Compare parity fixture
inputs:
  - id: main
    columns:
      - {name: customer_id, type: string, required: true}
      - {name: region, type: string, required: true}
      - {name: first_name, type: string, required: true}
      - {name: last_name, type: string, required: true}
      - {name: balance_cents, type: integer, required: true}
  - id: actual
    columns:
      - {name: external_id, type: string, required: true}
      - {name: region, type: string, required: true}
      - {name: full_name, type: string, required: true}
      - {name: balance, type: float, required: true}
steps:
  - id: full-name
    op: derived
    outputColumn: full_name
    params: {expression: "concat_ws(' ', first_name, last_name)"}
  - id: compare
    op: compare
    params:
      input: actual
      fail_on: []
      reference_steps:
        - {op: trim, column: full_name}
        - {op: lowercase, column: region}
      keys:
        - {expected: customer_id, actual: external_id, normalization: trim}
        - {expected: region, actual: region, normalization: lowercase}
      fields:
        - {expected: full_name, actual: full_name, expected_expression: "lower(full_name)", actual_expression: "lower(full_name)"}
        - {expected: balance_cents, actual: balance, expected_expression: "balance_cents / 100", actual_expression: "balance", absolute: 0.5}
`

	desktop, closeDesktop := lifecycleServer(t, filepath.Join(t.TempDir(), backup.DatabaseName))
	headless, closeHeadless := lifecycleServer(t, filepath.Join(t.TempDir(), backup.DatabaseName))
	defer closeDesktop()
	defer closeHeadless()

	var project domain.Project
	lifecycleRequest(t, desktop, http.MethodPost, "/projects", map[string]string{"name": "Compare parity"}, &project)
	recipePath := filepath.Join(dir, "parity.recipe.yaml")
	if err := os.WriteFile(recipePath, []byte(recipe), 0600); err != nil {
		t.Fatal(err)
	}
	var workflow domain.Workflow
	lifecycleRequest(t, desktop, http.MethodPost, "/workflows/import", map[string]string{"filePath": recipePath, "projectId": project.ID}, &workflow)
	var primary, reference domain.InputBinding
	lifecycleRequest(t, desktop, http.MethodPost, "/bind", map[string]string{"workflowId": workflow.ID, "datasetId": importForParity(t, desktop, expectedPath, project.ID).ID}, &primary)
	actual := importForParity(t, desktop, actualPath, project.ID)
	lifecycleRequest(t, desktop, http.MethodPost, "/bind", map[string]string{"workflowId": workflow.ID, "datasetId": actual.ID, "inputId": "actual"}, &reference)
	if primary.Status != domain.BindingStatusReady || reference.Status != domain.BindingStatusReady {
		t.Fatalf("bindings not ready: primary=%+v reference=%+v", primary, reference)
	}

	var started, desktopRun domain.Run
	lifecycleRequest(t, desktop, http.MethodPost, "/workflows/"+workflow.ID+"/run", map[string]any{
		"inputFiles":        map[string]string{"main": primary.DatasetID, "actual": reference.DatasetID},
		"binding":           primary,
		"referenceBindings": map[string]domain.InputBinding{"actual": reference},
	}, &started)
	waitForServerCondition(t, operationTimeout, func() bool {
		lifecycleRequest(t, desktop, http.MethodGet, "/runs/"+started.ID, nil, &desktopRun)
		return desktopRun.Status != domain.RunStatusRunning && desktopRun.Status != domain.RunStatusPending
	})
	if desktopRun.Status != domain.RunStatusSucceeded || len(desktopRun.Artifacts) != 1 {
		t.Fatalf("desktop compare run failed: %+v", desktopRun)
	}
	desktopRows := lifecycleRows(t, desktop, desktopRun.Artifacts[0].Meta["datasetId"].(string)).Rows

	firstOut := filepath.Join(dir, "headless-1.csv")
	firstHeadless, err := headless.RunHeadlessInputs(t.Context(), recipe, map[string]string{"": expectedPath, "actual": actualPath}, firstOut, HeadlessOptions{})
	if err != nil {
		t.Fatal(err)
	}
	secondOut := filepath.Join(dir, "headless-2.csv")
	secondHeadless, err := headless.RunHeadlessInputs(t.Context(), recipe, map[string]string{"": expectedPath, "actual": actualPath}, secondOut, HeadlessOptions{})
	if err != nil {
		t.Fatal(err)
	}
	headlessRows := lifecycleRows(t, headless, firstHeadless.Run.Artifacts[0].Meta["datasetId"].(string)).Rows
	secondRows := lifecycleRows(t, headless, secondHeadless.Run.Artifacts[0].Meta["datasetId"].(string)).Rows

	desktopRows = normalizeParityRows(desktopRows)
	headlessRows = normalizeParityRows(headlessRows)
	secondRows = normalizeParityRows(secondRows)
	if !reflect.DeepEqual(desktopRows, headlessRows) {
		t.Fatalf("desktop/headless findings differ:\ndesktop=%v\nheadless=%v", desktopRows, headlessRows)
	}
	if !reflect.DeepEqual(headlessRows, secondRows) {
		t.Fatalf("repeated headless findings differ:\nfirst=%v\nsecond=%v", headlessRows, secondRows)
	}
	if !bytes.Equal(readParityFile(t, firstOut), readParityFile(t, secondOut)) {
		t.Fatal("repeated headless exports differ")
	}

	desktopSummary := desktopRun.CompareSummaries["compare"]
	headlessSummary := firstHeadless.Run.CompareSummaries["compare"]
	desktopSummary.FindingsDataset, headlessSummary.FindingsDataset = "", ""
	// The policy is a newly persisted run detail; parity compares the
	// authoritative compare counts and findings, not YAML decoder slice shape.
	desktopSummary.FailOn, headlessSummary.FailOn = nil, nil
	if !reflect.DeepEqual(desktopSummary, headlessSummary) {
		t.Fatalf("desktop/headless summaries differ: desktop=%+v headless=%+v", desktopSummary, headlessSummary)
	}
	if desktopSummary.Matched == 0 || desktopSummary.Tolerated == 0 || desktopSummary.Missing == 0 || desktopSummary.Unexpected == 0 || desktopSummary.ExpectedDupes == 0 || desktopSummary.ActualDupes == 0 || desktopSummary.ExpectedNulls == 0 || desktopSummary.ActualNulls == 0 {
		t.Fatalf("parity fixture is vacuous: %+v", desktopSummary)
	}
}

func TestCompareLineageBoundariesUseExplicitErrors(t *testing.T) {
	cases := []struct {
		name, referenceSteps, primarySteps, wantError string
		withExtra                                     bool
	}{
		{name: "sql reference", referenceSteps: "        - {op: sql, params: {query: 'SELECT * FROM input'}}", wantError: "at sql step"},
		{name: "aggregate reference", referenceSteps: "        - {op: aggregate, params: {groupBy: [id], aggregations: [{fn: sum, column: value, as: value}]}}", wantError: "at aggregate step"},
		{name: "union primary", primarySteps: "  - id: merge\n    op: union\n    params: {input: extra}", withExtra: true, wantError: "at union step"},
		{name: "lineage preserving reference", referenceSteps: "        - {op: filter_rows, params: {expression: 'id > 0'}}\n        - {op: sort_rows, params: {column: id, direction: asc}}\n        - {op: derived, outputColumn: doubled, params: {expression: 'id * 2'}}"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			s, closeServer := lifecycleServer(t, filepath.Join(dir, "metadata.db"))
			defer closeServer()
			project := domain.Project{Name: "lineage"}
			lifecycleRequest(t, s, http.MethodPost, "/projects", map[string]string{"name": project.Name}, &project)
			extraInput := ""
			if tc.withExtra {
				extraInput = "  - id: extra\n    columns:\n      - {name: id, type: integer, required: true}\n      - {name: value, type: integer, required: true}\n"
			}
			recipe := fmt.Sprintf(`version: workflow.v1
name: Lineage boundary
inputs:
  - id: main
    columns:
      - {name: id, type: integer, required: true}
      - {name: value, type: integer, required: true}
  - id: actual
    columns:
      - {name: id, type: integer, required: true}
      - {name: value, type: integer, required: true}
%ssteps:
%s
  - id: compare
    op: compare
    params:
      input: actual
      reference_steps:
%s
      keys:
        - {expected: id, actual: id}
      fields:
        - {expected: value, actual: value}
`, extraInput, tc.primarySteps, tc.referenceSteps)
			recipePath := filepath.Join(dir, "lineage.recipe.yaml")
			if err := os.WriteFile(recipePath, []byte(recipe), 0600); err != nil {
				t.Fatal(err)
			}
			var wf domain.Workflow
			lifecycleRequest(t, s, http.MethodPost, "/workflows/import", map[string]string{"filePath": recipePath, "projectId": project.ID}, &wf)
			writeInput := func(name string) domain.Dataset {
				path := filepath.Join(dir, name+".csv")
				if err := os.WriteFile(path, []byte("id,value\n1,10\n2,20\n"), 0600); err != nil {
					t.Fatal(err)
				}
				return importForParity(t, s, path, project.ID)
			}
			main, actual := writeInput("main"), writeInput("actual")
			var mainBinding, actualBinding domain.InputBinding
			lifecycleRequest(t, s, http.MethodPost, "/bind", map[string]any{"workflowId": wf.ID, "datasetId": main.ID}, &mainBinding)
			lifecycleRequest(t, s, http.MethodPost, "/bind", map[string]any{"workflowId": wf.ID, "datasetId": actual.ID, "inputId": "actual"}, &actualBinding)
			inputs := map[string]string{"main": main.ID, "actual": actual.ID}
			references := map[string]domain.InputBinding{"actual": actualBinding}
			if tc.withExtra {
				extra := writeInput("extra")
				var binding domain.InputBinding
				lifecycleRequest(t, s, http.MethodPost, "/bind", map[string]any{"workflowId": wf.ID, "datasetId": extra.ID, "inputId": "extra"}, &binding)
				inputs["extra"] = extra.ID
				references["extra"] = binding
			}
			var run domain.Run
			lifecycleRequest(t, s, http.MethodPost, "/workflows/"+wf.ID+"/run", map[string]any{"inputFiles": inputs, "binding": mainBinding, "referenceBindings": references}, &run)
			waitForServerCondition(t, operationTimeout, func() bool {
				lifecycleRequest(t, s, http.MethodGet, "/runs/"+run.ID, nil, &run)
				return run.Status == domain.RunStatusSucceeded || run.Status == domain.RunStatusFailed
			})
			if tc.wantError == "" {
				if run.Status != domain.RunStatusSucceeded || run.CompareSummaries["compare"].Matched != 2 {
					t.Fatalf("lineage-preserving compare failed: %+v", run)
				}
			} else if run.Status != domain.RunStatusFailed || !strings.Contains(run.Error, tc.wantError) || strings.Contains(run.Error, "Binder Error") {
				t.Fatalf("lineage-breaking compare error = %q", run.Error)
			}
		})
	}
}

func importForParity(t *testing.T, s *Server, path, projectID string) domain.Dataset {
	t.Helper()
	var dataset domain.Dataset
	lifecycleRequest(t, s, http.MethodPost, "/import", map[string]string{"filePath": path, "projectId": projectID}, &dataset)
	return dataset
}

func normalizeParityRows(rows []map[string]any) []map[string]any {
	out := make([]map[string]any, len(rows))
	for i, row := range rows {
		out[i] = make(map[string]any, len(row))
		for key, value := range row {
			values, ok := value.([]any)
			if !ok {
				out[i][key] = value
				continue
			}
			ids := make([]any, len(values))
			for j, item := range values {
				ids[j] = normalizeParityID(item)
			}
			out[i][key] = ids
		}
	}
	return out
}

func normalizeParityID(value any) any {
	text, ok := value.(string)
	if !ok {
		return value
	}
	for _, side := range []string{"expected:", "actual:"} {
		if len(text) > len(side)+36 && text[:len(side)] == side {
			return side + text[len(text)-1:]
		}
	}
	return text
}

func readParityFile(t *testing.T, path string) []byte {
	t.Helper()
	contents, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return contents
}
