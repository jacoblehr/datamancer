package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"datamancer/src/backend/backup"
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
		out := filepath.Join(t.TempDir(), "findings.csv")
		var written map[string]string
		lifecycleRequest(t, s, http.MethodPost, "/runs/"+runID+"/compare/compare/export", map[string]string{"outputPath": out}, &written)
		data, err := os.ReadFile(out)
		if err != nil || written["outputPath"] != out {
			t.Fatalf("export %s: %v %v", runID, written, err)
		}
		return data
	}
	originalQuery, replayQuery := query(original.ID), query(replayed.ID)
	if !bytes.Contains(originalQuery, []byte(`"missing":1`)) || !bytes.Contains(replayQuery, []byte(`"missing":1`)) {
		t.Fatalf("query lost durable findings: original=%s replay=%s", originalQuery, replayQuery)
	}
	originalExport, replayExport := export(original.ID), export(replayed.ID)
	if !bytes.Equal(originalExport, replayExport) || !bytes.Contains(originalExport, []byte("missing")) {
		t.Fatalf("replay export changed findings: original=%s replay=%s", originalExport, replayExport)
	}

	plan, _, err := s.cleanup(t.Context(), -1, true, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.cleanup(t.Context(), -1, false, plan.Token); err != nil {
		t.Fatalf("cleanup removed or rejected referenced findings: %v", err)
	}
	if _, _, err := s.cleanup(t.Context(), -1, true, ""); err != nil {
		t.Fatal(err)
	}
	for _, runID := range []string{original.ID, replayed.ID} {
		req := httptest.NewRequest(http.MethodGet, "/runs/"+runID+"/compare/compare/findings", nil)
		rec := httptest.NewRecorder()
		s.mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || !bytes.Contains(rec.Body.Bytes(), []byte(`"missing":1`)) {
			t.Fatalf("cleanup lost findings for %s: %d %s", runID, rec.Code, rec.Body.String())
		}
	}
}

func TestCompareGatePolicyAndAttributionRespectSubsetAndExclusions(t *testing.T) {
	defaultPolicy, err := compareFailOn(domain.TransformSpec{})
	if err != nil || len(defaultPolicy) != 4 {
		t.Fatalf("default policy = %#v, %v", defaultPolicy, err)
	}
	for _, excluded := range []string{"match", "tolerated"} {
		for _, category := range defaultPolicy {
			if category == excluded {
				t.Fatalf("default policy unexpectedly includes %s", excluded)
			}
		}
	}
	summary := domain.CompareSummary{FailOn: []string{"missing", "match", "tolerated"}, Discrepant: 4, Tolerated: 1, Missing: 2, Matched: 3}
	triggers := compareGateTriggers("compare-two", summary)
	if len(triggers) != 3 || triggers[0].StepID != "compare-two" || triggers[0].Category != "missing" || triggers[0].Count != 2 || triggers[1].Category != "tolerated" || triggers[1].Count != 1 || triggers[2].Category != "match" || triggers[2].Count != 3 {
		t.Fatalf("subset attribution = %+v", triggers)
	}
	if _, err := compareFailOn(domain.TransformSpec{Params: map[string]any{"fail_on": []any{"missing", "missing"}}}); err != nil {
		t.Fatal(err)
	} else if policy, _ := compareFailOn(domain.TransformSpec{Params: map[string]any{"fail_on": []any{"missing", "missing"}}}); len(policy) != 1 || policy[0] != "missing" {
		t.Fatalf("duplicate explicit policy not normalized: %#v", policy)
	}
}

func TestFindingsParquetBackupRestoreRemainsQueryable(t *testing.T) {
	dir := t.TempDir()
	s, closeServer := lifecycleServer(t, filepath.Join(dir, backup.DatabaseName))
	write := func(name, contents string) string {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	expected := write("expected.csv", "id,value\n1,A\n")
	actual := write("actual.csv", "id,value\n1,B\n")
	recipe := `version: workflow.v1
name: Findings backup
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
	archive := filepath.Join(t.TempDir(), "findings.tar.gz")
	if err := backup.Create(t.Context(), s.store.DB(), dir, archive); err != nil {
		t.Fatal(err)
	}
	closeServer()
	restoredDir := filepath.Join(t.TempDir(), "restored")
	if err := backup.Restore(archive, restoredDir); err != nil {
		t.Fatal(err)
	}
	restored, _ := lifecycleServer(t, filepath.Join(restoredDir, backup.DatabaseName))
	var page map[string]any
	lifecycleRequest(t, restored, http.MethodGet, "/runs/"+result.Run.ID+"/compare/compare/findings", nil, &page)
	if page["summary"] == nil || !bytes.Contains(mustJSON(t, page), []byte(`"discrepant":1`)) {
		t.Fatalf("restored findings were not queryable: %+v", page)
	}
}

func mustJSON(t *testing.T, value any) []byte {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return data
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
