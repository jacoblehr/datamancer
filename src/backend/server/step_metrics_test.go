package server

import (
	"os"
	"path/filepath"
	"testing"
)

// Blanks in a column a step adds were never values: an unmatched join row and
// a renamed column with a blank must not be reported as emptied.
func TestNewColumnBlanksAreNotReportedAsEmptied(t *testing.T) {
	dir := t.TempDir()
	s, _ := lifecycleServer(t, filepath.Join(dir, "datamancer.db"))
	write := func(name, body string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	inputs := map[string]string{
		"":        write("members.csv", "id,region,b\n1,north,x\n2,nowhere,\n"),
		"regions": write("regions.csv", "region,manager\nnorth,Ada\n"),
	}
	recipe := `version: workflow.v1
name: New column blanks
inputs:
  - id: main
  - id: regions
steps:
  - {id: rename, type: transform, op: rename_columns, params: {mapping: {b: c}}}
  - {id: lookup, type: transform, op: join, params: {input: regions, "on": [region], how: left}}
`
	result, err := s.RunHeadlessInputs(t.Context(), recipe, inputs, filepath.Join(dir, "out.csv"), HeadlessOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if lines := StepWarnings(result.Run); len(lines) != 0 {
		t.Fatalf("nothing was emptied: %v", lines)
	}
}
