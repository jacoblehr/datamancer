package server

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"refinery/src/backend/binding"
	"refinery/src/backend/domain"
	"refinery/src/backend/recipe"

	"github.com/google/uuid"
)

// ── Workflows ─────────────────────────────────────────────────────────────────

func (s *Server) handleListWorkflows(w http.ResponseWriter, r *http.Request) {
	wfs, err := s.store.ListWorkflows()
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, wfs)
}

func (s *Server) handleCreateWorkflow(w http.ResponseWriter, r *http.Request) {
	var wf domain.Workflow
	if err := readBody(w, r, &wf); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	wf.ID = uuid.New().String()
	wf.Version = 1
	if err := s.store.SaveWorkflow(&wf); err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, wf)
}

func (s *Server) handleImportWorkflow(w http.ResponseWriter, r *http.Request) {
	var req struct {
		FilePath  string `json:"filePath"`
		ProjectID string `json:"projectId,omitempty"`
	}
	if err := readBody(w, r, &req); err != nil || req.FilePath == "" {
		writeError(w, http.StatusBadRequest, "filePath is required")
		return
	}
	if req.ProjectID != "" {
		if _, err := s.store.GetProject(req.ProjectID); err != nil {
			writeError(w, http.StatusNotFound, "project not found")
			return
		}
	}
	wf, err := readWorkflowFile(req.FilePath)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	// A file import creates a new workflow, never an update to the original.
	wf.ID = uuid.New().String()
	if wf.Version == 0 {
		wf.Version = 1
	}
	if req.ProjectID != "" {
		wf.ProjectID = req.ProjectID
	}
	wf.CreatedAt = time.Now()
	wf.UpdatedAt = wf.CreatedAt
	if err := s.store.SaveWorkflow(wf); err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, wf)
}

func yamlRecipePath(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	return ext == ".yaml" || ext == ".yml"
}

func readWorkflowFile(path string) (*domain.Workflow, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("could not read workflow file: %w", err)
	}
	if yamlRecipePath(path) {
		wf, err := recipe.Unmarshal(string(data))
		if err != nil {
			return nil, err
		}
		if strings.TrimSpace(wf.Name) == "" {
			return nil, fmt.Errorf("recipe: name is required")
		}
		for _, contract := range wf.InputContracts {
			if len(contract.Schema) > 0 {
				if err := binding.ValidateContract(contract); err != nil {
					return nil, fmt.Errorf("recipe input %q: %w", contract.ID, err)
				}
			}
		}
		return wf, nil
	}
	var wf domain.Workflow
	if err := json.Unmarshal(data, &wf); err != nil {
		return nil, fmt.Errorf("invalid workflow JSON: %w", err)
	}
	return &wf, nil
}

func (s *Server) handleExportWorkflow(w http.ResponseWriter, r *http.Request) {
	var req struct {
		OutputPath string `json:"outputPath"`
	}
	if err := readBody(w, r, &req); err != nil || req.OutputPath == "" {
		writeError(w, http.StatusBadRequest, "outputPath is required")
		return
	}
	wf, err := s.store.GetWorkflow(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "workflow not found")
		return
	}
	var data []byte
	if yamlRecipePath(req.OutputPath) {
		var text string
		text, err = recipe.Marshal(wf)
		data = []byte(text)
	} else {
		data, err = json.MarshalIndent(wf, "", "  ")
	}
	if err != nil {
		s.internalError(w, err)
		return
	}
	if err := os.WriteFile(req.OutputPath, data, 0o644); err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"outputPath": req.OutputPath})
}

func (s *Server) handleGetWorkflow(w http.ResponseWriter, r *http.Request) {
	wf, err := s.store.GetWorkflow(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, wf)
}

func (s *Server) handleUpdateWorkflow(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	existing, err := s.store.GetWorkflow(id)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	if err := readBody(w, r, existing); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	existing.ID = id
	for _, contract := range existing.InputContracts {
		if err := binding.ValidateContract(contract); err != nil {
			writeError(w, http.StatusUnprocessableEntity, "input contract: "+err.Error())
			return
		}
	}
	existing.Version++
	if err := s.store.SaveWorkflow(existing); err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, existing)
}

// handleSelectInputs remembers the datasets chosen for a workflow's inputs so
// reopening the workflow restores them. It is not a recipe change, so the
// workflow version is unchanged. Unknown datasets are rejected.
func (s *Server) handleSelectInputs(w http.ResponseWriter, r *http.Request) {
	wf, err := s.store.GetWorkflow(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	var req struct {
		Inputs map[string]string `json:"inputs"`
	}
	if err := readBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	selected := map[string]string{}
	for key, id := range req.Inputs {
		if id == "" {
			continue
		}
		if _, ok := s.getDatasetSummary(id); !ok {
			if _, err := s.store.GetDataset(id); err != nil {
				writeError(w, http.StatusBadRequest, fmt.Sprintf("input %q: unknown dataset %q", key, id))
				return
			}
		}
		selected[key] = id
	}
	wf.SelectedInputs = selected
	if err := s.store.SaveWorkflow(wf); err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, wf)
}

