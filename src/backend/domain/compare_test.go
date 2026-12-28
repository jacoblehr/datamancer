package domain

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

func compareParams(extra map[string]any) map[string]any {
	params := map[string]any{"input": "reference", "keys": []any{map[string]any{"expected": "id", "actual": "id"}}}
	for k, v := range extra {
		params[k] = v
	}
	return params
}

func TestParseCompareSpecReadsAValidStep(t *testing.T) {
	spec, err := ParseCompareSpec(compareParams(map[string]any{
		"keys":            []any{map[string]any{"left": "id", "right": "ext_id", "normalization": "trim", "cast": "integer"}},
		"fields":          []any{map[string]any{"expected": "amount", "actual": "total", "absolute": 0.5, "relative": 1, "timezone": "UTC"}},
		"ignore":          []any{"notes"},
		"reference_steps": []any{map[string]any{"op": "trim", "column": "name"}},
		"include_matches": true,
		"fail_on":         []any{"match", " missing ", "missing"},
	}))
	if err != nil {
		t.Fatal(err)
	}
	if want := (CompareKey{Expected: "id", Actual: "ext_id", Normalization: "trim", Cast: "integer"}); spec.Keys[0] != want {
		t.Fatalf("key = %+v", spec.Keys[0])
	}
	if want := (CompareField{Expected: "amount", Actual: "total", Absolute: 0.5, Relative: 1, Timezone: "UTC"}); spec.Fields[0] != want {
		t.Fatalf("field = %+v", spec.Fields[0])
	}
	if !spec.IncludeMatches || len(spec.ReferenceSteps) != 1 || spec.ReferenceSteps[0].Op != OpTrim || !slices.Equal(spec.Ignore, []string{"notes"}) {
		t.Fatalf("spec = %+v", spec)
	}
	// fail_on is deduplicated and kept in gate order.
	if !slices.Equal(spec.FailOn, []string{CompareMissing, CompareMatch}) {
		t.Fatalf("fail_on = %v", spec.FailOn)
	}
}

func TestParseCompareSpecFailOnDefaultsAndAdvisory(t *testing.T) {
	spec, err := ParseCompareSpec(compareParams(nil))
	if err != nil || !slices.Equal(spec.FailOn, DefaultCompareFailOn) {
		t.Fatalf("default fail_on = %v, %v", spec.FailOn, err)
	}
	for _, advisory := range []any{[]any{}, nil} {
		spec, err := ParseCompareSpec(compareParams(map[string]any{"fail_on": advisory}))
		if err != nil || len(spec.FailOn) != 0 {
			t.Fatalf("fail_on %v = %v, %v", advisory, spec.FailOn, err)
		}
	}
}

