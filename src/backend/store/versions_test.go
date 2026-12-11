package store

import (
	"path/filepath"
	"testing"

	"refinery/src/backend/domain"
)

func TestWorkflowVersionsAreRecorded(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "metadata.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	wf := &domain.Workflow{Name: "Orders", Version: 1}
	if err := s.SaveWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	wf.Steps = append(wf.Steps, domain.WorkflowStep{ID: "trim", Name: "Trim"})
	wf.Version++
	if err := s.SaveWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	// Remembering inputs keeps the version and does not record UI state.
	wf.SelectedInputs = map[string]string{domain.SelectedPrimaryInput: "ds"}
	if err := s.SaveWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	versions, err := s.ListWorkflowVersions(wf.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(versions) != 2 || versions[0].Version != 2 || versions[0].StepCount != 1 || versions[1].StepCount != 0 {
		t.Fatalf("versions = %+v", versions)
	}
	v1, err := s.GetWorkflowVersion(wf.ID, 1)
	if err != nil || len(v1.Steps) != 0 {
		t.Fatalf("version 1 = %+v, %v", v1, err)
	}
	v2, err := s.GetWorkflowVersion(wf.ID, 2)
	if err != nil || v2.SelectedInputs != nil {
		t.Fatalf("version 2 = %+v, %v", v2, err)
	}
	if _, err := s.GetWorkflowVersion(wf.ID, 9); err == nil {
		t.Fatal("missing version: want error")
	}
	if err := s.DeleteWorkflow(wf.ID); err != nil {
		t.Fatal(err)
	}
	if versions, _ := s.ListWorkflowVersions(wf.ID); len(versions) != 0 {
		t.Fatalf("versions after delete = %+v", versions)
	}
}
