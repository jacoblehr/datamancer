package store

import (
	"path/filepath"
	"testing"

	"refinery/src/backend/domain"
)

func TestEnsureInputContractCapturesOnceWithoutOverwritingWorkflow(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "metadata.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	wf := &domain.Workflow{ID: "workflow", Name: "Latest name", Steps: []domain.WorkflowStep{{ID: "keep-step"}}}
	if err := s.SaveWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	first := domain.InputContract{ID: "main", Schema: []domain.ColumnContract{{Name: "name", Required: true}}}
	captured, err := s.EnsureInputContract(wf.ID, first)
	if err != nil {
		t.Fatal(err)
	}
	originalVersion := captured.Version
	replacement := domain.InputContract{ID: "other", Schema: []domain.ColumnContract{{Name: "drifted_header", Required: true}}}
	again, err := s.EnsureInputContract(wf.ID, replacement)
	if err != nil {
		t.Fatal(err)
	}
	if again.Name != "Latest name" || again.Steps[0].ID != "keep-step" || again.InputContracts[0].ID != "main" || again.InputContracts[0].Schema[0].Name != "name" || again.Version != originalVersion {
		t.Fatalf("baseline was replaced or workflow changes lost: %+v", again)
	}
}
