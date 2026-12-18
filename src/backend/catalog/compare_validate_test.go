package catalog

import (
	"encoding/json"
	"strings"
	"testing"
)

func compareRecipe(params map[string]any) string {
	doc := map[string]any{"version": "workflow.v1", "name": "compare", "inputs": []any{map[string]any{"id": "main"}, map[string]any{"id": "reference"}}, "steps": []any{map[string]any{"id": "c", "type": "transform", "op": "compare", "params": params}}}
	raw, _ := json.Marshal(doc)
	return string(raw)
}

func TestCompareTypeValidationStructural(t *testing.T) {
	text := `version: workflow.v1
name: typed
inputs:
  - id: expected
  - id: actual
steps:
  - id: compare
    op: compare
    params:
      input: actual
      keys:
        - expected: id
          actual: id
      fields:
        - expected: value
          actual: value
          absolute: -1`
	report := Validate(text)
	if report.Valid {
		t.Fatal("negative typed tolerance unexpectedly accepted")
	}
}

func TestCompareValidationRejectsUnsafeShapes(t *testing.T) {
	cases := []struct {
		name   string
		params map[string]any
		field  string
	}{
		{"missing input", map[string]any{"keys": []any{map[string]any{"expected": "id", "actual": "id"}}}, "params.input"},
		{"missing keys", map[string]any{"input": "reference"}, "params.keys"},
		{"nested reference", map[string]any{"input": "reference", "keys": []any{map[string]any{"expected": "id", "actual": "id"}}, "reference_steps": []any{map[string]any{"op": "compare"}}}, "reference_steps"},
		{"second input", map[string]any{"input": "reference", "keys": []any{map[string]any{"expected": "id", "actual": "id"}}, "reference_steps": []any{map[string]any{"op": "sql", "params": map[string]any{"input": "other"}}}}, "reference_steps"},
		{"key field collision", map[string]any{"input": "reference", "keys": []any{map[string]any{"expected": "id", "actual": "id"}}, "fields": []any{map[string]any{"expected": "id", "actual": "id"}}}, "fields"},
		{"duplicate actual field", map[string]any{"input": "reference", "keys": []any{map[string]any{"expected": "id", "actual": "id"}}, "fields": []any{map[string]any{"expected": "left", "actual": "value"}, map[string]any{"expected": "right", "actual": "value"}}}, "actual field"},
		{"invalid tolerance type", map[string]any{"input": "reference", "keys": []any{map[string]any{"expected": "id", "actual": "id"}}, "fields": []any{map[string]any{"expected": "value", "actual": "value", "absolute": "0.1"}}}, "tolerance"},
		{"bad normalization", map[string]any{"input": "reference", "keys": []any{map[string]any{"expected": "id", "actual": "id", "normalization": "coerce"}}}, "normalization"},
		{"unsafe cast", map[string]any{"input": "reference", "keys": []any{map[string]any{"expected": "id", "actual": "id", "cast": "VARCHAR) FROM read_parquet('evil') --"}}}, "cast"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			report := Validate(compareRecipe(tc.params))
			if report.Valid || !strings.Contains(strings.Join(issueStrings(report.Errors), "\n"), tc.field) {
				t.Fatalf("expected %s error: %+v", tc.field, report.Errors)
			}
		})
	}
}

func issueStrings(issues []Issue) []string {
	out := make([]string, len(issues))
	for i, issue := range issues {
		out[i] = issue.String()
	}
	return out
}

func TestCompareValidationRejectsReservedAdapterColumnNames(t *testing.T) {
	reserved := []string{"fieldResult", "rowCount"}
	for _, name := range reserved {
		t.Run("key "+name, func(t *testing.T) {
			report := Validate(compareRecipe(map[string]any{
				"input": "reference",
				"keys":  []any{map[string]any{"expected": name, "actual": "id"}},
			}))
			text := strings.Join(issueStrings(report.Errors), "\n")
			if report.Valid || !strings.Contains(text, "reserved") || !strings.Contains(text, name) {
				t.Fatalf("expected reserved-name error for %q: %+v", name, report.Errors)
			}
		})

		t.Run("field "+name, func(t *testing.T) {
			report := Validate(compareRecipe(map[string]any{
				"input":  "reference",
				"keys":   []any{map[string]any{"expected": "id", "actual": "id"}},
				"fields": []any{map[string]any{"expected": name, "actual": "value"}},
			}))
			text := strings.Join(issueStrings(report.Errors), "\n")
			if report.Valid || !strings.Contains(text, "reserved") || !strings.Contains(text, name) {
				t.Fatalf("expected reserved-name error for %q: %+v", name, report.Errors)
			}
		})
	}

	if report := Validate(compareRecipe(map[string]any{
		"input": "reference",
		"keys":  []any{map[string]any{"expected": "customer_id", "actual": "id"}},
	})); !report.Valid {
		t.Fatalf("normal key unexpectedly rejected: %+v", report.Errors)
	}
}

func TestCompareCatalogContract(t *testing.T) {
	step, ok := ByOp("compare")
	if !ok || len(step.Params) < 5 {
		t.Fatalf("compare catalog missing contract: %+v", step)
	}
	if !strings.Contains(strings.Join(step.Notes, " "), "value_discrepancy") {
		t.Fatal("category vocabulary not documented")
	}
}

func TestCompareFailOnIsADocumentedParam(t *testing.T) {
	keys := []any{map[string]any{"expected": "id", "actual": "id"}}
	for _, failOn := range []any{[]any{}, []any{"missing", "duplicate_key"}} {
		report := Validate(compareRecipe(map[string]any{"input": "reference", "keys": keys, "fail_on": failOn}))
		if !report.Valid {
			t.Fatalf("fail_on %v rejected: %+v", failOn, report.Errors)
		}
		for _, w := range report.Warnings {
			if strings.Contains(w.Field, "fail_on") {
				t.Fatalf("fail_on %v warned: %+v", failOn, w)
			}
		}
	}
	for _, failOn := range []any{[]any{"not_a_category"}, "missing"} {
		if report := Validate(compareRecipe(map[string]any{"input": "reference", "keys": keys, "fail_on": failOn})); report.Valid {
			t.Fatalf("fail_on %v accepted", failOn)
		}
	}
}
