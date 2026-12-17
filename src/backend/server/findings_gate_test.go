package server

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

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

func TestFailedCompareReplayPublishesIndependentFindingsQueryAndExport(t *testing.T) {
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
name: Failed compare replay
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
	if err == nil || !IsFindingGate(err) || result == nil || result.Run == nil {
		t.Fatalf("failed compare = %v, result = %+v", err, result)
	}
	original := result.Run
	originalSummary := original.CompareSummaries["compare"]
	if original.Status != domain.RunStatusFailed || originalSummary.FindingsDataset == "" || !originalSummary.GateFailed {
		t.Fatalf("failed compare did not persist findings: %+v", original)
	}

	var accepted domain.Run
	lifecycleRequest(t, s, http.MethodPost, "/runs/"+original.ID+"/replay", nil, &accepted)
	var replayed *domain.Run
	waitForServerCondition(t, 5*time.Second, func() bool {
		var err error
		replayed, err = s.store.GetRun(accepted.ID)
		if err != nil {
			t.Fatal(err)
		}
		return replayed.Status == domain.RunStatusFailed
	})
	replayedSummary := replayed.CompareSummaries["compare"]
	// A replay must preserve the failed compare outcome as well as its evidence.
	if replayed.ReplayedFrom != original.ID || replayedSummary.FindingsDataset == "" || !replayedSummary.GateFailed {
		t.Fatalf("failed compare replay: %+v", replayed)
	}
	if replayedSummary.FindingsDataset == originalSummary.FindingsDataset {
		t.Fatalf("replay aliased findings dataset %q", replayedSummary.FindingsDataset)
	}

	query := func(runID string) []byte {
		req := httptest.NewRequest(http.MethodGet, "/runs/"+runID+"/compare/compare/findings", nil)
		rec := httptest.NewRecorder()
		s.mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("query %s status = %d, body = %s", runID, rec.Code, rec.Body.String())
		}
		return rec.Body.Bytes()
	}
	export := func(runID string) []byte {
		req := httptest.NewRequest(http.MethodGet, "/runs/"+runID+"/compare/compare/findings.csv", nil)
		rec := httptest.NewRecorder()
		s.mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("export %s status = %d, body = %s", runID, rec.Code, rec.Body.String())
		}
		return rec.Body.Bytes()
	}
	originalQuery, replayQuery := query(original.ID), query(replayed.ID)
	if !bytes.Contains(originalQuery, []byte(`"missing":1`)) || !bytes.Contains(replayQuery, []byte(`"missing":1`)) {
		t.Fatalf("query lost durable findings: original=%s replay=%s", originalQuery, replayQuery)
	}
	originalExport, replayExport := export(original.ID), export(replayed.ID)
	if !bytes.Equal(originalExport, replayExport) || !bytes.Contains(originalExport, []byte("missing")) {
		t.Fatalf("replay export changed findings: original=%s replay=%s", originalExport, replayExport)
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
