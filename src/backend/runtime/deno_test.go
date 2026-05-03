package runtime_test

import (
	"context"
	"encoding/json"
	"testing"

	"refinery/src/backend/domain"
	"refinery/src/backend/runtime"
)

func TestDenoAdapterKind(t *testing.T) {
	a := runtime.NewDenoAdapter()
	if a.Kind() != "deno" {
		t.Errorf("expected kind=deno, got %q", a.Kind())
	}
}

func TestDenoValidateEmptyCode(t *testing.T) {
	a := runtime.NewDenoAdapter()
	result, err := a.Validate(context.Background(), &runtime.ValidationRequest{
		Node: nodeWithSpec(t, domain.TypeScriptScriptSpec{Code: "", Mode: "table"}),
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Valid {
		t.Error("expected invalid for empty code")
	}
	if len(result.Errors) == 0 {
		t.Error("expected at least one error message")
	}
}

func TestDenoValidateInvalidMode(t *testing.T) {
	a := runtime.NewDenoAdapter()
	result, err := a.Validate(context.Background(), &runtime.ValidationRequest{
		Node: nodeWithSpec(t, domain.TypeScriptScriptSpec{Code: "export default () => {}", Mode: "bad_mode"}),
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Valid {
		t.Error("expected invalid for bad mode")
	}
}

func TestDenoValidateValidSpec(t *testing.T) {
	a := runtime.NewDenoAdapter()
	result, err := a.Validate(context.Background(), &runtime.ValidationRequest{
		Node: nodeWithSpec(t, domain.TypeScriptScriptSpec{Code: "export default () => {}", Mode: "table"}),
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !result.Valid {
		t.Errorf("expected valid spec, errors: %v", result.Errors)
	}
}

func TestDenoPlanCacheKeyDependsOnCode(t *testing.T) {
	a := runtime.NewDenoAdapter()
	spec1 := domain.TypeScriptScriptSpec{Code: "v1", Mode: "table"}
	spec2 := domain.TypeScriptScriptSpec{Code: "v2", Mode: "table"}

	plan1, _ := a.Plan(context.Background(), &runtime.PlanRequest{Node: nodeWithSpec(t, spec1)})
	plan2, _ := a.Plan(context.Background(), &runtime.PlanRequest{Node: nodeWithSpec(t, spec2)})

	if plan1.CacheKey == plan2.CacheKey {
		t.Error("different code should produce different cache keys")
	}
}

func TestDenoPlanCacheKeyStableForSameCode(t *testing.T) {
	a := runtime.NewDenoAdapter()
	spec := domain.TypeScriptScriptSpec{Code: "export default () => {}", Mode: "table"}

	plan1, _ := a.Plan(context.Background(), &runtime.PlanRequest{Node: nodeWithSpec(t, spec)})
	plan2, _ := a.Plan(context.Background(), &runtime.PlanRequest{Node: nodeWithSpec(t, spec)})

	if plan1.CacheKey != plan2.CacheKey {
		t.Error("same code should produce stable cache key")
	}
}

func TestDenoExecuteRequiresDeno(t *testing.T) {
	a := runtime.NewDenoAdapter()
	result, err := a.Execute(context.Background(), &runtime.ExecutionRequest{
		RunID:  "run-1",
		Node:   nodeWithSpec(t, domain.TypeScriptScriptSpec{Code: "export default () => {}", Mode: "table"}),
		Inputs: map[string]string{},
	})
	// Whether deno is available or not, we should get a response with no panic.
	// If deno is unavailable, Success should be false with an error.
	// If deno is available, might succeed or fail based on env.
	if err != nil {
		t.Fatalf("Execute should not return Go error: %v", err)
	}
	if result == nil {
		t.Fatal("result should not be nil")
	}
}

// ── helpers ──────────────────────────────────────────────────────────────────

func nodeWithSpec(t *testing.T, spec domain.TypeScriptScriptSpec) *domain.Node {
	t.Helper()
	data, _ := json.Marshal(spec)
	return &domain.Node{
		ID:         "test-node",
		WorkflowID: "wf1",
		Type:       domain.NodeTypeScriptTS,
		Name:       "test",
		Runtime:    domain.RuntimeDeno,
		SpecJSON:   data,
		State:      domain.NodeStateDraft,
	}
}
