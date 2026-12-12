package store

import (
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"testing"

	"refinery/src/backend/domain"
)

func TestConcurrentWorkflowEditsRecordDistinctVersions(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "metadata.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	wf := &domain.Workflow{Name: "Orders", Version: 1}
	if err := s.SaveWorkflow(wf); err != nil {
		t.Fatal(err)
	}

	const edits = 8
	var workers sync.WaitGroup
	for i := range edits {
		workers.Go(func() {
			_, err := s.EditWorkflow(t.Context(), wf.ID, func(latest *domain.Workflow) (bool, error) {
				latest.Steps = append(latest.Steps, domain.WorkflowStep{ID: fmt.Sprint(i)})
				return true, nil
			})
			if err != nil {
				t.Error(err)
			}
		})
	}
	workers.Wait()

	versions, err := s.ListWorkflowVersions(wf.ID)
	if err != nil || len(versions) != edits+1 {
		t.Fatalf("expected %d versions, got %+v (%v)", edits+1, versions, err)
	}
	for i, v := range versions {
		if v.Version != edits+1-i || v.StepCount != edits-i {
			t.Fatalf("version %d lost an edit: %+v", i, v)
		}
	}

	rejected := errors.New("invalid change")
	_, err = s.EditWorkflow(t.Context(), wf.ID, func(latest *domain.Workflow) (bool, error) {
		latest.Steps = nil
		return false, rejected
	})
	if !errors.Is(err, rejected) {
		t.Fatalf("EditWorkflow error = %v, want %v", err, rejected)
	}
	current, err := s.GetWorkflow(wf.ID)
	if err != nil || current.Version != edits+1 || len(current.Steps) != edits {
		t.Fatalf("rejected edit changed saved recipe: %+v (%v)", current, err)
	}
}
