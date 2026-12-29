package server

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strconv"

	"datamancer/src/backend/domain"
	"datamancer/src/backend/duckdb"

	"github.com/google/uuid"
)

const replacementChangesMeta = "replacementRowsChanged"

type replacementDraft struct {
	StepID   string            `json:"stepId,omitempty"`
	InsertAt *int              `json:"insertAt,omitempty"`
	Config   domain.StepConfig `json:"config"`
}

// handleSaveReplacement saves the configured replace_from_input step, its named
// contract and the selected reference together. A draft with a stepId fills
// that blank or existing step; one without inserts or appends a new step.
func (s *Server) handleSaveReplacement(w http.ResponseWriter, r *http.Request) {
	var req struct {
		replacementDraft
		ReferenceID    string       `json:"referenceId"`
		ExpectedRecipe *draftRecipe `json:"expectedRecipe,omitempty"`
	}
	if err := readBody(w, r, &req); err != nil || req.ReferenceID == "" {
		writeError(w, http.StatusBadRequest, "select a replacement dataset")
		return
	}
	if _, err := s.store.GetDataset(req.ReferenceID); err != nil {
		writeError(w, http.StatusBadRequest, "replacement dataset not found")
		return
	}
	wf := s.editRecipe(w, r, func(wf *domain.Workflow) error {
		if err := req.ExpectedRecipe.check(wf); err != nil {
			return err
		}
		if _, err := applyReplacementDraft(wf, req.replacementDraft, false); err != nil {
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

// applyReplacementDraft edits only the request's workflow copy. New steps are
// previewed at their insertion point; existing steps are previewed in place.
func applyReplacementDraft(wf *domain.Workflow, draft replacementDraft, preview bool) (string, error) {
	if draft.Config["op"] != string(domain.OpReplaceFromInput) {
		return "", fmt.Errorf("draft must be a %s step", domain.OpReplaceFromInput)
	}
	params, _ := draft.Config["params"].(map[string]any)
	input, _ := params["input"].(string)
	if input == primaryInputKey(wf) {
		return "", fmt.Errorf("choose a separate named replacement input")
	}
	if !hasInputContract(wf, input) {
		wf.InputContracts = append(wf.InputContracts, domain.InputContract{ID: input, Name: input, Required: true})
	}
	if draft.StepID != "" {
		for i, step := range wf.Steps {
			if step.ID != draft.StepID {
				continue
			}
			switch step.Config["op"] {
			case nil, "":
				if step.Name == "" || step.Name == "New step" {
					wf.Steps[i].Name = replaceFromInputName(draft)
				}
			case string(domain.OpReplaceFromInput):
				oldParams, _ := step.Config["params"].(map[string]any)
				if oldParams["input"] != input {
					return "", fmt.Errorf("the name of a saved replacement input cannot change in a draft")
				}
			default:
				return "", fmt.Errorf("select a blank step or an existing Replace from input step")
			}
			wf.Steps[i].Config = draft.Config
			if preview {
				wf.Steps[i].Enabled = true
			}
			return step.ID, domain.ValidateReplacements(wf)
		}
		return "", fmt.Errorf("replacement step not found")
	}
	id := uuid.NewString()
	position := 0
	for _, step := range wf.Steps {
		position = max(position, step.Position+1)
	}
	step := domain.WorkflowStep{ID: id, Type: domain.StepTypeTransform, Name: replaceFromInputName(draft), Enabled: true, Position: position, Config: draft.Config}
	if draft.InsertAt == nil {
		wf.Steps = append(wf.Steps, step)
	} else {
		index := min(max(*draft.InsertAt, 0), len(wf.Steps))
		wf.Steps = slices.Insert(wf.Steps, index, step)
		for i := range wf.Steps {
			wf.Steps[i].Position = i
		}
	}
	return id, domain.ValidateReplacements(wf)
}

func replaceFromInputName(draft replacementDraft) string {
	target, _ := draft.Config["column"].(string)
	return "Replace " + target + " from input"
}

// A removed replacement step's now-unreferenced contract must not be mistaken
// for a second primary input. Leave references shared by other steps alone.
func removeUnusedReplacementInput(wf *domain.Workflow, name string) {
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

func (s *Server) applyReplacement(ctx context.Context, input *domain.Dataset, spec domain.TransformSpec, cacheID string, meta map[string]string) (*domain.Dataset, error) {
	if spec.BoundReferenceID == "" {
		return nil, fmt.Errorf("replace_from_input: select a dataset for the named replacement input")
	}
	reference, err := s.dataset(spec.BoundReferenceID)
	if err != nil {
		return nil, fmt.Errorf("replace_from_input: the bound reference snapshot is unavailable")
	}
	query, changed, err := s.duckDB.ReplacementRelation(ctx, input, reference, spec)
	if err != nil {
		return nil, err
	}
	if meta == nil {
		meta = map[string]string{}
	}
	meta[replacementChangesMeta] = strconv.FormatInt(changed, 10)
	// Replacement only accepts text, so all timestamp columns pass through.
	kinds := duckdb.TransformTimestampKinds(input, reference, spec)
	return s.sqlDatasetWithTimestamps(ctx, input, query, cacheID, meta, kinds, nil)
}
