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
// Equal positions retain saved array order for compatibility with old recipes.
func Compile(wf *domain.Workflow) ([]PlannedStep, error) {
	if len(wf.InputContracts) > 1 {
		return nil, fmt.Errorf("multiple input contracts are not supported; use one input contract")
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
		plan = append(plan, PlannedStep{Step: step, Spec: spec})
	}
	return plan, nil
}
