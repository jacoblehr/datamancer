package workflow

import (
	"slices"
	"strings"
	"testing"

	"datamancer/src/backend/domain"
)

func TestCompilePreviewCursor(t *testing.T) {
	step := func(id string, pos int, enabled bool) domain.WorkflowStep {
		return domain.WorkflowStep{ID: id, Position: pos, Enabled: enabled, Type: domain.StepTypeTransform,
			Config: domain.StepConfig{"op": "trim", "column": "name"}}
	}
	steps := []domain.WorkflowStep{step("c", 3, true), step("a", 1, true), step("b", 2, false), step("d", 3, true)}
	wf := &domain.Workflow{Steps: slices.Clone(steps)}
	for _, tc := range []struct {
		name            string
		before, through string
		want            []string
	}{
		{name: "no cursor"},
		{name: "before a step", before: "c", want: []string{"a"}},
		{name: "before a disabled step", before: "b", want: []string{"a"}},
		{name: "through a step", through: "c", want: []string{"a", "c"}},
		{name: "through a disabled step", through: "b", want: []string{"a"}},
		{name: "through end preserves order of ties", through: "end", want: []string{"a", "c", "d"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			plan, total, err := CompilePreview(wf, tc.before, tc.through)
			if err != nil {
				t.Fatal(err)
			}
			var ids []string
			for _, p := range plan {
				ids = append(ids, p.Step.ID)
			}
			if !slices.Equal(ids, tc.want) || total != 3 {
				t.Fatalf("plan %v, total %d; want %v, total 3", ids, total, tc.want)
			}
			for i, step := range wf.Steps {
				if step.ID != steps[i].ID {
					t.Fatal("preview reordered the saved workflow")
				}
			}
		})
	}
	if _, _, err := CompilePreview(wf, "missing", ""); err == nil {
		t.Error("unknown cursor accepted")
	}
	if _, _, err := CompilePreview(wf, "a", "c"); err == nil {
		t.Error("two cursors accepted")
	}
}

func TestCompilePreviewValidatesOnlySelectedSteps(t *testing.T) {
	wf := &domain.Workflow{
		Steps: []domain.WorkflowStep{
			{Type: domain.StepTypeTransform, Name: "First", Enabled: true,
				Config: domain.StepConfig{"op": "trim", "column": "name"}},
			{ID: "cursor", Position: 1, Type: domain.StepTypeTransform, Enabled: false},
			// Both draft steps have empty IDs. Selecting the first by position
			// must not also select a later draft with the same ID.
			{Position: 2, Type: domain.StepTypeTransform, Name: "Draft", Enabled: true},
			{ID: "later", Position: 3, Type: domain.StepTypeTransform, Enabled: true,
				Config: domain.StepConfig{"op": "join", "params": map[string]any{"input": "prices"}}},
		},
		InputContracts: []domain.InputContract{{ID: "main"}, {ID: "prices"}},
	}
	plan, total, err := CompilePreview(wf, "cursor", "")
	if err != nil {
		t.Fatal(err)
	}
	if total != 3 || len(plan) != 1 || plan[0].Step.Name != "First" {
		t.Fatalf("plan %+v, total %d; want only First, total 3", plan, total)
	}
	if _, _, err := CompilePreview(wf, "", "end"); err == nil || !strings.Contains(err.Error(), `step "Draft"`) {
		t.Fatalf("preview through end should reject the unconfigured draft, got %v", err)
	}
	if len(wf.InputContracts) != 2 {
		t.Fatal("preview removed saved input contracts")
	}
}
