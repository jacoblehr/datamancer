package server

import (
	"reflect"
	"testing"

	"refinery/src/backend/domain"
)

func TestPreviewPrefixSelectsApplicableSteps(t *testing.T) {
	step := func(id string, pos int, enabled bool) domain.WorkflowStep {
		return domain.WorkflowStep{ID: id, Position: pos, Enabled: enabled}
	}
	// Stored out of order; step b is disabled.
	wf := &domain.Workflow{Steps: []domain.WorkflowStep{step("c", 3, true), step("a", 1, true), step("b", 2, false), step("d", 4, true)}}
	ids := func(w *domain.Workflow) []string {
		var out []string
		for _, s := range w.Steps {
			out = append(out, s.ID)
		}
		return out
	}
	for _, tc := range []struct {
		name            string
		before, through string
		included        []string
		total           int
	}{
		{"nothing applied without a cursor", "", "", nil, 3},
		{"before a step", "c", "", []string{"a"}, 3},
		{"before a disabled step", "b", "", []string{"a"}, 3},
		{"through a step", "c", "", []string{"a"}, 3},
		{"through includes the step", "", "c", []string{"a", "c"}, 3},
		{"through a disabled step applies nothing extra", "", "b", []string{"a"}, 3},
		{"through end", "", "end", []string{"a", "c", "d"}, 3},
	} {
		applied, included, total, err := previewPrefix(wf, tc.before, tc.through)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		got := ids(applied)
		if tc.name == "nothing applied without a cursor" {
			got = nil
		}
		var includedIDs []string
		for _, id := range []string{"a", "b", "c", "d"} {
			if included[id] {
				includedIDs = append(includedIDs, id)
			}
		}
		if !reflect.DeepEqual(includedIDs, tc.included) || total != tc.total {
			t.Errorf("%s: included %v total %d, want %v %d", tc.name, includedIDs, total, tc.included, tc.total)
		}
		// The prefix workflow keeps stored order of the included steps.
		if len(got) != len(tc.included) {
			t.Errorf("%s: prefix steps %v, want %v", tc.name, got, tc.included)
		}
	}
	if _, _, _, err := previewPrefix(wf, "missing", ""); err == nil {
		t.Error("unknown cursor step accepted")
	}
	if wf.Steps[0].ID != "c" {
		t.Error("previewPrefix reordered the saved workflow")
	}
}
