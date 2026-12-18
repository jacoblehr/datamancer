package recipe

import (
	"strings"
	"testing"
)

func TestCorrectionRecipeRequiresPortableDeclaredInput(t *testing.T) {
	const yaml = `version: workflow.v1
name: Corrections
inputs: [{id: main}, {id: fixes}]
steps:
  - id: fix
    type: transform
    name: Correct label
    op: replace_from_input
    column: label
    params: {input: fixes, key: id, value: replacement}
`
	wf, err := Unmarshal(yaml)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := Marshal(wf)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Unmarshal(encoded); err != nil {
		t.Fatal(err)
	}
	legacy, err := Unmarshal(strings.Replace(yaml, "op: replace_from_input", "op: apply_corrections", 1))
	if err != nil {
		t.Fatal(err)
	}
	migrated, err := Marshal(legacy)
	if err != nil || migrated != encoded {
		t.Fatalf("legacy recipe did not round-trip as replace_from_input: %v\n%s", err, migrated)
	}
	for _, tc := range []struct{ from, to, want string }{
		{"input: fixes", "input: other", "must be declared"},
		{"input: fixes", "input: /tmp/fixes.csv", "declared name"},
		{"input: fixes", "input: fixes, dataset: fixed-snapshot", "set only params"},
		{"column: label", "column: ID", "cannot be the key"},
		{"column: label", "column: label\n    columns: [label, other]", "set only op"},
		{"{id: fixes}", "{id: fixes}, {id: fixes}", "exactly once"},
	} {
		bad := strings.Replace(yaml, tc.from, tc.to, 1)
		if _, err := Unmarshal(bad); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%q: got %v, want %q", tc.to, err, tc.want)
		}
	}
	wf.Steps[0].Config["params"].(map[string]any)["dataset"] = "fixed-id"
	if _, err := Marshal(wf); err == nil {
		t.Fatal("export accepted a fixed dataset identifier")
	}
}
