package server

import (
	"maps"
	"slices"
	"testing"

	"datamancer/src/backend/domain"
)

// Cleanup deletes run-produced datasets that are not retained, so every
// dataset a run or workflow still points at must be in the retained set.
func TestRetainedDatasets(t *testing.T) {
	workflows := []*domain.Workflow{{ID: "wf", SelectedInputs: map[string]string{"": "selected"}}}
	runs := []*domain.Run{ // newest first
		{
			WorkflowID: "wf", InputDatasetID: "input-3", StepDatasetIDs: []string{"step-3a", "step-3b"},
			Artifacts:        []domain.Artifact{{Meta: map[string]any{"datasetId": "output-3"}}},
			CheckFailure:     &domain.RunCheckFailure{SnapshotID: "check-3"},
			CompareSummaries: map[string]domain.CompareSummary{"compare": {FindingsDataset: "findings-3"}},
			Provenance:       &domain.RunProvenance{Snapshots: map[string]string{"main": "raw-3"}},
			ReferenceInputs:  map[string]*domain.RunReferenceInput{"prices": {DatasetID: "ref-bound", Binding: domain.InputBinding{DatasetID: "ref-raw"}}, "nil": nil},
		},
		{WorkflowID: "other", InputDatasetID: "input-o", StepDatasetIDs: []string{"step-o"}},
		{WorkflowID: "wf", InputDatasetID: "input-2", StepDatasetIDs: []string{"step-2"}, Artifacts: []domain.Artifact{{Meta: map[string]any{"datasetId": "output-2"}}}},
		{WorkflowID: "wf", InputDatasetID: "input-1", StepDatasetIDs: []string{"step-1"}},
	}
	always := []string{"selected", "input-3", "output-3", "check-3", "findings-3", "raw-3", "ref-bound", "ref-raw", "input-o", "input-2", "output-2", "input-1"}
	cases := []struct {
		keepRecent int
		steps      []string
	}{
		{0, nil},
		{1, []string{"step-3a", "step-3b", "step-o"}},
		{2, []string{"step-3a", "step-3b", "step-o", "step-2"}},
		{-1, []string{"step-3a", "step-3b", "step-o", "step-2", "step-1"}},
	}
	for _, tc := range cases {
		want := append(slices.Clone(always), tc.steps...)
		slices.Sort(want)
		got := slices.Sorted(maps.Keys(retainedDatasets(workflows, runs, tc.keepRecent)))
		if !slices.Equal(got, want) {
			t.Errorf("keepRecent=%d:\n got %v\nwant %v", tc.keepRecent, got, want)
		}
	}
}
