package server

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"datamancer/src/backend/domain"
)

// deleteStatus issues DELETE /datasets/{id} and returns the status and body.
func deleteStatus(t *testing.T, s *Server, id string) (int, string) {
	t.Helper()
	req := httptest.NewRequest(http.MethodDelete, "/datasets/"+id, nil)
	rec := httptest.NewRecorder()
	s.mux.ServeHTTP(rec, req)
	return rec.Code, rec.Body.String()
}

// TestDeleteDatasetRefusesReferencedByRun covers each field a saved run uses
// as evidence, and the queued-run input references.
func TestDeleteDatasetRefusesReferencedByRun(t *testing.T) {
	cases := []struct {
		name string
		run  domain.Run
	}{
		{"input", domain.Run{InputDatasetID: "ds"}},
		{"output", domain.Run{OutputDatasetID: "ds"}},
		{"step intermediate", domain.Run{StepDatasetIDs: []string{"ds"}}},
		{"provenance snapshot", domain.Run{Provenance: &domain.RunProvenance{Snapshots: map[string]string{"main": "ds"}}}},
		{"check failure snapshot", domain.Run{CheckFailure: &domain.RunCheckFailure{SnapshotID: "ds"}}},
		{"compare findings", domain.Run{CompareSummaries: map[string]domain.CompareSummary{"c": {FindingsDataset: "ds"}}}},
		{"reference input", domain.Run{ReferenceInputs: map[string]*domain.RunReferenceInput{"r": {DatasetID: "ds"}}}},
		{"reference binding", domain.Run{ReferenceInputs: map[string]*domain.RunReferenceInput{"r": {Binding: domain.InputBinding{DatasetID: "ds"}}}}},
		{"run binding", domain.Run{Binding: &domain.InputBinding{DatasetID: "ds"}}},
		{"queued input file", domain.Run{Status: domain.RunStatusPending, InputFiles: map[string]string{"main": "ds"}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			s, _ := lifecycleServer(t, filepath.Join(dir, "metadata.db"))
			snapshot := plantFile(t, filepath.Join(dir, "datasets", strings.Repeat("c", 64)+".parquet"))
			if err := s.store.SaveDataset(&domain.Dataset{ID: "ds", Name: "Customers", SnapshotPath: snapshot}); err != nil {
				t.Fatal(err)
			}
			saveWorkflowFixtures(t, s.store, "wf")
			run := tc.run
			run.ID, run.WorkflowID = "run-1", "wf"
			if err := s.store.SaveRun(&run); err != nil {
				t.Fatal(err)
			}

			code, body := deleteStatus(t, s, "ds")
			if code != http.StatusConflict {
				t.Fatalf("status %d, want 409: %s", code, body)
			}
			if !strings.Contains(body, "1 saved run(s)") || !strings.Contains(body, "Nothing was deleted") {
				t.Errorf("message lacks run count or consequence: %s", body)
			}
			if _, err := s.store.GetDataset("ds"); err != nil {
				t.Errorf("referenced dataset metadata removed: %v", err)
			}
			if _, err := os.Stat(snapshot); err != nil {
				t.Errorf("referenced snapshot removed: %v", err)
			}
		})
	}
}

func TestDeleteDatasetCountsEveryReferencingRun(t *testing.T) {
	dir := t.TempDir()
	s, _ := lifecycleServer(t, filepath.Join(dir, "metadata.db"))
	if err := s.store.SaveDataset(&domain.Dataset{ID: "ds", Name: "Customers"}); err != nil {
		t.Fatal(err)
	}
	saveWorkflowFixtures(t, s.store, "wf")
	for _, run := range []*domain.Run{
		{ID: "a", WorkflowID: "wf", InputDatasetID: "ds"},
		{ID: "b", WorkflowID: "wf", OutputDatasetID: "ds"},
		{ID: "c", WorkflowID: "wf", InputDatasetID: "other"},
	} {
		if err := s.store.SaveRun(run); err != nil {
			t.Fatal(err)
		}
	}
	code, body := deleteStatus(t, s, "ds")
	if code != http.StatusConflict || !strings.Contains(body, "2 saved run(s)") {
		t.Fatalf("status %d, body %s; want 409 naming 2 runs", code, body)
	}
}

