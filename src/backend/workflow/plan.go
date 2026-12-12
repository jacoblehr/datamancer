// Package workflow defines the supported, deterministic saved-step execution
// model. Graph nodes remain experimental and must not be silently mixed into it.
package workflow

import (
	"encoding/json"
	"fmt"
	"sort"

	"refinery/src/backend/domain"
	"refinery/src/backend/transform"
)

type PlannedStep struct {
	Step domain.WorkflowStep
	Spec domain.TransformSpec
}

// Compile validates the entire supported plan before any transform is applied.
// Steps with equal positions keep their saved array order.
func Compile(wf *domain.Workflow) ([]PlannedStep, error) {
	if err := domain.ValidateCorrections(wf); err != nil {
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
	steps := append([]domain.WorkflowStep(nil), wf.Steps...)
	sort.SliceStable(steps, func(i, j int) bool { return steps[i].Position < steps[j].Position })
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
		if err := transform.ValidateOperation(spec.Op); err != nil {
			return nil, fmt.Errorf("step %q: %w", step.Name, err)
		}
		if spec.Op == domain.OpJoin || spec.Op == domain.OpUnion {
			dataset, _ := spec.Params["dataset"].(string)
			input, _ := spec.Params["input"].(string)
			// params.input (a run input) takes precedence in runs; params.dataset
			// is the fixed dataset, also used for interactive previews.
			if dataset == "" && input == "" {
				return nil, fmt.Errorf("step %q: set params.dataset (a fixed dataset) or params.input (a run input)", step.Name)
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

// DeclaredReferenceInputs also classifies disabled correction references, so
// toggling a correction off doesn't turn its contract into a primary input.
func DeclaredReferenceInputs(wf *domain.Workflow) map[string]bool {
	return referenceInputs(wf, true)
}

func referenceInputs(wf *domain.Workflow, includeDisabledCorrections bool) map[string]bool {
	refs := map[string]bool{}
	for _, step := range wf.Steps {
		op, _ := step.Config["op"].(string)
		correction := op == string(domain.OpApplyCorrections)
		if step.Type != domain.StepTypeTransform || (!step.Enabled && !(includeDisabledCorrections && correction)) {
			continue
		}
		if op != string(domain.OpJoin) && op != string(domain.OpUnion) && !correction {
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
