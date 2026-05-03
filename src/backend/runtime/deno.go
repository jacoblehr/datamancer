package runtime

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"

	"refinery/src/backend/domain"
)

// DenoAdapter executes script_typescript nodes via the Deno runtime.
// It satisfies the RuntimeAdapter interface.
type DenoAdapter struct{}

// NewDenoAdapter creates a new DenoAdapter.
func NewDenoAdapter() *DenoAdapter {
	return &DenoAdapter{}
}

// Kind returns "deno".
func (d *DenoAdapter) Kind() string { return "deno" }

// Validate checks the node's TypeScriptScriptSpec for obvious problems without
// executing code. It does not invoke Deno.
func (d *DenoAdapter) Validate(_ context.Context, req *ValidationRequest) (*ValidationResult, error) {
	spec, err := parseSpec(req.Node)
	if err != nil {
		return &ValidationResult{Valid: false, Errors: []string{err.Error()}}, nil
	}

	var errs []string
	if strings.TrimSpace(spec.Code) == "" {
		errs = append(errs, "code must not be empty")
	}
	switch spec.Mode {
	case "row", "table", "run":
		// valid
	default:
		errs = append(errs, fmt.Sprintf("unknown mode %q: must be one of row, table, run", spec.Mode))
	}

	return &ValidationResult{Valid: len(errs) == 0, Errors: errs}, nil
}

// Plan computes a cache key from the spec code, mode, and upstream cache keys.
func (d *DenoAdapter) Plan(_ context.Context, req *PlanRequest) (*RuntimePlan, error) {
	spec, err := parseSpec(req.Node)
	if err != nil {
		return nil, fmt.Errorf("deno plan: %w", err)
	}

	h := sha256.New()
	h.Write([]byte(spec.Code))
	h.Write([]byte(spec.Mode))
	for _, k := range req.UpstreamCacheKeys {
		h.Write([]byte(k))
	}
	return &RuntimePlan{CacheKey: fmt.Sprintf("deno-%x", h.Sum(nil)[:8])}, nil
}

// Preview runs a row-limited preview execution.
// Returns an empty result if Deno is unavailable (non-fatal for preview).
func (d *DenoAdapter) Preview(ctx context.Context, req *PreviewRequest) (*PreviewResult, error) {
	if !denoAvailable() {
		return &PreviewResult{}, nil
	}
	// Full preview invocation is a placeholder scaffold — extend as needed.
	return &PreviewResult{}, nil
}

// Execute runs the script fully via Deno.
// If Deno is not available, returns a failed result (not a Go error).
func (d *DenoAdapter) Execute(ctx context.Context, req *ExecutionRequest) (*ExecutionResult, error) {
	if !denoAvailable() {
		return &ExecutionResult{
			Success: false,
			Error: &domain.ExecutionError{
				Code:        "DENO_NOT_FOUND",
				Message:     "deno executable not found; install deno to run TypeScript nodes",
				Recoverable: true,
			},
		}, nil
	}

	spec, err := parseSpec(req.Node)
	if err != nil {
		return &ExecutionResult{
			Success: false,
			Error:   &domain.ExecutionError{Code: "SPEC_INVALID", Message: err.Error()},
		}, nil
	}

	// Build a minimal runner script that wraps the user code.
	runnerCode := buildRunner(spec)

	timeoutMs := spec.TimeoutMs
	if timeoutMs <= 0 {
		timeoutMs = 30_000
	}

	cmd := exec.CommandContext(ctx, "deno", "run", "--no-prompt", "-")
	cmd.Stdin = strings.NewReader(runnerCode)

	out, execErr := cmd.CombinedOutput()
	if execErr != nil {
		exitMsg := strings.TrimSpace(string(out))
		return &ExecutionResult{
			Success: false,
			Logs:    []string{exitMsg},
			Error: &domain.ExecutionError{
				Code:    "DENO_EXEC_FAILED",
				Message: exitMsg,
			},
		}, nil
	}

	return &ExecutionResult{
		Success: true,
		Logs:    []string{strings.TrimSpace(string(out))},
	}, nil
}

// ── helpers ───────────────────────────────────────────────────────────────────

func parseSpec(n *domain.Node) (*domain.TypeScriptScriptSpec, error) {
	if len(n.SpecJSON) == 0 {
		return nil, fmt.Errorf("node %q has no spec", n.ID)
	}
	var spec domain.TypeScriptScriptSpec
	if err := json.Unmarshal(n.SpecJSON, &spec); err != nil {
		return nil, fmt.Errorf("parse spec for node %q: %w", n.ID, err)
	}
	return &spec, nil
}

// denoAvailable returns true if deno is on the PATH.
func denoAvailable() bool {
	_, err := exec.LookPath("deno")
	return err == nil
}

// buildRunner wraps a user script in a minimal runner stub.
// This is a scaffold — extend to handle row/table/run modes.
func buildRunner(spec *domain.TypeScriptScriptSpec) string {
	return spec.Code
}
