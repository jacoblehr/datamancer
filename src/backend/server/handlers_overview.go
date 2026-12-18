package server

import (
	"context"
	"net/http"
	"slices"
	"time"

	"datamancer/src/backend/domain"
	"datamancer/src/backend/recipe"
)

// RunBrief is the latest run of a workflow, for overviews.
type RunBrief struct {
	ID        string           `json:"id"`
	Status    domain.RunStatus `json:"status"`
	StartedAt time.Time        `json:"startedAt"`
	RowsOut   int64            `json:"rowsOut"`
	Drift     int              `json:"drift"`
	Emptied   int64            `json:"emptied"`
	Error     string           `json:"error,omitempty"`
	// Input is the name of the primary input dataset (or file).
	Input string `json:"input,omitempty"`
	// Blocked marks a failed run whose compare gate held back output: the
	// comparison completed and found blockers, which is a result, not a crash.
	Blocked bool `json:"blocked,omitempty"`
	// RecipeChanged marks a run of an earlier recipe: the workflow has been
	// edited since, so its outcome may not hold for the current steps.
	RecipeChanged bool `json:"recipeChanged,omitempty"`
}

// WorkflowHealth is one workflow in a project overview.
type WorkflowHealth struct {
	ID      string    `json:"id"`
	Name    string    `json:"name"`
	Steps   int       `json:"steps"`
	LastRun *RunBrief `json:"lastRun,omitempty"`
	Runs    int       `json:"runs"`
}

// ProjectOverview summarises a project's workflows and their latest runs.
type ProjectOverview struct {
	ProjectID string           `json:"projectId"`
	Datasets  int              `json:"datasets"`
	Workflows []WorkflowHealth `json:"workflows"`
}

func (s *Server) projectOverview(ctx context.Context, projectID string) (ProjectOverview, error) {
	out := ProjectOverview{ProjectID: projectID, Workflows: []WorkflowHealth{}}
	datasets, err := s.store.ListDatasetsByProject(projectID)
	if err != nil {
		return out, err
	}
	out.Datasets = len(slices.DeleteFunc(datasets, derivedDataset))
	workflows, err := s.store.ListWorkflowsByProject(projectID)
	if err != nil {
		return out, err
	}
	for _, wf := range workflows {
		health := WorkflowHealth{ID: wf.ID, Name: wf.Name, Steps: len(wf.Steps)}
		count, latest, err := s.store.RunOverview(ctx, wf.ID)
		if err != nil {
			return out, err
		}
		health.Runs = count
		if latest != nil {
			health.LastRun = s.runBrief(latest, wf)
		}
		out.Workflows = append(out.Workflows, health)
	}
	return out, nil
}

func (s *Server) runBrief(run *domain.Run, wf *domain.Workflow) *RunBrief {
	brief := &RunBrief{ID: run.ID, Status: run.Status, StartedAt: run.StartedAt, RowsOut: run.Metrics.RowsOut, Drift: len(run.Drift), Error: run.Error}
	if run.Status == domain.RunStatusFailed && run.CheckFailure != nil {
		brief.Blocked = run.CompareSummaries[run.CheckFailure.StepID].GateFailed
	}
	if run.Provenance != nil && run.Provenance.RecipeSHA256 != "" {
		brief.RecipeChanged = run.Provenance.RecipeSHA256 != recipe.Fingerprint(wf)
	}
	for _, m := range run.StepMetrics {
		brief.Emptied += m.EmptiedValues()
	}
	if id := run.InputFiles[primaryInputKey(wf)]; id != "" {
		if ds, err := s.store.GetDataset(id); err == nil {
			brief.Input = ds.Name
		}
	}
	return brief
}

// handleProjectOverviews returns an overview of every project.
func (s *Server) handleProjectOverviews(w http.ResponseWriter, r *http.Request) {
	projects, err := s.store.ListProjects()
	if err != nil {
		s.internalError(w, err)
		return
	}
	overviews := make([]ProjectOverview, 0, len(projects))
	for _, p := range projects {
		o, err := s.projectOverview(r.Context(), p.ID)
		if err != nil {
			s.internalError(w, err)
			return
		}
		overviews = append(overviews, o)
	}
	writeJSON(w, http.StatusOK, overviews)
}

// handleProjectOverview returns one project's overview.
func (s *Server) handleProjectOverview(w http.ResponseWriter, r *http.Request) {
	o, err := s.projectOverview(r.Context(), r.PathValue("id"))
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, o)
}
