package workflow

import (
	"slices"
	"testing"

	"datamancer/src/backend/domain"
)

// Every way a step can read "notes" must count as a use, and anything the
// analysis cannot see into must use every column.
func TestPrimaryColumnUses(t *testing.T) {
	with := func(columns ...string) func(domain.TransformSpec) ([]string, bool) {
		return func(domain.TransformSpec) ([]string, bool) { return columns, true }
	}
	unknown := func(domain.TransformSpec) ([]string, bool) { return nil, false }
	params := func(op string, p map[string]any) domain.StepConfig {
		return domain.StepConfig{"op": op, "params": p}
	}
	keys := []any{map[string]any{"expected": "id", "actual": "id"}}
	fields := []any{map[string]any{"expected": "amount", "actual": "amount"}}
	for name, tc := range map[string]struct {
		config    domain.StepConfig
		reference func(domain.TransformSpec) ([]string, bool)
		used      bool
	}{
		"other column":           {config: domain.StepConfig{"op": "trim", "column": "id"}},
		"column in any case":     {config: domain.StepConfig{"op": "trim", "column": "NOTES"}, used: true},
		"column list":            {config: domain.StepConfig{"op": "trim", "columns": []any{"id", "notes"}}, used: true},
		"output column":          {config: domain.StepConfig{"op": "uppercase", "column": "id", "outputColumn": "notes"}, used: true},
		"filter":                 {config: params("filter_rows", map[string]any{"expression": "length(notes) > 0"}), used: true},
		"filter elsewhere":       {config: params("filter_rows", map[string]any{"expression": "id <> 'notes'"})},
		"filter unreadable":      {config: params("filter_rows", map[string]any{"expression": "id ="}), used: true},
		"derived":                {config: domain.StepConfig{"op": "derived", "outputColumn": "x", "params": map[string]any{"expression": `upper("notes")`}}, used: true},
		"sort":                   {config: params("sort_rows", map[string]any{"column": "notes"}), used: true},
		"dedup keys":             {config: params("dedup_rows", map[string]any{"columns": []any{"id"}})},
		"dedup whole rows":       {config: domain.StepConfig{"op": "dedup_rows"}, used: true},
		"drop":                   {config: params("select_columns", map[string]any{"mode": "drop", "columns": []any{"notes"}}), used: true},
		"keep others":            {config: params("select_columns", map[string]any{"columns": []any{"id"}})},
		"rename":                 {config: params("rename_columns", map[string]any{"mapping": map[string]any{"notes": "memo"}}), used: true},
		"unique rule":            {config: params("assert", map[string]any{"check": "unique", "columns": []any{"notes"}}), used: true},
		"nonblank rule":          {config: params("assert", map[string]any{"check": "nonblank", "column": "notes"}), used: true},
		"group by":               {config: params("aggregate", map[string]any{"groupBy": []any{"notes"}, "aggregations": []any{map[string]any{"fn": "count"}}}), used: true},
		"aggregated":             {config: params("aggregate", map[string]any{"aggregations": []any{map[string]any{"fn": "max", "column": "notes"}}}), used: true},
		"custom SQL":             {config: params("sql", map[string]any{"query": "SELECT id FROM input"}), used: true},
		"future operation":       {config: domain.StepConfig{"op": "pivot_wider"}, used: true},
		"join key":               {config: params("join", map[string]any{"input": "r", "on": []any{"notes"}}), reference: with("notes"), used: true},
		"join other":             {config: params("join", map[string]any{"input": "r", "on": []any{"id"}}), reference: with("id", "tier")},
		"join same name":         {config: params("join", map[string]any{"input": "r", "on": []any{"id"}}), reference: with("id", "Notes"), used: true},
		"join unknown reference": {config: params("join", map[string]any{"input": "r", "on": []any{"id"}}), reference: unknown, used: true},
		"union without it":       {config: params("union", map[string]any{"input": "r"}), reference: with("id")},
		"union with it":          {config: params("union", map[string]any{"input": "r"}), reference: with("id", "notes"), used: true},
		"compare field":          {config: params("compare", map[string]any{"input": "r", "keys": keys, "fields": []any{map[string]any{"expected": "notes", "actual": "n"}}}), used: true},
		"compare other fields":   {config: params("compare", map[string]any{"input": "r", "keys": keys, "fields": fields}), reference: with("id", "amount", "notes")},
		"compare all":            {config: params("compare", map[string]any{"input": "r", "keys": keys}), reference: with("id", "notes"), used: true},
		"compare ignored":        {config: params("compare", map[string]any{"input": "r", "keys": keys, "ignore": []any{"notes"}}), reference: with("id", "notes")},
		"compare unknown":        {config: params("compare", map[string]any{"input": "r", "keys": keys}), reference: unknown, used: true},
	} {
		reference := tc.reference
		if reference == nil {
			reference = unknown
		}
		step := domain.WorkflowStep{Name: "Step", Type: domain.StepTypeTransform, Enabled: true, Config: tc.config}
		wf := &domain.Workflow{Steps: []domain.WorkflowStep{step}}
		got := PrimaryColumnUses(wf, reference).Steps("notes")
		if want := tc.used; want != (len(got) > 0) || want && !slices.Equal(got, []string{"Step"}) {
			t.Errorf("%s: used by %v, want used=%v", name, got, want)
		}
		wf.Steps[0].Enabled = false
		if got := PrimaryColumnUses(wf, reference).Steps("notes"); len(got) != 0 {
			t.Errorf("%s: disabled step uses %v", name, got)
		}
	}
}
