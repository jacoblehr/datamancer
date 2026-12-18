package server

import (
	"context"
	"sync"
	"testing"
	"time"

	"datamancer/src/backend/domain"
)

// Test conveniences over the production entry points.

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

// waitForJobFinished waits until the scheduler has finished a run's job, so
// its terminal state change has been handled.
func waitForJobFinished(t *testing.T, s *Server, runID string) {
	t.Helper()
	waitForServerCondition(t, 5*time.Second, func() bool {
		job, ok := s.sched.GetJob("job_" + runID)
		return !ok || job.FinishedAt != nil
	})
}

// CheckAutomations performs one poll and waits for the checks it starts.
func (s *Server) CheckAutomations(ctx context.Context, now time.Time) {
	var active sync.WaitGroup
	s.startAutomationChecks(ctx, now, &active)
	active.Wait()
}
