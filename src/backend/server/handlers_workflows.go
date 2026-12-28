package server

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"datamancer/src/backend/binding"
	"datamancer/src/backend/domain"
	"datamancer/src/backend/recipe"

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
	var req struct {
		Name           string                 `json:"name"`
		ProjectID      string                 `json:"projectId"`
		Steps          []domain.WorkflowStep  `json:"steps"`
		InputContracts []domain.InputContract `json:"inputContracts"`
		SelectedInputs map[string]string      `json:"selectedInputs"`
	}
	if err := readBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	wf := domain.Workflow{ID: uuid.New().String(), Version: 1, Name: req.Name, ProjectID: req.ProjectID,
		Steps: req.Steps, InputContracts: req.InputContracts, SelectedInputs: req.SelectedInputs}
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
			s.writeErr(w, err)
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
	wf.Version = 1
	wf.ProjectID = req.ProjectID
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
	if !yamlRecipePath(path) {
		return nil, fmt.Errorf("choose a YAML recipe ending in .yaml or .yml")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("could not read workflow file: %w", err)
	}
	return parseRecipe(string(data))
}

// parseRecipe reads recipe YAML and checks what every consumer relies on: a
// name and valid input contracts. Callers that run the recipe also compile it.
func parseRecipe(text string) (*domain.Workflow, error) {
	wf, err := recipe.Unmarshal(text)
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

func (s *Server) handleGetWorkflow(w http.ResponseWriter, r *http.Request) {
	wf, err := s.store.GetWorkflow(r.PathValue("id"))
	if err != nil {
		s.writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, wf)
}

// handleGetWorkflowRecipe returns the workflow as recipe YAML, as written to
// its recipe file, for the app to show read-only.
func (s *Server) handleGetWorkflowRecipe(w http.ResponseWriter, r *http.Request) {
	wf, err := s.store.GetWorkflow(r.PathValue("id"))
	if err != nil {
		s.writeErr(w, err)
		return
	}
	text, err := recipe.Encode(wf)
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"recipe": text})
}

func (s *Server) handleUpdateWorkflow(w http.ResponseWriter, r *http.Request) {
	var patch struct {
		Name           *string                 `json:"name"`
		Steps          *[]domain.WorkflowStep  `json:"steps"`
		InputContracts *[]domain.InputContract `json:"inputContracts"`
	}
	if err := readBody(w, r, &patch); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	wf := s.editRecipe(w, r, func(wf *domain.Workflow) error {
		if patch.Name != nil {
			wf.Name = *patch.Name
		}
		if patch.Steps != nil {
			wf.Steps = *patch.Steps
		}
		if patch.InputContracts != nil {
			wf.InputContracts = *patch.InputContracts
		}
		if err := validateWorkflowSteps(wf); err != nil {
			return err
		}
		for _, contract := range wf.InputContracts {
			if err := binding.ValidateContract(contract); err != nil {
				return workflowProblem{http.StatusUnprocessableEntity, "input contract: " + err.Error()}
			}
		}
		return nil
	})
	if wf != nil {
		writeJSON(w, http.StatusOK, wf)
	}
}

// handleSelectInputs remembers the datasets chosen for a workflow's inputs so
// reopening the workflow restores them. It is not a recipe change, so the
// workflow version is unchanged. Unknown datasets are rejected.
func (s *Server) handleSelectInputs(w http.ResponseWriter, r *http.Request) {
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
		if _, err := s.store.GetDataset(id); err != nil {
			writeError(w, http.StatusBadRequest, fmt.Sprintf("input %q: unknown dataset %q", key, id))
			return
		}
		selected[key] = id
	}
	wf, err := s.store.SelectWorkflowInputs(r.Context(), r.PathValue("id"), selected)
	if err != nil {
		s.writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, wf)
}

// handleUpdateContractSchema replaces one input contract's columns (names,
// types, required flags, aliases). The contract's identity is kept, so
// existing runs stay attributable; the next binding uses the new schema.
func (s *Server) handleUpdateContractSchema(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Schema []domain.ColumnContract `json:"schema"`
	}
	if err := readBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	for i := range req.Schema {
		req.Schema[i].Name = strings.TrimSpace(req.Schema[i].Name)
	}
	contractID := r.PathValue("contractId")
	wf := s.editRecipe(w, r, func(wf *domain.Workflow) error {
		idx := slices.IndexFunc(wf.InputContracts, func(c domain.InputContract) bool { return c.ID == contractID })
		if idx < 0 {
			return workflowProblem{http.StatusNotFound, fmt.Sprintf("input contract %q not found", contractID)}
		}
		wf.InputContracts[idx].Schema = req.Schema
		if err := binding.ValidateContract(wf.InputContracts[idx]); err != nil {
			return workflowProblem{http.StatusUnprocessableEntity, err.Error()}
		}
		return nil
	})
	if wf != nil {
		writeJSON(w, http.StatusOK, wf)
	}
}

