package server

import (
	"context"
	"sync"
	"testing"
	"time"

	"datamancer/src/backend/domain"
	"datamancer/src/backend/store"
)

// Test conveniences over the production entry points.

func saveWorkflowFixtures(t *testing.T, st *store.Store, ids ...string) {
	t.Helper()
	for _, id := range ids {
		if err := st.SaveWorkflow(&domain.Workflow{ID: id, Name: id}); err != nil {
			t.Fatal(err)
		}
	}
}

// keepRunsPerWorkflow is the step-cache depth tests clean up with.
const keepRunsPerWorkflow = 2

func (s *Server) executeRun(ctx context.Context, run *domain.Run, wf *domain.Workflow) error {
	return s.executeRunWithOptions(ctx, run, wf, runOptions{})
}

func (s *Server) RunHeadless(ctx context.Context, recipeYAML, inputPath, outputPath string) (*HeadlessResult, error) {
	return s.RunHeadlessInputs(ctx, recipeYAML, map[string]string{"": inputPath}, outputPath, HeadlessOptions{})
}

func (s *Server) collectGarbage(ctx context.Context) (GCResult, error) {
	_, result, err := s.cleanup(ctx, keepRunsPerWorkflow, false, "")
	return result, err
}

// CheckAutomations performs one poll and waits for the checks it starts.
func (s *Server) CheckAutomations(ctx context.Context, now time.Time) {
	var active sync.WaitGroup
	s.startAutomationChecks(ctx, now, &active)
	active.Wait()
}
