package server

import (
	"net/http"
	"strings"

	"datamancer/src/backend/catalog"
	"datamancer/src/backend/diagnose"
	"datamancer/src/backend/generate"
)

// handleGenerateRecipe drafts a recipe from the dataset's issue scan. It
// profiles the snapshot, reads no cell values and runs nothing; the caller
// decides which steps to add.
func (s *Server) handleGenerateRecipe(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	ds, err := s.bindingDataset(r.Context(), id)
	if err != nil {
		s.datasetError(w, err)
		return
	}
	profile, err := s.profileDataset(r.Context(), id)
	if err != nil {
		s.datasetError(w, err)
		return
	}
	draft, err := generate.FromInspect(InspectProfile(ds.Name, profile, false))
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, draft)
}

// handleValidateRecipe reports structural problems per step, without data.
func (s *Server) handleValidateRecipe(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Recipe string `json:"recipe"`
	}
	if err := readBody(w, r, &req); err != nil || strings.TrimSpace(req.Recipe) == "" {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	writeJSON(w, http.StatusOK, catalog.Validate(req.Recipe))
}

// handleCatalog returns the step catalog and expression language.
func (s *Server) handleCatalog(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"version":     "workflow.v1",
		"steps":       catalog.Steps(),
		"expressions": catalog.Expressions(),
	})
}

// handleRunFix explains a failed run and proposes fixes from what the run
// recorded. It reads no cell values and changes nothing.
func (s *Server) handleRunFix(w http.ResponseWriter, r *http.Request) {
	run, err := s.store.GetRun(r.PathValue("id"))
	if err != nil {
		s.writeLookupError(w, err)
		return
	}
	// The workflow only supplies step names; a deleted workflow still diagnoses.
	wf, _ := s.store.GetWorkflow(run.WorkflowID)
	diagnosis := diagnose.Diagnose(run, wf)
	if diagnosis == nil {
		writeError(w, http.StatusConflict, "this run did not fail")
		return
	}
	writeJSON(w, http.StatusOK, diagnosis)
}
