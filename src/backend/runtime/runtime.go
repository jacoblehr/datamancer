// Package runtime defines the RuntimeAdapter interface and supporting types
// for executing workflow nodes. Each runtime kind (duckdb, dsl, deno, etc.)
// provides an implementation.
package runtime

import (
	"context"
	"sync"

	"refinery/src/backend/domain"
)

// ── Request / Result types ───────────────────────────────────────────────────

// ValidationRequest carries everything needed to validate a node's spec.
type ValidationRequest struct {
	Node *domain.Node
}

// ValidationResult reports whether a node spec is valid.
type ValidationResult struct {
	Valid  bool     `json:"valid"`
	Errors []string `json:"errors,omitempty"`
}

// PlanRequest carries the node and upstream artifact IDs for cache-key planning.
type PlanRequest struct {
	Node              *domain.Node
	UpstreamCacheKeys []string
}

// RuntimePlan is the result of planning: a stable cache key.
type RuntimePlan struct {
	CacheKey string `json:"cacheKey"`
}

// PreviewRequest carries a node and the row limit for a lazy preview execution.
type PreviewRequest struct {
	Node     *domain.Node
	RowLimit int
}

// PreviewResult is a paged preview of execution output.
type PreviewResult struct {
	Rows    []map[string]any `json:"rows"`
	Columns []string         `json:"columns"`
	Total   int              `json:"total"`
}

// ExecutionRequest carries a node for a full (eager) execution.
type ExecutionRequest struct {
	RunID  string
	Node   *domain.Node
	Inputs map[string]string // artifactID → localPath
}

// ExecutionResult is the outcome of a full node execution.
type ExecutionResult struct {
	Success    bool                   `json:"success"`
	ArtifactID string                 `json:"artifactId,omitempty"`
	Logs       []string               `json:"logs,omitempty"`
	Error      *domain.ExecutionError `json:"error,omitempty"`
}

// ── RuntimeAdapter interface ─────────────────────────────────────────────────

// RuntimeAdapter is the contract every execution engine must satisfy.
type RuntimeAdapter interface {
	// Kind returns the runtime kind this adapter handles (e.g. "deno", "duckdb").
	Kind() string

	// Validate checks whether the node's spec is syntactically and semantically
	// correct without executing anything.
	Validate(ctx context.Context, req *ValidationRequest) (*ValidationResult, error)

	// Plan computes a stable cache key for the node given upstream cache keys.
	Plan(ctx context.Context, req *PlanRequest) (*RuntimePlan, error)

	// Preview runs a lazy, row-limited execution for UI preview.
	Preview(ctx context.Context, req *PreviewRequest) (*PreviewResult, error)

	// Execute runs the node fully and returns the result artifact.
	Execute(ctx context.Context, req *ExecutionRequest) (*ExecutionResult, error)
}

// ── Registry ─────────────────────────────────────────────────────────────────

// Registry maps runtime kind strings to their adapter implementations.
// It is safe for concurrent use.
type Registry struct {
	mu       sync.RWMutex
	adapters map[string]RuntimeAdapter
}

// NewRegistry creates an empty registry.
func NewRegistry() *Registry {
	return &Registry{adapters: make(map[string]RuntimeAdapter)}
}

// Register adds an adapter to the registry. If a registration for the same
// kind already exists it is overwritten.
func (r *Registry) Register(kind string, a RuntimeAdapter) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.adapters[kind] = a
}

// Get retrieves the adapter for kind. The second return value is false if the
// kind is not registered.
func (r *Registry) Get(kind string) (RuntimeAdapter, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	a, ok := r.adapters[kind]
	return a, ok
}

// Kinds returns all registered kind strings.
func (r *Registry) Kinds() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	kinds := make([]string, 0, len(r.adapters))
	for k := range r.adapters {
		kinds = append(kinds, k)
	}
	return kinds
}
