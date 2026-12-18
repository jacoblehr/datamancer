package server

import (
	"os"
	"path/filepath"
	"testing"

	"datamancer/src/backend/domain"
)

// A gated comparison is a verification result, not a crash: the overview marks
// it blocked, and the findings table's natural nulls are not "emptied" values.
func TestGatedCompareRunIsBlockedWithoutEmptiedNoise(t *testing.T) {
	dir := t.TempDir()
	s, closeServer := lifecycleServer(t, filepath.Join(dir, "metadata.db"))
	defer closeServer()
	write := func(name, contents string) string {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	// Two input rows and two findings (one missing, one unexpected): equal row
	// counts used to make every null finding column count as emptied.
	expected := write("expected.csv", "id,value\n1,A\n2,B\n")
	actual := write("actual.csv", "id,value\n1,A\n3,C\n")
	recipe := `version: workflow.v1
name: Blocked brief
inputs:
  - id: main
    columns:
      - {name: id, type: integer, required: true}
      - {name: value, type: string, required: true}
  - id: actual
    columns:
      - {name: id, type: integer, required: true}
      - {name: value, type: string, required: true}
steps:
  - id: compare
    op: compare
    params:
      input: actual
      keys: [{expected: id, actual: id}]
      fields: [{expected: value, actual: value}]
`
	result, err := s.RunHeadlessInputs(t.Context(), recipe, map[string]string{"": expected, "actual": actual}, filepath.Join(dir, "out.csv"), HeadlessOptions{})
	if err == nil || result == nil || result.Run == nil {
		t.Fatalf("want a gated failed run, got %v %+v", err, result)
	}
	run := result.Run
	for _, m := range run.StepMetrics {
		if m.Op == string(domain.OpCompare) && len(m.NewNulls) > 0 {
			t.Fatalf("compare step reported emptied values: %+v", m.NewNulls)
		}
	}
	brief := s.runBrief(run, &domain.Workflow{})
	if !brief.Blocked || brief.Emptied != 0 {
		t.Fatalf("brief = %+v, want blocked with no emptied values", brief)
	}

	crashed := *run
	crashed.CheckFailure = nil
	if s.runBrief(&crashed, &domain.Workflow{}).Blocked {
		t.Fatal("a failure without a compare gate must not read as blocked")
	}
}
