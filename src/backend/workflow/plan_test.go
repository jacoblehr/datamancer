package workflow

import (
	"strings"
	"testing"

	"datamancer/src/backend/domain"
	"datamancer/src/backend/reference"
)

func TestCompileIsDeterministicAndPreservesAllSpecFields(t *testing.T) {
	wf := &domain.Workflow{Steps: []domain.WorkflowStep{
		{ID: "second", Position: 2, Type: domain.StepTypeTransform, Enabled: true,
			Config: domain.StepConfig{"op": "uppercase", "columns": []string{"name", "email"}, "outputColumn": "copied"}},
		{ID: "first", Position: 1, Type: domain.StepTypeTransform, Enabled: true,
			Config: domain.StepConfig{"op": "trim", "column": "name"}},
		{ID: "disabled", Type: domain.StepType("script"), Enabled: false},
	}}
	plan, err := Compile(wf)
	if err != nil || len(plan) != 2 || plan[0].Step.ID != "first" || plan[1].Spec.OutputColumn != "copied" || len(plan[1].Spec.Columns) != 2 {
		t.Fatalf("plan: %+v, %v", plan, err)
	}
	if wf.Steps[0].ID != "second" {
		t.Fatal("compilation mutated saved array order")
	}
}

func TestCompileRejectsUnsupportedEnabledStepsBeforeExecution(t *testing.T) {
	for _, kind := range []domain.StepType{"import", "script", "export", "analysis", "visual", "unknown"} {
		t.Run(string(kind), func(t *testing.T) {
			if _, err := Compile(&domain.Workflow{Steps: []domain.WorkflowStep{{Type: kind, Name: "unsupported", Enabled: true}}}); err == nil {
				t.Fatal("unsupported step was silently skipped")
			}
		})
	}
}

func TestUnknownOperationFailsEvenWithNoRows(t *testing.T) {
	ds := &domain.RowSet{Columns: []domain.Column{{Name: "name"}}}
	spec := domain.TransformSpec{Column: "name", Op: "not-real"}
	if _, err := reference.Apply(ds, spec); err == nil {
		t.Fatal("unknown transform succeeded on empty data")
	}
	wf := &domain.Workflow{Steps: []domain.WorkflowStep{{Type: domain.StepTypeTransform, Enabled: true, Config: domain.StepConfig{"column": "name", "op": "not-real"}}}}
	if _, err := Compile(wf); err == nil {
		t.Fatal("unknown transform compiled")
	}
}

func TestJoinStepsNeedADatasetOrInput(t *testing.T) {
	step := func(params map[string]any) *domain.Workflow {
		return &domain.Workflow{Steps: []domain.WorkflowStep{{Type: domain.StepTypeTransform, Enabled: true, Name: "j",
			Config: domain.StepConfig{"op": "join", "params": params}}}}
	}
	if _, err := Compile(step(map[string]any{"on": "k"})); err == nil {
		t.Fatal("join without dataset or input compiled")
	}
	for _, params := range []map[string]any{{"dataset": "d", "on": "k"}, {"input": "prices", "on": "k"}, {"dataset": "d", "input": "prices", "on": "k"}} {
		if _, err := Compile(step(params)); err != nil {
			t.Fatalf("%v: %v", params, err)
		}
	}
	wf := step(map[string]any{"input": "prices", "on": "k"})
	wf.InputContracts = []domain.InputContract{{ID: "main"}, {ID: "prices"}}
	if _, err := Compile(wf); err != nil {
		t.Fatalf("primary plus reference input: %v", err)
	}
	wf.InputContracts = append(wf.InputContracts, domain.InputContract{ID: "stray"})
	if _, err := Compile(wf); err == nil {
		t.Fatal("two primary inputs compiled")
	}
	if refs := ReferencedInputs(wf); !refs["prices"] || len(refs) != 1 {
		t.Fatalf("referenced inputs: %v", refs)
	}
}

func TestCompileRejectsStepsTheEngineWouldRefuse(t *testing.T) {
	wf := func(config domain.StepConfig) *domain.Workflow {
		return &domain.Workflow{Steps: []domain.WorkflowStep{
			{ID: "trim", Name: "trim", Type: domain.StepTypeTransform, Enabled: true, Position: 0, Config: domain.StepConfig{"op": "trim", "column": "a"}},
			{ID: "s", Name: "later", Type: domain.StepTypeTransform, Enabled: true, Position: 1, Config: config},
		}}
	}
	if _, err := Compile(wf(domain.StepConfig{"op": "filter_rows", "params": map[string]any{"expression": "a > 1", "mode": "drop"}})); err == nil || !strings.Contains(err.Error(), `step "later"`) {
		t.Fatalf("invalid later step compiled: %v", err)
	}
	// A step saved before it is configured is a no-op, not an error.
	if _, err := Compile(wf(domain.StepConfig{"op": "sort_rows"})); err != nil {
		t.Fatalf("blank sort step: %v", err)
	}
}
