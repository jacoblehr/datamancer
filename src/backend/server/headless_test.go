package server

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const headlessRecipe = `version: workflow.v2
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
	s, _ := lifecycleServer(t, filepath.Join(dir, "data", "refinery.db"))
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
	if _, err := s.RunHeadless(t.Context(), noAlias, m2, out); !IsBindingNotReady(err) {
		t.Fatalf("renamed column without alias: %v", err)
	}
	for name, bad := range map[string]string{
		"bad yaml":     "version: [",
		"old version":  "version: workflow.v1\nname: x\n",
		"no name":      "version: workflow.v2\n",
		"bad contract": "version: workflow.v2\nname: x\ninputs: [{id: main, columns: [{name: a}, {name: A}]}]\n",
		"bad step":     "version: workflow.v2\nname: x\nsteps: [{id: s, type: transform, op: nope}]\n",
	} {
		if _, err := s.RunHeadless(t.Context(), bad, m1, out); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}
