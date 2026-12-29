package server

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"time"

	"datamancer/src/backend/binding"
	"datamancer/src/backend/domain"
	"datamancer/src/backend/duckdb"
	"datamancer/src/backend/workflow"
)

// producedByPreview tags datasets materialized for interactive step previews.
// Garbage collection deletes them once they are older than previewKeepAge and
// no run references them; a later request simply recomputes them.
const (
	producedByPreview = "preview"
	previewKeepAge    = time.Hour
)

// MaterializeResult is the data a workflow produces at a step cursor.
type MaterializeResult struct {
	Dataset domain.Dataset `json:"dataset"`
	// Applied is how many enabled steps were applied; Total is how many
	// enabled steps the workflow has.
	Applied int `json:"applied"`
	Total   int `json:"total"`
	// Bound reports whether the input was mapped through the workflow's input
	// contract (column renames and aliases) before the steps ran.
	Bound                  bool                   `json:"bound"`
	ReplacementRowsChanged *int64                 `json:"replacementRowsChanged,omitempty"`
	CompareSummary         *domain.CompareSummary `json:"compareSummary,omitempty"`
	// FailedCheck names the first rule the data shown does not pass.
	FailedCheck *FailedCheck `json:"failedCheck,omitempty"`
}

// FailedCheck is an assert step that fails on the data at its position.
type FailedCheck struct {
	StepID   string `json:"stepId"`
	StepName string `json:"stepName"`
}

