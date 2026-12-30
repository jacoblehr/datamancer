package workflow

import (
	"maps"
	"slices"
	"testing"

	"datamancer/src/backend/domain"
)

func TestSameColumns(t *testing.T) {
	input := []domain.Column{{Name: "code"}, {Name: "other"}, {Name: "third"}}
	step := func(op string, fields map[string]any) domain.WorkflowStep {
		config := map[string]any{"op": op}
		maps.Copy(config, fields)
		return domain.WorkflowStep{Type: domain.StepTypeTransform, Enabled: true, Config: config}
	}
	params := func(p map[string]any) map[string]any { return map[string]any{"params": p} }
	rename := func(mapping map[string]any) domain.WorkflowStep {
		return step("rename_columns", params(map[string]any{"mapping": mapping}))
	}
	drop := step("select_columns", params(map[string]any{"mode": "drop", "columns": []any{"code"}}))
	for name, test := range map[string]struct {
		steps []domain.WorkflowStep
		want  []string
	}{
		"in place":            {[]domain.WorkflowStep{step("trim", map[string]any{"column": "code"}), step("dedup_rows", nil)}, []string{"code", "other", "third"}},
		"swap":                {[]domain.WorkflowStep{rename(map[string]any{"code": "other", "other": "code"})}, []string{"third"}},
		"rename there, back":  {[]domain.WorkflowStep{rename(map[string]any{"code": "tmp"}), rename(map[string]any{"tmp": "code"})}, []string{"other", "third"}},
		"renamed over":        {[]domain.WorkflowStep{drop, rename(map[string]any{"other": "Code"})}, []string{"third"}},
		"dropped, rederived":  {[]domain.WorkflowStep{drop, step("derived", map[string]any{"outputColumn": "code"})}, []string{"other", "third"}},
		"derived over":        {[]domain.WorkflowStep{step("derived", map[string]any{"outputColumn": "code"})}, []string{"other", "third"}},
		"written from other":  {[]domain.WorkflowStep{step("trim", map[string]any{"column": "other", "outputColumn": "code"})}, []string{"other", "third"}},
		"output is itself":    {[]domain.WorkflowStep{step("trim", map[string]any{"column": "code", "outputColumn": "code"})}, []string{"code", "other", "third"}},
		"keep":                {[]domain.WorkflowStep{step("select_columns", params(map[string]any{"columns": []any{"other"}}))}, []string{"other"}},
		"replaced from input": {[]domain.WorkflowStep{step("replace_from_input", map[string]any{"column": "code", "params": map[string]any{"input": "ref", "key": "other", "value": "v"}})}, []string{"other", "third"}},
		"aggregate":           {[]domain.WorkflowStep{step("aggregate", nil)}, []string{}},
		"sql":                 {[]domain.WorkflowStep{step("sql", nil)}, []string{}},
	} {
		got := slices.Sorted(maps.Keys(SameColumns(&domain.Workflow{Steps: test.steps}, input)))
		if !slices.Equal(got, test.want) {
			t.Errorf("%s: %v, want %v", name, got, test.want)
		}
	}
}
