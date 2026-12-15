package recipe

import (
	"slices"
	"strings"
	"testing"

	"refinery/src/backend/domain"
)

func TestRecipeRoundTripKeepsContractAndStepOrder(t *testing.T) {
	wf := &domain.Workflow{Name: "Clean", InputContracts: []domain.InputContract{{ID: "main", Name: "customers", Required: true,
		Schema: []domain.ColumnContract{{Name: "email", Type: domain.ColumnTypeString, Required: true, Aliases: []string{"mail"}, Drift: domain.DriftStats}}}},
		Steps: []domain.WorkflowStep{
			{ID: "second", Type: domain.StepTypeTransform, Enabled: true, Position: 1, Config: domain.StepConfig{"op": "lowercase", "column": "email"}},
			{ID: "first", Type: domain.StepTypeTransform, Enabled: false, Position: 0, Config: domain.StepConfig{"op": "filter_rows", "params": map[string]any{"expression": `email != ""`}}},
			{ID: "third", Type: domain.StepTypeTransform, Enabled: true, Position: 1, Config: domain.StepConfig{"op": "trim", "column": "email"}},
		}}
	text, err := Marshal(wf)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "version: workflow.v1") || strings.Index(text, "id: first") > strings.Index(text, "id: second") {
		t.Fatalf("recipe:\n%s", text)
	}
	got, err := Unmarshal(text)
	if err != nil {
		t.Fatal(err)
	}
	c := got.InputContracts[0]
	if c.Name != "customers" || len(c.Schema) != 1 || c.Schema[0].Aliases[0] != "mail" || !c.Schema[0].Required || c.Schema[0].Type != domain.ColumnTypeString || c.Schema[0].Drift != domain.DriftStats {
		t.Fatalf("contract: %+v", c)
	}
	ids := make([]string, 0, len(got.Steps))
	for _, step := range got.Steps {
		ids = append(ids, step.ID)
	}
	if !slices.Equal(ids, []string{"first", "second", "third"}) {
		t.Fatalf("round trip did not preserve execution order (including ties): %v", ids)
	}
	if got.Steps[0].Enabled || got.Steps[0].Position != 0 || got.Steps[1].Config["column"] != "email" {
		t.Fatalf("step settings changed: %+v", got.Steps)
	}
	if params, ok := got.Steps[0].Config["params"].(map[string]any); !ok || params["expression"] != `email != ""` {
		t.Fatalf("nested params: %#v", got.Steps[0].Config["params"])
	}
	if _, err := Unmarshal("version: workflow.v2\nname: old\n"); err == nil {
		t.Fatal("unsupported version accepted")
	}
}

// A written recipe says only what matters: no step type (every step is a
// transform), no retired params.lang, and no column already in columns.
// Reading it back restores the type.
func TestRecipeOmitsFieldsThatSayNothing(t *testing.T) {
	wf := &domain.Workflow{Name: "Tidy", Steps: []domain.WorkflowStep{
		{ID: "trim", Type: domain.StepTypeTransform, Enabled: true, Position: 0,
			Config: domain.StepConfig{"op": "trim", "column": "a", "columns": []any{"a", "b"}}},
		{ID: "keep", Type: domain.StepTypeTransform, Enabled: true, Position: 1,
			Config: domain.StepConfig{"op": "filter_rows", "params": map[string]any{"lang": "sql", "expression": "a <> ''"}}},
	}}
	text, err := Marshal(wf)
	if err != nil {
		t.Fatal(err)
	}
	for _, unwanted := range []string{"type:", "lang:", "column: a"} {
		if strings.Contains(text, unwanted) {
			t.Errorf("recipe still writes %q:\n%s", unwanted, text)
		}
	}
	back, err := Unmarshal(text)
	if err != nil {
		t.Fatal(err)
	}
	if back.Steps[0].Type != domain.StepTypeTransform || back.Steps[1].Config["params"].(map[string]any)["expression"] != "a <> ''" {
		t.Fatalf("round trip lost a step: %+v", back.Steps)
	}
	if _, err := Unmarshal("version: workflow.v1\nname: x\nsteps:\n  - {id: s, op: trim, column: a, params: {lang: sql}}\n"); err != nil {
		t.Fatal(err)
	}
}