func (s *Server) handleDeleteWorkflow(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.deleteWhenQuiet(r.Context(), deletionScope{id: id}, func() error { return s.store.DeleteWorkflow(id) }); err != nil {
		s.writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ── Steps ─────────────────────────────────────────────────────────────────────

// handleAddStep appends a step, or inserts it at the optional `insertAt`
// index, as one recipe version.
func (s *Server) handleAddStep(w http.ResponseWriter, r *http.Request) {
	var req struct {
		domain.WorkflowStep
		InsertAt       *int         `json:"insertAt,omitempty"`
		ExpectedRecipe *draftRecipe `json:"expectedRecipe,omitempty"`
	}
	if err := readBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	step := req.WorkflowStep
	step.ID, step.Enabled = uuid.NewString(), true
	wf := s.editRecipe(w, r, func(wf *domain.Workflow) error {
		if err := req.ExpectedRecipe.check(wf); err != nil {
			return err
		}
		pos := len(wf.Steps)
		if req.InsertAt != nil {
			pos = min(max(*req.InsertAt, 0), len(wf.Steps))
		}
		wf.Steps = slices.Insert(wf.Steps, pos, step)
		for i := range wf.Steps {
			wf.Steps[i].Position = i
		}
		step.Position = pos
		return validateWorkflowSteps(wf)
	})
	if wf != nil {
		writeJSON(w, http.StatusCreated, step)
	}
}

func (s *Server) handleUpdateStep(w http.ResponseWriter, r *http.Request) {
	var patch struct {
		Enabled *bool          `json:"enabled"`
		Name    string         `json:"name"`
		Config  map[string]any `json:"config"`
	}
	if err := readBody(w, r, &patch); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	stepID := r.PathValue("stepId")
	wf := s.editRecipe(w, r, func(wf *domain.Workflow) error {
		idx := workflowStepIndex(wf, stepID)
		if idx < 0 {
			return workflowProblem{http.StatusNotFound, "step not found"}
		}
		step := &wf.Steps[idx]
		if patch.Enabled != nil {
			step.Enabled = *patch.Enabled
		}
		if patch.Name != "" {
			step.Name = patch.Name
		}
		if patch.Config != nil {
			step.Config = patch.Config
		}
		return validateWorkflowSteps(wf)
	})
	if wf != nil {
		writeJSON(w, http.StatusOK, wf)
	}
}

func validateWorkflowSteps(wf *domain.Workflow) error {
	if err := domain.ValidateReplacements(wf); err != nil {
		return workflowProblem{http.StatusBadRequest, err.Error()}
	}
	return nil
}

func workflowStepIndex(wf *domain.Workflow, stepID string) int {
	return slices.IndexFunc(wf.Steps, func(step domain.WorkflowStep) bool { return step.ID == stepID })
}

func (s *Server) handleRemoveStep(w http.ResponseWriter, r *http.Request) {
	stepID := r.PathValue("stepId")
	wf := s.editRecipe(w, r, func(wf *domain.Workflow) error {
		var replacementInput string
		wf.Steps = slices.DeleteFunc(wf.Steps, func(step domain.WorkflowStep) bool {
			if step.ID != stepID {
				return false
			}
			if step.Config["op"] == string(domain.OpReplaceFromInput) {
				params, _ := step.Config["params"].(map[string]any)
				replacementInput, _ = params["input"].(string)
			}
			return true
		})
		removeUnusedReplacementInput(wf, replacementInput)
		return nil
	})
	if wf != nil {
		w.WriteHeader(http.StatusNoContent)
	}
}

func (s *Server) handleReorderStep(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Position int `json:"position"`
	}
	if err := readBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	stepID := r.PathValue("stepId")
	wf := s.editRecipe(w, r, func(wf *domain.Workflow) error {
		idx := workflowStepIndex(wf, stepID)
		if idx < 0 {
			return workflowProblem{http.StatusNotFound, "step not found"}
		}
		step := wf.Steps[idx]
		wf.Steps = slices.Delete(wf.Steps, idx, idx+1)
		pos := min(max(req.Position, 0), len(wf.Steps))
		wf.Steps = slices.Insert(wf.Steps, pos, step)
		for i := range wf.Steps {
			wf.Steps[i].Position = i
		}
		return nil
	})
	if wf != nil {
		writeJSON(w, http.StatusOK, wf)
	}
}
