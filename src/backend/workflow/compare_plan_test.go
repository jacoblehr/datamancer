package workflow

import (
	"datamancer/src/backend/domain"
	"testing"
)

func TestComparePlanUsesOneDeclaredReference(t *testing.T) {
	wf := &domain.Workflow{InputContracts: []domain.InputContract{{ID: "main"}, {ID: "reference"}}, Steps: []domain.WorkflowStep{{ID: "compare", Type: domain.StepTypeTransform, Enabled: true, Config: domain.StepConfig{"op": "compare", "params": map[string]any{"input": "reference", "keys": []any{map[string]any{"expected": "id", "actual": "external_id"}}}}}}}
	plan, err := Compile(wf)
	if err != nil || len(plan) != 1 {
		t.Fatalf("compile: %v", err)
	}
	refs := ReferencedInputs(wf)
	if !refs["reference"] || len(refs) != 1 {
		t.Fatalf("references: %v", refs)
	}
}
