// Package workflow defines the supported, deterministic saved-step execution
// model. Graph nodes remain experimental and must not be silently mixed into it.
package workflow

import (
	"encoding/json"
	"fmt"
	"slices"

	"datamancer/src/backend/domain"
)

type PlannedStep struct {
	Step domain.WorkflowStep
	Spec domain.TransformSpec
}

// Compile validates the entire supported plan before any transform is applied.
// Steps with equal positions keep their saved array order.
func Compile(wf *domain.Workflow) ([]PlannedStep, error) {
	return compile(wf, wf.OrderedSteps())
}

// CompilePreview validates and plans only the enabled steps up to the cursor.
// A cursor can point at a disabled step. Through "end" applies every enabled
// step; an empty cursor applies none. Total counts enabled steps in the full
// workflow, not just those in the preview.
func CompilePreview(wf *domain.Workflow, before, through string) ([]PlannedStep, int, error) {
	if before != "" && through != "" {
		return nil, 0, fmt.Errorf("set beforeStepId or throughStepId, not both")
	}
	steps := wf.OrderedSteps()
	stop := 0
	switch target := before + through; {
	case through == "end":
		stop = len(steps)
	case target != "":
		stop = slices.IndexFunc(steps, func(step domain.WorkflowStep) bool { return step.ID == target })
		if stop < 0 {
			return nil, 0, fmt.Errorf("step %q is not in this workflow", target)
		}
		if through != "" {
			stop++
		}
	}
	prefix := *wf
	prefix.Steps = nil
	total := 0
	for i, step := range steps {
		if !step.Enabled {
			continue
		}
		total++
		if i < stop {
			prefix.Steps = append(prefix.Steps, step)
		}
	}
	// Contracts belonging only to steps outside the prefix must not be
	// mistaken for extra primary inputs when validating the prefix.
	allRefs, prefixRefs := DeclaredReferenceInputs(wf), ReferencedInputs(&prefix)
	prefix.InputContracts = nil
	for _, contract := range wf.InputContracts {
		if !allRefs[contract.ID] || prefixRefs[contract.ID] {
			prefix.InputContracts = append(prefix.InputContracts, contract)
		}
	}
	plan, err := compile(&prefix, prefix.Steps)
	return plan, total, err
}

func compile(wf *domain.Workflow, steps []domain.WorkflowStep) ([]PlannedStep, error) {
	if err := domain.ValidateReplacements(wf); err != nil {
		return nil, err
	}
	refs := DeclaredReferenceInputs(wf)
	primaries := 0
	for _, contract := range wf.InputContracts {
		if !refs[contract.ID] {
			primaries++
		}
	}
	if primaries > 1 {
		return nil, fmt.Errorf("a workflow has one primary input; every other input must be used as a named reference")
	}
	var plan []PlannedStep
	ids := map[string]bool{}
	for _, step := range steps {
		if !step.Enabled {
			continue
		}
		if step.Position < 0 {
			return nil, fmt.Errorf("step %q has a negative position", step.Name)
		}
		if step.Type != domain.StepTypeTransform {
			return nil, fmt.Errorf("step %q has unsupported type %q; disable or remove it before running", step.Name, step.Type)
		}
		if step.ID != "" && ids[step.ID] {
			return nil, fmt.Errorf("duplicate enabled step ID %q", step.ID)
		}
		ids[step.ID] = true
		data, err := json.Marshal(step.Config)
		if err != nil {
			return nil, fmt.Errorf("step %q: %w", step.Name, err)
		}
		var spec domain.TransformSpec
		if err := json.Unmarshal(data, &spec); err != nil {
			return nil, fmt.Errorf("step %q: invalid transform configuration: %w", step.Name, err)
		}
		if err := spec.Op.Validate(); err != nil {
			return nil, fmt.Errorf("step %q: %w", step.Name, err)
		}
		if spec.Op == domain.OpJoin || spec.Op == domain.OpUnion || spec.Op == domain.OpCompare {
			dataset, _ := spec.Params["dataset"].(string)
			input, _ := spec.Params["input"].(string)
			// params.input (a run input) takes precedence in runs; params.dataset
			// is the fixed dataset, also used for interactive previews.
			if dataset == "" && input == "" {
				return nil, fmt.Errorf("step %q: set params.dataset (a fixed dataset) or params.input (a run input)", step.Name)
			}
		}
		if spec.Op == domain.OpCompare {
			if _, err := domain.ParseCompareSpec(spec.Params); err != nil {
				return nil, fmt.Errorf("step %q: %w", step.Name, err)
			}
		}
		plan = append(plan, PlannedStep{Step: step, Spec: spec})
	}
	return plan, nil
}

// ReferencedInputs returns the named references required for execution.
func ReferencedInputs(wf *domain.Workflow) map[string]bool {
	return referenceInputs(wf, false)
}

// DeclaredReferenceInputs also classifies disabled replacement references, so
// toggling a replacement step off doesn't turn its contract into a primary input.
func DeclaredReferenceInputs(wf *domain.Workflow) map[string]bool {
	return referenceInputs(wf, true)
}

func referenceInputs(wf *domain.Workflow, includeDisabledReplacements bool) map[string]bool {
	refs := map[string]bool{}
	for _, step := range wf.Steps {
		op, _ := step.Config["op"].(string)
		replacement := op == string(domain.OpReplaceFromInput)
		if step.Type != domain.StepTypeTransform || (!step.Enabled && !(includeDisabledReplacements && replacement)) {
			continue
		}
		if op != string(domain.OpJoin) && op != string(domain.OpUnion) && op != string(domain.OpCompare) && !replacement {
			continue
		}
		if params, ok := step.Config["params"].(map[string]any); ok {
			if input, _ := params["input"].(string); input != "" {
				refs[input] = true
			}
		}
	}
	return refs
}
