package runtime_test

import (
	"context"
	"testing"

	"refinery/src/backend/runtime"
)

func TestRegistryRegisterAndGet(t *testing.T) {
	reg := runtime.NewRegistry()
	stub := &stubAdapter{kind: "stub"}
	reg.Register("stub", stub)

	got, ok := reg.Get("stub")
	if !ok {
		t.Fatal("expected to find registered adapter")
	}
	if got != stub {
		t.Error("got wrong adapter")
	}
}

func TestRegistryGetUnknown(t *testing.T) {
	reg := runtime.NewRegistry()
	_, ok := reg.Get("unknown")
	if ok {
		t.Error("expected not found for unregistered kind")
	}
}

func TestRegistryListKinds(t *testing.T) {
	reg := runtime.NewRegistry()
	reg.Register("a", &stubAdapter{kind: "a"})
	reg.Register("b", &stubAdapter{kind: "b"})
	kinds := reg.Kinds()
	if len(kinds) != 2 {
		t.Errorf("expected 2 kinds, got %d", len(kinds))
	}
}

// ── stubAdapter ──────────────────────────────────────────────────────────────

type stubAdapter struct {
	kind string
}

func (s *stubAdapter) Kind() string { return s.kind }

func (s *stubAdapter) Validate(_ context.Context, _ *runtime.ValidationRequest) (*runtime.ValidationResult, error) {
	return &runtime.ValidationResult{Valid: true}, nil
}

func (s *stubAdapter) Plan(_ context.Context, _ *runtime.PlanRequest) (*runtime.RuntimePlan, error) {
	return &runtime.RuntimePlan{CacheKey: "stub-key"}, nil
}

func (s *stubAdapter) Preview(_ context.Context, _ *runtime.PreviewRequest) (*runtime.PreviewResult, error) {
	return &runtime.PreviewResult{}, nil
}

func (s *stubAdapter) Execute(_ context.Context, _ *runtime.ExecutionRequest) (*runtime.ExecutionResult, error) {
	return &runtime.ExecutionResult{Success: true}, nil
}