// handleUpdateContractSchema replaces one input contract's columns (names,
// types, required flags, aliases). The contract's identity is kept, so
// existing runs stay attributable; the next binding uses the new schema.
func (s *Server) handleUpdateContractSchema(w http.ResponseWriter, r *http.Request) {
	wf, err := s.store.GetWorkflow(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	var req struct {
		Schema []domain.ColumnContract `json:"schema"`
	}
	if err := readBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	contractID := r.PathValue("contractId")
	for i := range wf.InputContracts {
		if wf.InputContracts[i].ID != contractID {
			continue
		}
		updated := wf.InputContracts[i]
		updated.Schema = req.Schema
		for j := range updated.Schema {
			updated.Schema[j].Name = strings.TrimSpace(updated.Schema[j].Name)
		}
		if err := binding.ValidateContract(updated); err != nil {
			writeError(w, http.StatusUnprocessableEntity, err.Error())
			return
		}
		wf.InputContracts[i] = updated
		wf.Version++
		if err := s.store.SaveWorkflow(wf); err != nil {
			s.internalError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, wf)
		return
	}
	writeError(w, http.StatusNotFound, fmt.Sprintf("input contract %q not found", contractID))
}

func (s *Server) handleDeleteWorkflow(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteWorkflow(r.PathValue("id")); err != nil {
		s.internalError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ── Steps ─────────────────────────────────────────────────────────────────────

func (s *Server) handleAddStep(w http.ResponseWriter, r *http.Request) {
	wf, err := s.store.GetWorkflow(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	var step domain.WorkflowStep
	if err := readBody(w, r, &step); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	step.ID = uuid.New().String()
	step.Enabled = true
	step.Position = len(wf.Steps)
	wf.Steps = append(wf.Steps, step)
	wf.Version++
	if err := s.store.SaveWorkflow(wf); err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, step)
}

func (s *Server) handleUpdateStep(w http.ResponseWriter, r *http.Request) {
	wf, err := s.store.GetWorkflow(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	stepID := r.PathValue("stepId")
	var patch struct {
		Enabled *bool                  `json:"enabled"`
		Name    string                 `json:"name"`
		Config  map[string]interface{} `json:"config"`
	}
	if err := readBody(w, r, &patch); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	found := false
	for i, st := range wf.Steps {
		if st.ID == stepID {
			if patch.Enabled != nil {
				wf.Steps[i].Enabled = *patch.Enabled
			}
			if patch.Name != "" {
				wf.Steps[i].Name = patch.Name
			}
			if patch.Config != nil {
				wf.Steps[i].Config = patch.Config
			}
			found = true
			break
		}
	}
	if !found {
		writeError(w, http.StatusNotFound, "step not found")
		return
	}
	wf.Version++
	if err := s.store.SaveWorkflow(wf); err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, wf)
}

func (s *Server) handleRemoveStep(w http.ResponseWriter, r *http.Request) {
	wf, err := s.store.GetWorkflow(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	stepID := r.PathValue("stepId")
	filtered := wf.Steps[:0]
	for _, st := range wf.Steps {
		if st.ID != stepID {
			filtered = append(filtered, st)
		}
	}
	wf.Steps = filtered
	wf.Version++
	if err := s.store.SaveWorkflow(wf); err != nil {
		s.internalError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleReorderStep(w http.ResponseWriter, r *http.Request) {
	wf, err := s.store.GetWorkflow(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	var req struct {
		Position int `json:"position"`
	}
	if err := readBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	stepID := r.PathValue("stepId")
	idx := -1
	for i, st := range wf.Steps {
		if st.ID == stepID {
			idx = i
			break
		}
	}
	if idx < 0 {
		writeError(w, http.StatusNotFound, "step not found")
		return
	}
	step := wf.Steps[idx]
	wf.Steps = append(wf.Steps[:idx], wf.Steps[idx+1:]...)
	pos := req.Position
	if pos < 0 {
		pos = 0
	}
	if pos > len(wf.Steps) {
		pos = len(wf.Steps)
	}
	wf.Steps = append(wf.Steps[:pos], append([]domain.WorkflowStep{step}, wf.Steps[pos:]...)...)
	for i := range wf.Steps {
		wf.Steps[i].Position = i
	}
	wf.Version++
	if err := s.store.SaveWorkflow(wf); err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, wf)
}

// ── Recipe ────────────────────────────────────────────────────────────────────

func (s *Server) handleGetRecipe(w http.ResponseWriter, r *http.Request) {
	wf, err := s.store.GetWorkflow(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	yaml, err := recipe.Marshal(wf)
	if err != nil {
		s.internalError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/yaml")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(yaml))
}

func (s *Server) handleImportRecipe(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20) // 1 MiB limit
	body, err := io.ReadAll(r.Body)
	defer r.Body.Close()
	if err != nil {
		writeError(w, http.StatusBadRequest, "failed to read body")
		return
	}
	wf, err := recipe.Unmarshal(string(body))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	// Assign IDs and merge into the existing workflow if one exists.
	existingID := r.PathValue("id")
	existing, lookupErr := s.store.GetWorkflow(existingID)
	if lookupErr == nil {
		wf.ID = existing.ID
		wf.Version = existing.Version + 1
	} else {
		wf.ID = uuid.New().String()
		wf.Version = 1
	}
	if err := s.store.SaveWorkflow(wf); err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, wf)
}
