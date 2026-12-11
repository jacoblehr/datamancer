package server

import (
	"net/http"
	"strconv"

	"refinery/src/backend/binding"
	"refinery/src/backend/recipe"
)

// ── Recipe versions ──────────────────────────────────────────────────────────
//
// Every save that bumps a workflow's version is kept (store.workflow_versions),
// so the Recipe panel can list versions, diff any two recipes and restore one.

func (s *Server) handleListWorkflowVersions(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, err := s.store.GetWorkflow(id); err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	versions, err := s.store.ListWorkflowVersions(id)
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, versions)
}

func (s *Server) handleGetVersionRecipe(w http.ResponseWriter, r *http.Request) {
	version, err := strconv.Atoi(r.PathValue("version"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "version must be a number")
		return
	}
	wf, err := s.store.GetWorkflowVersion(r.PathValue("id"), version)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	text, err := recipe.Marshal(wf)
	if err != nil {
		s.internalError(w, err)
		return
	}
	// JSON, not raw YAML: the desktop shell's IPC proxy carries JSON only.
	writeJSON(w, http.StatusOK, map[string]any{"version": version, "savedAt": wf.UpdatedAt, "recipe": text})
}

// handleRestoreVersion makes an old version's steps and contracts current
// again, as a new version, so the restore itself can be undone. Runs, the
// remembered inputs and automation settings are unchanged.
func (s *Server) handleRestoreVersion(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	version, err := strconv.Atoi(r.PathValue("version"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "version must be a number")
		return
	}
	current, err := s.store.GetWorkflow(id)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	old, err := s.store.GetWorkflowVersion(id, version)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	for _, contract := range old.InputContracts {
		if len(contract.Schema) > 0 {
			if err := binding.ValidateContract(contract); err != nil {
				writeError(w, http.StatusUnprocessableEntity, "input contract: "+err.Error())
				return
			}
		}
	}
	current.Name = old.Name
	current.Steps = old.Steps
	current.InputContracts = old.InputContracts
	current.OutputContracts = old.OutputContracts
	current.Version++
	if err := s.store.SaveWorkflow(current); err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, current)
}
