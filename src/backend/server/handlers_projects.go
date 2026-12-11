package server

import (
	"net/http"
	"slices"
	"time"

	"refinery/src/backend/domain"

	"github.com/google/uuid"
)

// ── Projects ──────────────────────────────────────────────────────────────────

func (s *Server) handleListProjects(w http.ResponseWriter, r *http.Request) {
	projects, err := s.store.ListProjects()
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, projects)
}

func (s *Server) handleCreateProject(w http.ResponseWriter, r *http.Request) {
	var p domain.Project
	if err := readBody(w, r, &p); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	if p.Name == "" {
		writeError(w, http.StatusBadRequest, "name is required")
		return
	}
	p.ID = uuid.New().String()
	p.CreatedAt = time.Now()
	p.UpdatedAt = p.CreatedAt
	if err := s.store.SaveProject(&p); err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, p)
}

func (s *Server) handleGetProject(w http.ResponseWriter, r *http.Request) {
	p, err := s.store.GetProject(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) handleUpdateProject(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	existing, err := s.store.GetProject(id)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	var patch struct {
		Name      string `json:"name"`
		Directory string `json:"directory"`
	}
	if err := readBody(w, r, &patch); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	if patch.Name != "" {
		existing.Name = patch.Name
	}
	if patch.Directory != "" {
		existing.Directory = patch.Directory
	}
	if err := s.store.SaveProject(existing); err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, existing)
}

func (s *Server) handleDeleteProject(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.store.DeleteProject(id); err != nil {
		s.internalError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleListProjectWorkflows(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	wfs, err := s.store.ListWorkflowsByProject(id)
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, wfs)
}

func (s *Server) handleListProjectDatasets(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("id")
	// Load persisted dataset metadata from the store.
	stored, err := s.store.ListDatasetsByProject(projectID)
	if err != nil {
		s.internalError(w, err)
		return
	}
	// Merge with any in-memory datasets for this project that may not be
	// persisted yet (edge case during the same session).
	seen := make(map[string]struct{}, len(stored))
	for _, ds := range stored {
		seen[ds.ID] = struct{}{}
	}
	s.datasetMu.RLock()
	for _, ds := range s.datasets {
		if ds.ProjectID == projectID {
			if _, ok := seen[ds.ID]; !ok {
				summary := *ds
				summary.Rows = nil
				stored = append(stored, &summary)
			}
		}
	}
	s.datasetMu.RUnlock()

	if r.URL.Query().Get("all") != "true" {
		stored = slices.DeleteFunc(stored, derivedDataset)
	}
	writeJSON(w, http.StatusOK, stored)
}

// derivedDataset reports whether a dataset was produced from another one (a
// step result, run output, binding or preview) rather than imported. Project
// listings show imports only; derived data is reached through its workflow.
func derivedDataset(ds *domain.Dataset) bool {
	return ds.SourceID != "" || ds.Meta[producedByMeta] != "" || ds.Meta[stepCacheMeta] != ""
}
