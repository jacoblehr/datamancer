package server

import (
	"errors"
	"net/http"
	"slices"
	"strings"

	"datamancer/src/backend/domain"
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

// handleCreateProject makes a project from a folder: the chosen directory,
// or a new folder named after the project under ~/Datamancer. Recipe files
// already in its workflows folder become its workflows.
func (s *Server) handleCreateProject(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name      string `json:"name"`
		Directory string `json:"directory"`
	}
	if err := readBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	if strings.TrimSpace(req.Name) == "" && req.Directory == "" {
		writeError(w, http.StatusBadRequest, "choose a folder or a name")
		return
	}
	p := domain.Project{Name: strings.TrimSpace(req.Name), Directory: req.Directory}
	if _, err := s.createProject(&p); err != nil {
		if errors.Is(err, errProjectRoot) {
			writeError(w, http.StatusUnprocessableEntity, err.Error())
			return
		}
		if p.ID != "" {
			_ = s.store.DeleteProject(p.ID)
		}
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, p)
}

func (s *Server) handleGetProject(w http.ResponseWriter, r *http.Request) {
	p, err := s.store.GetProject(r.PathValue("id"))
	if err != nil {
		s.writeLookupError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) handleUpdateProject(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	existing, err := s.store.GetProject(id)
	if err != nil {
		s.writeLookupError(w, err)
		return
	}
	// The folder is fixed when the project is created; only the name changes.
	var patch struct {
		Name string `json:"name"`
	}
	if err := readBody(w, r, &patch); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	if patch.Name != "" {
		existing.Name = patch.Name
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