// TestDeleteDatasetNamesReferencingWorkflows checks the refusal names each
// workflow once: by current name, else the run's captured name, else its ID.
func TestDeleteDatasetNamesReferencingWorkflows(t *testing.T) {
	dir := t.TempDir()
	s, _ := lifecycleServer(t, filepath.Join(dir, "metadata.db"))
	if err := s.store.SaveDataset(&domain.Dataset{ID: "ds", Name: "Customers"}); err != nil {
		t.Fatal(err)
	}
	for _, wf := range []*domain.Workflow{
		{ID: "w1", Name: "Monthly close"}, {ID: "w2", Name: "Unrelated"},
		// Unnamed records exercise the captured-name and ID fallbacks.
		{ID: "captured"}, {ID: "bare-id"},
	} {
		if err := s.store.SaveWorkflow(wf); err != nil {
			t.Fatal(err)
		}
	}
	for _, run := range []*domain.Run{
		{ID: "a", WorkflowID: "w1", InputDatasetID: "ds"},
		{ID: "b", WorkflowID: "w1", OutputDatasetID: "ds"},
		{ID: "c", WorkflowID: "captured", InputDatasetID: "ds", Provenance: &domain.RunProvenance{WorkflowName: "Audit"}},
		{ID: "d", WorkflowID: "bare-id", InputDatasetID: "ds"},
		{ID: "e", WorkflowID: "w2", InputDatasetID: "other"},
	} {
		if err := s.store.SaveRun(run); err != nil {
			t.Fatal(err)
		}
	}
	code, body := deleteStatus(t, s, "ds")
	want := `4 saved run(s) of workflow(s) \"Audit\", \"Monthly close\", \"bare-id\";`
	if code != http.StatusConflict || !strings.Contains(body, want) || strings.Contains(body, "Unrelated") {
		t.Fatalf("status %d, body %s; want 409 containing %s", code, body, want)
	}
}

// TestDeleteDatasetUnreferencedStillWorks checks that a dataset no run uses is
// deleted, including one only a workflow or an unrelated run mentions.
func TestDeleteDatasetUnreferencedStillWorks(t *testing.T) {
	dir := t.TempDir()
	s, _ := lifecycleServer(t, filepath.Join(dir, "metadata.db"))
	snapshot := plantFile(t, filepath.Join(dir, "datasets", strings.Repeat("d", 64)+".parquet"))
	if err := s.store.SaveDataset(&domain.Dataset{ID: "ds", Name: "Loose", SnapshotPath: snapshot}); err != nil {
		t.Fatal(err)
	}
	saveWorkflowFixtures(t, s.store, "wf")
	if err := s.store.SaveRun(&domain.Run{ID: "r", WorkflowID: "wf", InputDatasetID: "elsewhere"}); err != nil {
		t.Fatal(err)
	}
	code, body := deleteStatus(t, s, "ds")
	if code != http.StatusNoContent {
		t.Fatalf("status %d, want 204: %s", code, body)
	}
	if _, err := s.store.GetDataset("ds"); err == nil {
		t.Error("unreferenced dataset metadata kept")
	}
	if _, err := os.Stat(snapshot); !os.IsNotExist(err) {
		t.Errorf("unreferenced snapshot kept: %v", err)
	}
}

// TestDeleteDatasetBusyDuringRun checks that a run holding the shared lock
// makes the delete fail rather than race with the run's evidence.
func TestDeleteDatasetBusyDuringRun(t *testing.T) {
	dir := t.TempDir()
	s, _ := lifecycleServer(t, filepath.Join(dir, "metadata.db"))
	if err := s.store.SaveDataset(&domain.Dataset{ID: "ds", Name: "Customers"}); err != nil {
		t.Fatal(err)
	}
	s.snapshotWork.RLock()
	code, body := deleteStatus(t, s, "ds")
	s.snapshotWork.RUnlock()
	if code != http.StatusConflict {
		t.Fatalf("status %d during a run, want 409: %s", code, body)
	}
	if _, err := s.store.GetDataset("ds"); err != nil {
		t.Errorf("dataset removed while a run was active: %v", err)
	}
}
