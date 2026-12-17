package server

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"datamancer/src/backend/domain"
)

func TestFindingsGatePersistsFailedRunAndAuthoritativeSnapshot(t *testing.T) {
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
	expected := write("expected.csv", "id,value\n1,A\n2,B\n")
	actual := write("actual.csv", "id,value\n1,A\n3,C\n")
	recipe := `version: workflow.v1
name: Findings gate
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
  - id: remove-findings
    op: filter_rows
    params: {expression: "category = 'match'"}
`
	result, err := s.RunHeadlessInputs(t.Context(), recipe, map[string]string{"": expected, "actual": actual}, filepath.Join(dir, "out.csv"), HeadlessOptions{})
	if err == nil || !IsFindingGate(err) || !errors.As(err, new(*FindingGateError)) {
		t.Fatalf("error = %v, want finding gate", err)
	}
	if result == nil || result.Run == nil || result.Run.Status != domain.RunStatusFailed {
		t.Fatalf("failed run was not returned: %+v", result)
	}
	run := result.Run
	summary, ok := run.CompareSummaries["compare"]
	if !ok || summary.FindingsDataset == "" || !summary.GateFailed || summary.Missing != 1 {
		t.Fatalf("authoritative summary not persisted: %+v", run.CompareSummaries)
	}
	if run.CheckFailure == nil || len(run.CheckFailure.Triggers) != 2 || run.CheckFailure.Triggers[0].Category != "missing" || run.CheckFailure.Triggers[0].Count != 1 || run.CheckFailure.Triggers[1].Category != "unexpected" || run.CheckFailure.Triggers[1].Count != 1 {
		t.Fatalf("gate triggers: %+v", run.CheckFailure)
	}
	if _, err := os.Stat(filepath.Join(dir, "out.csv")); !os.IsNotExist(err) {
		t.Fatalf("failed gate wrote output: %v", err)
	}
	stored, err := s.store.GetRun(run.ID)
	if err != nil || stored.CompareSummaries["compare"].FindingsDataset != summary.FindingsDataset {
		t.Fatalf("stored failed run: %v %+v", err, stored)
	}
	var page map[string]any
	lifecycleRequest(t, s, http.MethodGet, "/runs/"+run.ID+"/compare/compare/findings", nil, &page)
	if page["summary"] == nil {
		t.Fatalf("saved findings are not queryable: %+v", page)
	}
}

func TestCompareFailOnPolicyAllowsExplicitEmptyOverride(t *testing.T) {
	spec := domain.TransformSpec{Params: map[string]any{"fail_on": []any{}}}
	policy, err := compareFailOn(spec)
	if err != nil || len(policy) != 0 {
		t.Fatalf("empty override = %#v, %v", policy, err)
	}
	if policy, err = compareFailOn(domain.TransformSpec{}); err != nil || len(policy) != 4 {
		t.Fatalf("default policy = %#v, %v", policy, err)
	}
	if _, err := compareFailOn(domain.TransformSpec{Params: map[string]any{"fail_on": []any{"not_a_category"}}}); err == nil {
		t.Fatal("invalid fail_on category accepted")
	}
}
