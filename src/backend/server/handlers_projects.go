package server

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"datamancer/src/backend/domain"
	"datamancer/src/backend/store"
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
		s.writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) handleUpdateProject(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	existing, err := s.store.GetProject(id)
	if err != nil {
		s.writeErr(w, err)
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
	if r.URL.Query().Get("discard") == "true" {
		s.discardProject(w, id)
		return
	}
	if err := s.deleteWhenQuiet(r.Context(), deletionScope{id: id, project: true}, func() error { return s.store.DeleteProject(id) }); err != nil {
		s.writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// discardProject undoes a project whose first import failed: it also removes
// the folders created for it, so "nothing was saved" stays true. A project that
// holds anything is refused.
func (s *Server) discardProject(w http.ResponseWriter, id string) {
	// Imports and runs hold the shared lock, so none can be writing into the
	// project while it is checked and removed.
	if !s.snapshotWork.TryLock() {
		s.writeErr(w, errSnapshotBusy)
		return
	}
	defer s.snapshotWork.Unlock()
	p, err := s.store.GetProject(id)
	if err != nil {
		s.writeErr(w, err)
		return
	}
	err = s.store.DiscardProject(id)
	if errors.Is(err, store.ErrProjectNotEmpty) {
		writeError(w, http.StatusConflict, fmt.Sprintf("project %q has datasets or workflows and was not discarded. Nothing was deleted", p.Name))
		return
	}
	if err != nil {
		s.internalError(w, err)
		return
	}
	removeEmptyProjectFolders(p)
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
