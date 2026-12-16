package server

import (
	"datamancer/src/backend/domain"
	"encoding/json"
	"testing"
)

func TestCompareSummaryMetadataRoundTrips(t *testing.T) {
	result := MaterializeResult{CompareSummary: &domain.CompareSummary{StepID: "compare", Matched: 2, Tolerated: 1}}
	encoded, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	var decoded MaterializeResult
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.CompareSummary == nil || decoded.CompareSummary.StepID != "compare" || decoded.CompareSummary.Matched != 2 {
		t.Fatalf("summary did not round-trip: %+v", decoded.CompareSummary)
	}
}

func TestComparePreviewSummaryFieldRoundTrips(t *testing.T) {
	result := MaterializeResult{CompareSummary: &domain.CompareSummary{StepID: "compare", Matched: 2, Tolerated: 1}}
	encoded, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	var decoded MaterializeResult
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.CompareSummary == nil || decoded.CompareSummary.StepID != "compare" || decoded.CompareSummary.Matched != 2 {
		t.Fatalf("summary did not round-trip: %+v", decoded.CompareSummary)
	}
}

func TestCompareCacheIdentityIncludesReferencePolicy(t *testing.T) {
	input := &domain.Dataset{ID: "expected", ProjectID: "p"}
	a := domain.TransformSpec{Op: domain.OpCompare, Params: map[string]any{"dataset": "actual", "keys": []any{map[string]any{"expected": "id", "actual": "id"}}}}
	b := domain.TransformSpec{Op: domain.OpCompare, Params: map[string]any{"dataset": "actual", "keys": []any{map[string]any{"expected": "id", "actual": "id"}}, "reference_steps": []any{map[string]any{"op": "trim", "column": "name"}}}}
	if stepCacheKey(input, a) == stepCacheKey(input, b) {
		t.Fatal("reference policy omitted from cache identity")
	}
}

func TestCompareReferenceProvenanceUsesDeclaredInput(t *testing.T) {
	spec := domain.TransformSpec{Op: domain.OpCompare, Params: map[string]any{"input": "actual"}}
	bound, err := resolveInputs(spec, map[string]*domain.Dataset{"actual": {ID: "bound-actual"}})
	if err != nil {
		t.Fatal(err)
	}
	if bound.Params["dataset"] != "bound-actual" {
		t.Fatalf("resolved dataset = %#v", bound.Params["dataset"])
	}
	if _, err := resolveInputs(spec, map[string]*domain.Dataset{}); err == nil {
		t.Fatal("undeclared reference was accepted")
	}
}

func TestCompareFollowingStepsRetainSummaryStepID(t *testing.T) {
	result := MaterializeResult{
		Dataset:        domain.Dataset{ID: "filtered-findings"},
		CompareSummary: &domain.CompareSummary{StepID: "compare", FindingsDataset: "findings", Matched: 2, Discrepant: 1},
	}
	if result.Dataset.ID != "filtered-findings" || result.CompareSummary.StepID != "compare" || result.CompareSummary.FindingsDataset != "findings" {
		t.Fatalf("findings pipeline or summary linkage changed: %+v", result)
	}
	encoded, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	var decoded MaterializeResult
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.Dataset.ID != "filtered-findings" || decoded.CompareSummary == nil || decoded.CompareSummary.StepID != "compare" {
		t.Fatalf("following-step result lost compare metadata: %+v", decoded)
	}
}

func TestCompareTracerCacheKeyIncludesReferencePreparation(t *testing.T) {
	input := &domain.Dataset{ID: "expected", ProjectID: "p"}
	a := domain.TransformSpec{Op: domain.OpCompare, Params: map[string]any{"dataset": "actual", "keys": []any{map[string]any{"expected": "id", "actual": "id"}}}}
	b := domain.TransformSpec{Op: domain.OpCompare, Params: map[string]any{"dataset": "actual", "keys": []any{map[string]any{"expected": "id", "actual": "id"}}, "reference_steps": []any{map[string]any{"op": "trim", "column": "name"}}}}
	if stepCacheKey(input, a) == stepCacheKey(input, b) {
		t.Fatal("reference_steps were omitted from compare cache identity")
	}
}
