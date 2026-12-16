package store

import (
	"path/filepath"
	"testing"

	"datamancer/src/backend/domain"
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
	// The same input is never re-captured from a later, drifted file.
	replacement := domain.InputContract{ID: "main", Schema: []domain.ColumnContract{{Name: "drifted_header", Required: true}}}
	again, err := s.EnsureInputContract(wf.ID, replacement)
	if err != nil {
		t.Fatal(err)
	}
	if again.Name != "Latest name" || again.Steps[0].ID != "keep-step" || len(again.InputContracts) != 1 || again.InputContracts[0].Schema[0].Name != "name" || again.Version != originalVersion {
		t.Fatalf("baseline was replaced or workflow changes lost: %+v", again)
	}
	// A different input (e.g. a join's reference input) is captured alongside.
	reference := domain.InputContract{ID: "prices", Schema: []domain.ColumnContract{{Name: "sku", Required: true}}}
	withReference, err := s.EnsureInputContract(wf.ID, reference)
	if err != nil {
		t.Fatal(err)
	}
	if len(withReference.InputContracts) != 2 || withReference.InputContracts[0].Schema[0].Name != "name" || withReference.InputContracts[1].ID != "prices" {
		t.Fatalf("reference input capture: %+v", withReference.InputContracts)
	}
}
