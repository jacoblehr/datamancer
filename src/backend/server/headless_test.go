package server

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const headlessRecipe = `version: workflow.v1
name: Monthly customers
inputs:
  - id: main
    columns:
      - {name: name, type: string, required: true, aliases: [customer_name]}
      - {name: email, type: string, required: true}
steps:
  - {id: trim, type: transform, column: name, op: trim}
`

func TestRunHeadlessAppliesRecipeAndKeepsHistory(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "data"), 0700); err != nil {
		t.Fatal(err)
	}
	s, _ := lifecycleServer(t, filepath.Join(dir, "data", "datamancer.db"))
	write := func(name, body string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	m1 := write("m1.csv", "name,email\n Ada ,a@x.io\n")
	m2 := write("m2.csv", "customer_name,email\n Bob ,b@x.io\n")
	out := filepath.Join(dir, "out", "clean.csv")

	first, err := s.RunHeadless(t.Context(), headlessRecipe, m1, out)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(out); string(got) != "name,email\nAda,a@x.io\n" {
		t.Fatalf("output: %q", got)
	}
	// The alias binds the renamed column; the run joins the same workflow.
	second, err := s.RunHeadless(t.Context(), headlessRecipe, m2, out)
	if err != nil {
		t.Fatal(err)
	}
	if second.Run.WorkflowID != first.Run.WorkflowID || second.Run.PreviousRunID != first.Run.ID {
		t.Fatalf("history not kept: %+v", second.Run)
	}
	if got, _ := os.ReadFile(out); !strings.Contains(string(got), "Bob,b@x.io") {
		t.Fatalf("second output: %q", got)
	}

	noAlias := strings.Replace(headlessRecipe, ", aliases: [customer_name]", "", 1)
	if _, err := s.RunHeadless(t.Context(), noAlias, m2, out); !IsBindingNotReady(err) || !strings.HasPrefix(err.Error(), `input "main":`) {
		t.Fatalf("renamed column without alias: %v", err)
	}
	for name, bad := range map[string]string{
		"bad yaml":            "version: [",
		"unsupported version": "version: workflow.v2\nname: x\n",
		"no name":             "version: workflow.v1\n",
		"bad contract":        "version: workflow.v1\nname: x\ninputs: [{id: main, columns: [{name: a}, {name: A}]}]\n",
		"bad step":            "version: workflow.v1\nname: x\nsteps: [{id: s, type: transform, op: nope}]\n",
	} {
		if _, err := s.RunHeadless(t.Context(), bad, m1, out); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestRunHeadlessNamesImportAndUnnamedStepFailures(t *testing.T) {
	dir := t.TempDir()
	s, _ := lifecycleServer(t, filepath.Join(dir, "datamancer.db"))
	input := filepath.Join(dir, "input.csv")
	out := filepath.Join(dir, "out.csv")
	if _, err := s.RunHeadless(t.Context(), headlessRecipe, input, out); err == nil || !strings.HasPrefix(err.Error(), "import "+input+": ") {
		t.Fatalf("expected import error for %s, got %v", input, err)
	}
	if err := os.WriteFile(input, []byte("name,email\n Ada ,a@x.io\n"), 0600); err != nil {
		t.Fatal(err)
	}
	badStep := strings.Replace(headlessRecipe, "column: name, op: trim", "column: absent, op: trim", 1)
	if _, err := s.RunHeadless(t.Context(), badStep, input, out); err == nil || !strings.HasPrefix(err.Error(), `step "trim":`) {
		t.Fatalf("expected unnamed step's ID in error, got %v", err)
	}
}

// A contract column's maxEmptied limit fails the run like a check step:
// nothing is written and the run is recorded as failed.
func TestRunHeadlessEnforcesEmptiedLimit(t *testing.T) {
	dir := t.TempDir()
	s, _ := lifecycleServer(t, filepath.Join(dir, "datamancer.db"))
	input := filepath.Join(dir, "in.csv")
	if err := os.WriteFile(input, []byte("name,email\nAda,a@x.io\nBob,not-an-email\nCy,also bad\n"), 0600); err != nil {
		t.Fatal(err)
	}
	recipe := func(limit string) string {
		return `version: workflow.v1
name: Limits
inputs:
  - id: main
    columns:
      - {name: name, type: string}
      - {name: email, type: string, max_emptied: ` + limit + `}
steps:
  - {id: check, type: transform, column: email, op: validate_email}
`
	}
	out := filepath.Join(dir, "out.csv")
	result, err := s.RunHeadless(t.Context(), recipe("1"), input, out)
	if !IsCheckFailed(err) || !strings.Contains(err.Error(), "2 value(s) became empty in email (limit 1)") {
		t.Fatalf("over the limit: %v", err)
	}
	if result == nil || result.Run.Status != "failed" {
		t.Fatalf("run not recorded as failed: %+v", result)
	}
	if _, statErr := os.Stat(out); !os.IsNotExist(statErr) {
		t.Fatal("output written despite the limit")
	}
	if _, err := s.RunHeadless(t.Context(), recipe("2"), input, out); err != nil {
		t.Fatalf("within the limit: %v", err)
	}
}
