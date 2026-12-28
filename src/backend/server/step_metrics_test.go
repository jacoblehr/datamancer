package server

import (
	"os"
	"path/filepath"
	"slices"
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

// A new derived column that loses unreadable values warns; a row whose source
// was already blank does not.
func TestNewDerivedColumnReportsLostValues(t *testing.T) {
	dir := t.TempDir()
	s, _ := lifecycleServer(t, filepath.Join(dir, "datamancer.db"))
	input := filepath.Join(dir, "in.csv")
	if err := os.WriteFile(input, []byte("id,Amount,qty\n1,12.5,2\n2,abc,2\n3,xyz,2\n4,,2\n5,7,\n"), 0600); err != nil {
		t.Fatal(err)
	}
	recipe := `version: workflow.v1
name: Derived losses
steps:
  - {id: number, name: number, type: transform, op: derived, outputColumn: total, params: {expression: "TRY_CAST(amount AS DOUBLE) * qty"}}
`
	result, err := s.RunHeadless(t.Context(), recipe, input, filepath.Join(dir, "out.csv"))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{`step "number": 2 value(s) became empty in total`}
	if got := StepWarnings(result.Run); !slices.Equal(got, want) {
		t.Fatalf("warnings: %q", got)
	}
}
