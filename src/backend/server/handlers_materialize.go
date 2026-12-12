package server

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"time"

	"refinery/src/backend/binding"
	"refinery/src/backend/domain"
	"refinery/src/backend/duckdb"
	"refinery/src/backend/workflow"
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
	Bound                 bool   `json:"bound"`
	CorrectionRowsChanged *int64 `json:"correctionRowsChanged,omitempty"`
}

// handleMaterialize returns the dataset a workflow produces from an input at
// a step cursor: the input to (beforeStepId) or the output of (throughStepId)
// a step. Neither gives the input itself; "end" for throughStepId gives the
// output of every enabled step. Results reuse the step cache.
func (s *Server) handleMaterialize(w http.ResponseWriter, r *http.Request) {
	wf, err := s.store.GetWorkflow(r.PathValue("id"))
	if err != nil {
		s.writeLookupError(w, err)
		return
	}
	var req struct {
		DatasetID       string            `json:"datasetId"`
		References      map[string]string `json:"references,omitempty"`
		BeforeStepID    string            `json:"beforeStepId,omitempty"`
		ThroughStepID   string            `json:"throughStepId,omitempty"`
		ToggleStepID    string            `json:"toggleStepId,omitempty"`
		DraftCorrection *correctionDraft  `json:"draftCorrection,omitempty"`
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
	if req.DraftCorrection != nil {
		if req.ToggleStepID != "" || req.BeforeStepID != "" || req.ThroughStepID != "" {
			writeError(w, http.StatusBadRequest, "a draft correction sets its own preview cursor")
			return
		}
		req.ThroughStepID, err = applyCorrectionDraft(wf, *req.DraftCorrection, true)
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
		s.stepError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

// previewPrefix selects the part of a workflow a preview applies: steps before
// `before`, or through `through` ("end" means all of them). It returns the
// prefix workflow to compile, the enabled steps to apply and the number of
// enabled steps in the whole workflow.
func previewPrefix(wf *domain.Workflow, before, through string) (applied *domain.Workflow, included map[string]bool, total int, err error) {
	steps := append([]domain.WorkflowStep(nil), wf.Steps...)
	sort.SliceStable(steps, func(i, j int) bool { return steps[i].Position < steps[j].Position })
	// steps[:stop] are applied. The cursor may sit on a disabled or
	// not-yet-configured step, so it is found among all steps; only enabled
	// steps are compiled and applied.
	stop := 0
	switch target := before + through; {
	case through == "end":
		stop = len(steps)
	case target != "":
		stop = slices.IndexFunc(steps, func(step domain.WorkflowStep) bool { return step.ID == target })
		if stop < 0 {
			return nil, nil, 0, fmt.Errorf("step %q is not in this workflow", target)
		}
		if through != "" {
			stop++
		}
	}
	included = map[string]bool{}
	for _, step := range steps[:stop] {
		if step.Enabled {
			included[step.ID] = true
		}
	}
	// Compile only what is applied: a new, still unconfigured step at or after
	// the cursor must not stop the user from seeing the data before it.
	prefix := *wf
	prefix.Steps = nil
	for _, step := range wf.Steps {
		if step.Enabled {
			total++
		}
		if included[step.ID] {
			prefix.Steps = append(prefix.Steps, step)
		}
	}
	// Reference inputs used only by later steps are not inputs of this prefix.
	allRefs, prefixRefs := workflow.DeclaredReferenceInputs(wf), workflow.ReferencedInputs(&prefix)
	prefix.InputContracts = nil
	for _, contract := range wf.InputContracts {
		if !allRefs[contract.ID] || prefixRefs[contract.ID] {
			prefix.InputContracts = append(prefix.InputContracts, contract)
		}
	}
	return &prefix, included, total, nil
}

func (s *Server) materialize(ctx context.Context, wf *domain.Workflow, datasetID string, references map[string]string, before, through string) (*MaterializeResult, error) {
	started := time.Now()
	applied, included, total, err := previewPrefix(wf, before, through)
	if err != nil {
		return nil, err
	}
	plan, err := workflow.Compile(applied)
	if err != nil {
		return nil, err
	}

	input, err := s.bindingDataset(ctx, datasetID)
	if err != nil {
		return nil, err
	}
	current, bound, err := s.previewBind(ctx, wf, input, primaryInputKey(wf), started)
	if err != nil {
		return nil, err
	}
	refs, err := s.previewReferences(ctx, wf, plan, bound, references, started)
	if err != nil {
		return nil, err
	}

	result := &MaterializeResult{Total: total, Bound: bound}
	for _, planned := range plan {
		if !included[planned.Step.ID] {
			continue
		}
		spec := planned.Spec
		if name, _ := spec.Params["input"].(string); name != "" {
			if _, ok := refs[name]; !ok {
				if fixed, _ := spec.Params["dataset"].(string); fixed == "" {
					return nil, fmt.Errorf("step %q needs reference input %q: select a dataset for it first", planned.Step.Name, name)
				}
				// Fall back to the step's fixed preview dataset.
				params := make(map[string]any, len(spec.Params))
				for k, v := range spec.Params {
					params[k] = v
				}
				delete(params, "input")
				spec.Params = params
			}
		}
		spec, err = resolveInputs(spec, refs)
		if err != nil {
			return nil, fmt.Errorf("step %q: %w", planned.Step.Name, err)
		}
		next, err := s.applyDatasetTransform(ctx, current, spec)
		if err != nil {
			return nil, fmt.Errorf("step %q: %w", planned.Step.Name, err)
		}
		next.ProjectID = wf.ProjectID
		if err := s.tagPreview(next, started); err != nil {
			return nil, err
		}
		current = next
		result.Applied++
	}
	result.Dataset = datasetSummary(current)
	if changed, err := strconv.ParseInt(current.Meta[correctionChangesMeta], 10, 64); err == nil && result.Applied > 0 {
		result.CorrectionRowsChanged = &changed
	}
	return result, nil
}

// previewReferences binds each selected reference dataset to its contract. A
// reference that an apply_corrections step reads must bind cleanly, as must
// the primary input when it has a contract.
func (s *Server) previewReferences(ctx context.Context, wf *domain.Workflow, plan []workflow.PlannedStep, primaryBound bool, references map[string]string, started time.Time) (map[string]*domain.Dataset, error) {
	correctionRefs := map[string]bool{}
	for _, step := range plan {
		if step.Spec.Op == domain.OpApplyCorrections {
			name, _ := step.Spec.Params["input"].(string)
			correctionRefs[name] = true
		}
	}
	if len(correctionRefs) > 0 && !primaryBound && hasInputContract(wf, primaryInputKey(wf)) {
		return nil, fmt.Errorf("apply_corrections: review the primary input schema before previewing")
	}
	refs := map[string]*domain.Dataset{}
	for key, id := range references {
		if id == "" {
			continue
		}
		ref, err := s.bindingDataset(ctx, id)
		if err != nil {
			return nil, fmt.Errorf("reference input %q: %w", key, err)
		}
		var refBound bool
		if refs[key], refBound, err = s.previewBind(ctx, wf, ref, key, started); err != nil {
			return nil, fmt.Errorf("reference input %q: %w", key, err)
		}
		if correctionRefs[key] && !refBound {
			return nil, fmt.Errorf("apply_corrections: reference input %q does not match its contract; review the selected dataset", key)
		}
	}
	return refs, nil
}

// previewBind maps an input through its contract when the workflow has one
// and every column matches without review; otherwise the raw input is used,
// so previews work before the first run captures a contract.
func (s *Server) previewBind(ctx context.Context, wf *domain.Workflow, raw *domain.Dataset, key string, started time.Time) (*domain.Dataset, bool, error) {
	var contract *domain.InputContract
	for i := range wf.InputContracts {
		if wf.InputContracts[i].ID == key {
			contract = &wf.InputContracts[i]
		}
	}
	if contract == nil || raw.SnapshotPath == "" {
		return raw, false, nil
	}
	resolved := binding.Match(*contract, raw)
	if resolved.Status != domain.BindingStatusReady {
		return raw, false, nil
	}
	source := *raw
	source.ProjectID = wf.ProjectID
	cacheID := cacheKey("bind", &source, struct {
		Contract domain.InputContract
		Mappings []domain.ColumnMapping
	}{*contract, resolved.ColumnMappings})
	if cached := s.cachedStep(ctx, cacheID); cached != nil {
		return cached, true, nil
	}
	bound, err := s.sqlDataset(ctx, &source, duckdb.BindingSQL(raw.SnapshotPath, raw.Columns, *contract, resolved))
	if err != nil {
		return nil, false, err
	}
	if err := s.tagPreview(bound, started); err != nil {
		return nil, false, err
	}
	return bound, true, s.recordStepCache(bound, cacheID)
}

// tagPreview marks a dataset created by this preview request so garbage
// collection can reclaim it; cached results from earlier work keep their tag.
func (s *Server) tagPreview(ds *domain.Dataset, started time.Time) error {
	if ds.Meta[producedByMeta] != "" || ds.CreatedAt.Before(started) {
		return nil
	}
	if ds.Meta == nil {
		ds.Meta = map[string]string{}
	}
	ds.Meta[producedByMeta] = producedByPreview
	if err := s.persistDataset(ds); err != nil {
		return err
	}
	s.cacheDataset(ds)
	return nil
}
