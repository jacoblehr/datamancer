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

// The analysis must read params as the engine does: where the engine would
// read more than the params seem to name, every column is used.
func TestPrimaryColumnUsesMatchesEngineParsing(t *testing.T) {
	for name, tc := range map[string]struct {
		op     string
		params map[string]any
		used   bool
	}{
		// The engine takes dedup keys from a list only; else it compares rows.
		"dedup single name":     {"dedup_rows", map[string]any{"columns": "id"}, true},
		"dedup empty list":      {"dedup_rows", map[string]any{"columns": []any{}}, true},
		"dedup empty names":     {"dedup_rows", map[string]any{"columns": []any{""}}, true},
		"dedup non-text names":  {"dedup_rows", map[string]any{"columns": []any{7}}, true},
		"dedup mixed list":      {"dedup_rows", map[string]any{"columns": []any{"id", 7}}, false},
		"select single name":    {"select_columns", map[string]any{"columns": "id"}, false},
		"select nothing":        {"select_columns", map[string]any{}, true},
		"select wrong shape":    {"select_columns", map[string]any{"columns": 7}, true},
		"unique single name":    {"assert", map[string]any{"check": "unique", "columns": "notes"}, true},
		"unique nothing":        {"assert", map[string]any{"check": "unique"}, true},
		"row count":             {"assert", map[string]any{"check": "row_count", "min": 1}, false},
		"group single name":     {"aggregate", map[string]any{"groupBy": "notes", "aggregations": []any{map[string]any{"fn": "count"}}}, true},
		"aggregate nothing":     {"aggregate", map[string]any{"groupBy": []any{"id"}}, true},
		"rename nothing":        {"rename_columns", map[string]any{"mapping": "notes"}, true},
		"sort list":             {"sort_rows", map[string]any{"column": []any{"notes"}}, false}, // the engine does not sort
		"filter mode":           {"filter_rows", map[string]any{"expression": "id = '1'", "mode": "drop"}, true},
		"filter non-text":       {"filter_rows", map[string]any{"expression": 7}, false}, // the engine keeps every row
		"join single key":       {"join", map[string]any{"input": "r", "on": "notes"}, true},
		"compare ignore casing": {"compare", map[string]any{"input": "r", "keys": []any{map[string]any{"expected": "id", "actual": "id"}}, "ignore": []any{"Notes"}}, true},
	} {
		wf := &domain.Workflow{Steps: []domain.WorkflowStep{{Name: "Step", Type: domain.StepTypeTransform, Enabled: true,
			Config: domain.StepConfig{"op": tc.op, "params": tc.params}}}}
		reference := func(domain.TransformSpec) ([]string, bool) {
			if tc.op == "compare" {
				return []string{"id", "notes"}, true
			}
			return []string{"id"}, true
		}
		if got := PrimaryColumnUses(wf, reference).Steps("notes"); tc.used != (len(got) > 0) {
			t.Errorf("%s: used by %v, want used=%v", name, got, tc.used)
		}
	}
}

// A reference input is needed only for what the steps read from it; a step
// that carries it whole, or cannot be read, needs every column.
func TestReferenceColumnUses(t *testing.T) {
	compare := func(extra map[string]any) domain.StepConfig {
		params := map[string]any{"input": "ref", "keys": []any{map[string]any{"expected": "id", "actual": "id"}}}
		for k, v := range extra {
			params[k] = v
		}
		return domain.StepConfig{"op": "compare", "params": params}
	}
	fields := []any{map[string]any{"expected": "value", "actual": "value"}}
	for name, tc := range map[string]struct {
		config domain.StepConfig
		used   bool
	}{
		"compare fields":         {config: compare(map[string]any{"fields": fields})},
		"compare every column":   {config: compare(nil), used: true},
		"compare ignoring":       {config: compare(map[string]any{"ignore": []any{"notes"}})},
		"reference step":         {config: compare(map[string]any{"fields": fields, "reference_steps": []any{map[string]any{"op": "trim", "column": "notes"}}}), used: true},
		"reference step unknown": {config: compare(map[string]any{"fields": fields, "reference_steps": []any{map[string]any{"op": "dedup_rows"}}}), used: true},
		"join":                   {config: domain.StepConfig{"op": "join", "params": map[string]any{"input": "ref", "on": []any{"id"}}}, used: true},
		"union":                  {config: domain.StepConfig{"op": "union", "params": map[string]any{"input": "ref"}}, used: true},
		"replacement":            {config: domain.StepConfig{"op": "replace_from_input", "column": "name", "params": map[string]any{"input": "ref", "key": "id", "value": "value"}}},
		"other input":            {config: domain.StepConfig{"op": "union", "params": map[string]any{"input": "other"}}},
	} {
		wf := &domain.Workflow{Steps: []domain.WorkflowStep{{Name: name, Type: domain.StepTypeTransform, Enabled: true, Config: tc.config}}}
		uses := ReferenceColumnUses(wf, "ref", []string{"id", "value", "notes"})
		if got := len(uses.Steps("notes")) > 0; got != tc.used {
			t.Errorf("%s: notes used = %v, want %v", name, got, tc.used)
		}
	}
}