func TestParseCompareSpecRejectsInvalidSteps(t *testing.T) {
	key := map[string]any{"expected": "id", "actual": "id"}
	tooMany := make([]any, MaxCompareReferenceSteps+1)
	for i := range tooMany {
		tooMany[i] = map[string]any{"op": "trim", "column": "name"}
	}
	cases := []struct {
		name, param string
		params      map[string]any
	}{
		{"no keys", "keys", map[string]any{"keys": []any{}}},
		{"missing keys", "keys", map[string]any{"keys": nil}},
		{"key without actual", "keys[0].actual", map[string]any{"keys": []any{map[string]any{"expected": "id"}}}},
		{"repeated key", "keys[1]", map[string]any{"keys": []any{key, key}}},
		{"key named like a findings column", "keys[0].expected", map[string]any{"keys": []any{map[string]any{"expected": "category", "actual": "id"}}}},
		{"key named like adapter metadata", "keys[0].actual", map[string]any{"keys": []any{map[string]any{"expected": "id", "actual": "rowCount"}}}},
		{"bad normalization", "keys[0].normalization", map[string]any{"keys": []any{map[string]any{"expected": "id", "actual": "id", "normalization": "coerce"}}}},
		{"unsafe cast", "keys[0].cast", map[string]any{"keys": []any{map[string]any{"expected": "id", "actual": "id", "cast": "VARCHAR) --"}}}},
		{"fields not a list", "fields", map[string]any{"fields": "value"}},
		{"duplicate actual field", "fields[1]", map[string]any{"fields": []any{map[string]any{"expected": "a", "actual": "v"}, map[string]any{"expected": "b", "actual": "v"}}}},
		{"key compared as field", "fields[0]", map[string]any{"fields": []any{key}}},
		{"negative tolerance", "fields[0].absolute", map[string]any{"fields": []any{map[string]any{"expected": "v", "actual": "v", "absolute": -1}}}},
		{"text tolerance", "fields[0].relative", map[string]any{"fields": []any{map[string]any{"expected": "v", "actual": "v", "relative": "0.1"}}}},
		{"ignored key", "ignore", map[string]any{"ignore": []any{"id"}}},
		{"empty ignore", "ignore", map[string]any{"ignore": []any{""}}},
		{"nested compare", "reference_steps[0].op", map[string]any{"reference_steps": []any{map[string]any{"op": "compare"}}}},
		{"unknown op", "reference_steps[0].op", map[string]any{"reference_steps": []any{map[string]any{"op": "nope"}}}},
		{"second input", "reference_steps[0].params.input", map[string]any{"reference_steps": []any{map[string]any{"op": "sql", "params": map[string]any{"input": "other"}}}}},
		{"fixed dataset", "reference_steps[0].params.dataset", map[string]any{"reference_steps": []any{map[string]any{"op": "trim", "params": map[string]any{"dataset": "d"}}}}},
		{"nondeterministic sql", "reference_steps[0].params.query", map[string]any{"reference_steps": []any{map[string]any{"op": "sql", "params": map[string]any{"query": "SELECT now() FROM input"}}}}},
		{"too many reference steps", "reference_steps", map[string]any{"reference_steps": tooMany}},
		{"include_matches not boolean", "include_matches", map[string]any{"include_matches": "yes"}},
		{"unknown category", "fail_on", map[string]any{"fail_on": []any{"not_a_category"}}},
		{"fail_on not a list", "fail_on", map[string]any{"fail_on": "missing"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ParseCompareSpec(compareParams(tc.params))
			var param *ParamError
			if !errors.As(err, &param) || param.Param != tc.param {
				t.Fatalf("error = %v, want one about params.%s", err, tc.param)
			}
			if !strings.HasPrefix(err.Error(), "compare: params."+tc.param+": ") {
				t.Fatalf("message = %q", err)
			}
		})
	}
}

func TestParseCompareSpecRejectsUnknownMappingKeys(t *testing.T) {
	for _, tc := range []struct {
		params  map[string]any
		at, key string
		allowed []string
	}{
		{map[string]any{"fields": []any{map[string]any{"expected": "a", "actual": "a", "absolute_tolerance": 0.05}}}, "fields[0]", "absolute_tolerance", CompareFieldMappingKeys},
		{map[string]any{"fields": []any{map[string]any{"expected": "a", "actual": "a", "tolerance": map[string]any{"absolute": 0.05}}}}, "fields[0]", "tolerance", CompareFieldMappingKeys},
		{map[string]any{"keys": []any{map[string]any{"expected": "id", "actual": "id", "normalisation": "trim"}}}, "keys[0]", "normalisation", CompareKeyMappingKeys},
	} {
		_, err := ParseCompareSpec(compareParams(tc.params))
		if err == nil {
			t.Fatalf("%s accepted", tc.key)
		}
		want := "compare: params." + tc.at + `: unknown key "` + tc.key + `"; allowed keys are ` + strings.Join(tc.allowed, ", ")
		if err.Error() != want {
			t.Errorf("error = %q, want %q", err, want)
		}
	}
	if _, err := ParseCompareSpec(compareParams(map[string]any{
		"keys":   []any{map[string]any{"left": "id", "right": "id", "cast": "string", "normalization": "trim"}},
		"fields": []any{map[string]any{"left": "a", "right": "a", "absolute": 1, "relative": 0.1, "expected_expression": "a", "actual_expression": nil, "timezone": "UTC"}},
	})); err != nil {
		t.Fatalf("every allowed key: %v", err)
	}
}