// handleMaterialize returns the dataset a workflow produces from an input at
// a step cursor: the input to (beforeStepId) or the output of (throughStepId)
// a step. Neither gives the input itself; "end" for throughStepId gives the
// output of every enabled step. Results reuse the step cache.
func (s *Server) handleMaterialize(w http.ResponseWriter, r *http.Request) {
	wf, err := s.store.GetWorkflow(r.PathValue("id"))
	if err != nil {
		s.writeErr(w, err)
		return
	}
	var req struct {
		DatasetID        string            `json:"datasetId"`
		References       map[string]string `json:"references,omitempty"`
		BeforeStepID     string            `json:"beforeStepId,omitempty"`
		ThroughStepID    string            `json:"throughStepId,omitempty"`
		ToggleStepID     string            `json:"toggleStepId,omitempty"`
		DraftReplacement *replacementDraft `json:"draftReplacement,omitempty"`
	}
	if err := readBody(w, r, &req); err != nil || req.DatasetID == "" {
		writeError(w, http.StatusBadRequest, "datasetId is required")
		return
	}
	if req.BeforeStepID != "" && req.ThroughStepID != "" {
		writeError(w, http.StatusBadRequest, "set beforeStepId or throughStepId, not both")
		return
	}
	if req.ToggleStepID != "" {
		i := slices.IndexFunc(wf.Steps, func(step domain.WorkflowStep) bool { return step.ID == req.ToggleStepID })
		if i < 0 {
			writeError(w, http.StatusBadRequest, "step is not in this workflow")
			return
		}
		// Operate on the loaded copy; previewing never changes the saved recipe.
		wf.Steps[i].Enabled = !wf.Steps[i].Enabled
	}
	if req.DraftReplacement != nil {
		if req.ToggleStepID != "" || req.BeforeStepID != "" || req.ThroughStepID != "" {
			writeError(w, http.StatusBadRequest, "a draft replacement sets its own preview cursor")
			return
		}
		req.ThroughStepID, err = applyReplacementDraft(wf, *req.DraftReplacement, true)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	s.snapshotWork.RLock()
	defer s.snapshotWork.RUnlock()
	ctx, cancel := context.WithTimeout(r.Context(), operationTimeout)
	defer cancel()
	result, err := s.materialize(ctx, wf, req.DatasetID, req.References, req.BeforeStepID, req.ThroughStepID)
	if err != nil {
		s.writeInputErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) materialize(ctx context.Context, wf *domain.Workflow, datasetID string, references map[string]string, before, through string) (*MaterializeResult, error) {
	plan, total, err := workflow.CompilePreview(wf, before, through)
	if err != nil {
		return nil, err
	}

	input, err := s.dataset(datasetID)
	if err != nil {
		return nil, err
	}
	current, bound, err := s.previewBind(ctx, wf, input, primaryInputKey(wf))
	if err != nil {
		return nil, err
	}
	refs, err := s.previewReferences(ctx, wf, plan, bound, references)
	if err != nil {
		return nil, err
	}

	result := &MaterializeResult{Total: total, Bound: bound}
	for _, planned := range plan {
		spec := planned.Spec
		if name, _ := spec.Params["input"].(string); name != "" {
			if _, ok := refs[name]; !ok {
				if fixed, _ := spec.Params["dataset"].(string); fixed == "" {
					return nil, fmt.Errorf("step %q needs reference input %q: select a dataset for it first", planned.Step.Name, name)
				}
				// Fall back to the step's fixed preview dataset.
				params := make(map[string]any, len(spec.Params))
				maps.Copy(params, spec.Params)
				delete(params, "input")
				spec.Params = params
			}
		}
		spec, err = resolveInputs(spec, refs)
		if err != nil {
			return nil, fmt.Errorf("step %q: %w", planned.Step.Name, err)
		}
		next, err := s.applyDatasetTransform(ctx, current, spec, wf.ProjectID, producedByPreview)
		var check *duckdb.CheckError
		// A rule leaves data unchanged, so a preview can show what passes
		// through a failing one and say so. Runs still stop there.
		if spec.Op == domain.OpAssert && errors.As(err, &check) {
			if result.FailedCheck == nil {
				result.FailedCheck = &FailedCheck{StepID: planned.Step.ID, StepName: planned.Step.Name}
			}
			result.Applied++
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("step %q: %w", planned.Step.Name, err)
		}
		current = next
		if planned.Spec.Op == domain.OpCompare {
			if result.CompareSummary, err = compareSummary(planned.Step.ID, next); err != nil {
				return nil, err
			}
		}
		result.Applied++
	}
	result.Dataset = *current
	if changed, err := strconv.ParseInt(current.Meta[replacementChangesMeta], 10, 64); err == nil && result.Applied > 0 {
		result.ReplacementRowsChanged = &changed
	}
	return result, nil
}

// previewReferences binds each selected reference dataset to its contract. A
// reference that a replace_from_input step reads must bind cleanly, as must
// the primary input when it has a contract.
func (s *Server) previewReferences(ctx context.Context, wf *domain.Workflow, plan []workflow.PlannedStep, primaryBound bool, references map[string]string) (map[string]*domain.Dataset, error) {
	replacementRefs := map[string]bool{}
	for _, step := range plan {
		if step.Spec.Op == domain.OpReplaceFromInput {
			name, _ := step.Spec.Params["input"].(string)
			replacementRefs[name] = true
		}
	}
	if len(replacementRefs) > 0 && !primaryBound && hasInputContract(wf, primaryInputKey(wf)) {
		return nil, fmt.Errorf("replace_from_input: review the primary input schema before previewing")
	}
	refs := map[string]*domain.Dataset{}
	for key, id := range references {
		if id == "" {
			continue
		}
		ref, err := s.dataset(id)
		if err != nil {
			return nil, fmt.Errorf("reference input %q: %w", key, err)
		}
		var refBound bool
		if refs[key], refBound, err = s.previewBind(ctx, wf, ref, key); err != nil {
			return nil, fmt.Errorf("reference input %q: %w", key, err)
		}
		if replacementRefs[key] && !refBound {
			return nil, fmt.Errorf("replace_from_input: reference input %q does not match its contract; review the selected dataset", key)
		}
	}
	return refs, nil
}

// previewBind maps an input through its contract when the workflow has one
// and every column matches without review; otherwise the raw input is used,
// so previews work before the first run captures a contract.
func (s *Server) previewBind(ctx context.Context, wf *domain.Workflow, raw *domain.Dataset, key string) (*domain.Dataset, bool, error) {
	var contract *domain.InputContract
	for i := range wf.InputContracts {
		if wf.InputContracts[i].ID == key {
			contract = &wf.InputContracts[i]
		}
	}
	if contract == nil || raw.SnapshotPath == "" {
		return raw, false, nil
	}
	var uses binding.Uses
	if !workflow.ReferencedInputs(wf)[key] {
		uses = s.primaryColumnUses(wf, nil)
	}
	resolved := binding.MatchUses(*contract, raw, uses)
	if resolved.Status != domain.BindingStatusReady {
		return raw, false, nil
	}
	bound, err := s.boundSnapshot(ctx, raw, wf.ProjectID, *contract, resolved, map[string]string{producedByMeta: producedByPreview})
	return bound, err == nil, err
}
