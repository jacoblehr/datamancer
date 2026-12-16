package server

import (
	"datamancer/src/backend/domain"
	"testing"
)

func TestCompareTracerCacheKeyIncludesReferencePreparation(t *testing.T) {
	input := &domain.Dataset{ID: "expected", ProjectID: "p"}
	a := domain.TransformSpec{Op: domain.OpCompare, Params: map[string]any{"dataset": "actual", "keys": []any{map[string]any{"expected": "id", "actual": "id"}}}}
	b := domain.TransformSpec{Op: domain.OpCompare, Params: map[string]any{"dataset": "actual", "keys": []any{map[string]any{"expected": "id", "actual": "id"}}, "reference_steps": []any{map[string]any{"op": "trim", "column": "name"}}}}
	if stepCacheKey(input, a) == stepCacheKey(input, b) {
		t.Fatal("reference_steps were omitted from compare cache identity")
	}
}
