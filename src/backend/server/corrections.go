package server

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strconv"

	"github.com/google/uuid"
	"refinery/src/backend/domain"
)

const correctionChangesMeta = "correctionRowsChanged"

type correctionDraft struct {
	StepID string            `json:"stepId,omitempty"`
	Config domain.StepConfig `json:"config"`
}

// handleSaveCorrection saves the configured step, named contract and selected
// reference together. No incomplete placeholder step is written by quick-add.
func (s *Server) handleSaveCorrection(w http.ResponseWriter, r *http.Request) {
	var req struct {
		correctionDraft
		ReferenceID string `json:"referenceId"`
	}
	if err := readBody(w, r, &req); err != nil || req.ReferenceID == "" {
		writeError(w, http.StatusBadRequest, "select a correction dataset")
		return
	}
	if _, err := s.store.GetDataset(req.ReferenceID); err != nil {
		writeError(w, http.StatusBadRequest, "correction dataset not found")
		return
	}
	wf := s.editRecipe(w, r, func(wf *domain.Workflow) error {
		if _, err := applyCorrectionDraft(wf, req.correctionDraft, false); err != nil {
			return workflowProblem{http.StatusBadRequest, err.Error()}
		}
		if wf.SelectedInputs == nil {
			wf.SelectedInputs = map[string]string{}
		}
		params, _ := req.Config["params"].(map[string]any)
		input, _ := params["input"].(string)
		wf.SelectedInputs[input] = req.ReferenceID
		return nil
	})
	if wf != nil {
		writeJSON(w, http.StatusOK, wf)
	}
}

// applyCorrectionDraft edits only the request's workflow copy. New steps are
// previewed at the end; an existing correction is previewed in place.
func applyCorrectionDraft(wf *domain.Workflow, draft correctionDraft, preview bool) (string, error) {
	if draft.Config["op"] != string(domain.OpApplyCorrections) {
		return "", fmt.Errorf("draft must be an apply_corrections step")
	}
	params, _ := draft.Config["params"].(map[string]any)
	input, _ := params["input"].(string)
	if input == primaryInputKey(wf) {
		return "", fmt.Errorf("choose a separate named correction input")
	}
	if !hasInputContract(wf, input) {
		wf.InputContracts = append(wf.InputContracts, domain.InputContract{ID: input, Name: input, Required: true})
	}
	if draft.StepID != "" {
		for i, step := range wf.Steps {
			if step.ID == draft.StepID && step.Config["op"] == string(domain.OpApplyCorrections) {
				oldParams, _ := step.Config["params"].(map[string]any)
				if oldParams["input"] != input {
					return "", fmt.Errorf("the name of a saved correction input cannot change in a draft")
				}
				wf.Steps[i].Config = draft.Config
				if preview {
					wf.Steps[i].Enabled = true
				}
				return step.ID, domain.ValidateCorrections(wf)
			}
		}
		return "", fmt.Errorf("correction step not found")
	}
	id := uuid.NewString()
	position := 0
	for _, step := range wf.Steps {
		position = max(position, step.Position+1)
	}
	target, _ := draft.Config["column"].(string)
	wf.Steps = append(wf.Steps, domain.WorkflowStep{ID: id, Type: domain.StepTypeTransform, Name: "Correct " + target, Enabled: true, Position: position, Config: draft.Config})
	return id, domain.ValidateCorrections(wf)
}

// A removed correction's now-unreferenced contract must not be mistaken
// for a second primary input. Leave references shared by other steps alone.
func removeUnusedCorrectionInput(wf *domain.Workflow, name string) {
	if name == "" {
		return
	}
	for _, step := range wf.Steps {
		params, _ := step.Config["params"].(map[string]any)
		if params["input"] == name {
			return
		}
	}
	wf.InputContracts = slices.DeleteFunc(wf.InputContracts, func(c domain.InputContract) bool { return c.ID == name })
	delete(wf.SelectedInputs, name)
}

func hasInputContract(wf *domain.Workflow, name string) bool {
	for _, c := range wf.InputContracts {
		if c.ID == name {
			return true
		}
	}
	return false
}

func (s *Server) applyCorrections(ctx context.Context, input *domain.Dataset, spec domain.TransformSpec, cacheID string) (*domain.Dataset, error) {
	if spec.BoundReferenceID == "" {
		return nil, fmt.Errorf("apply_corrections: select a dataset for the named correction input")
	}
	reference, err := s.bindingDataset(ctx, spec.BoundReferenceID)
	if err != nil {
		return nil, fmt.Errorf("apply_corrections: the bound reference snapshot is unavailable")
	}
	query, changed, err := s.duckDB.CorrectionsRelation(ctx, input, reference, spec)
	if err != nil {
		return nil, err
	}
	out, err := s.sqlDataset(ctx, input, query)
	if err != nil {
		return nil, err
	}
	out.Meta = map[string]string{correctionChangesMeta: strconv.FormatInt(changed, 10)}
	return out, s.recordStepCache(out, cacheID)
}
