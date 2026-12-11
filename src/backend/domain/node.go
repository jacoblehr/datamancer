// Package domain — Node, Edge, and Project domain types per technical spec §6.
package domain

import (
	"encoding/json"
	"time"
)

// ── Node ─────────────────────────────────────────────────────────────────────

// NodeType classifies a compute node in the workflow DAG.
type NodeType string

const (
	NodeTypeImport        NodeType = "import"
	NodeTypeExcelImport   NodeType = "excel_import"
	NodeTypeTransform     NodeType = "transform"
	NodeTypeDerivedColumn NodeType = "derived_column"
	NodeTypeAnalysis      NodeType = "analysis"
	NodeTypeVisual        NodeType = "visual"
	NodeTypeDiff          NodeType = "diff"
	NodeTypeScript        NodeType = "script"
	NodeTypeScriptTS      NodeType = "script_typescript" // TypeScript/Deno runtime
	NodeTypeHTTP          NodeType = "http"
	NodeTypeExport        NodeType = "export"
	NodeTypeBinding       NodeType = "binding"
)

// RuntimeKind identifies which execution engine handles a node.
type RuntimeKind string

const (
	RuntimeDuckDB RuntimeKind = "duckdb"
	RuntimeDSL    RuntimeKind = "dsl"
	RuntimeDeno   RuntimeKind = "deno"
	RuntimeHTTP   RuntimeKind = "http"
	RuntimeChart  RuntimeKind = "chart"
	RuntimeExcel  RuntimeKind = "excel"
	RuntimeExport RuntimeKind = "export"
)

// NodeState is the current lifecycle state of a node within a workflow.
type NodeState string

const (
	// Original states (backward-compatible)
	NodeStateIdle    NodeState = "idle"
	NodeStateDirty   NodeState = "dirty"
	NodeStateRunning NodeState = "running"
	NodeStateDone    NodeState = "done"
	NodeStateFailed  NodeState = "failed"
	NodeStateStale   NodeState = "stale"
	NodeTypeCacheHit NodeState = "cache_hit"

	// Extended lifecycle states per workflow graph spec
	NodeStateDraft     NodeState = "draft"
	NodeStateValidated NodeState = "validated"
	NodeStatePlanned   NodeState = "planned"
	NodeStateQueued    NodeState = "queued"
	NodeStateSucceeded NodeState = "succeeded"
	NodeStateCancelled NodeState = "cancelled"
	NodeStateCommitted NodeState = "committed"
	NodeStateSkipped   NodeState = "skipped"
)

// Node is a single compute node in the workflow DAG.
// It maps to a WorkflowStep but carries runtime metadata.
type Node struct {
	ID         string          `json:"id"`
	WorkflowID string          `json:"workflowId"`
	Type       NodeType        `json:"type"`
	Name       string          `json:"name"`
	Runtime    RuntimeKind     `json:"runtime"`
	SpecJSON   json.RawMessage `json:"specJson,omitempty"`
	State      NodeState       `json:"state"`
	CacheKey   string          `json:"cacheKey,omitempty"`
	CreatedAt  time.Time       `json:"createdAt"`
	UpdatedAt  time.Time       `json:"updatedAt"`
}

// ── Edge ─────────────────────────────────────────────────────────────────────

// EdgeKind classifies a dependency edge between nodes.
type EdgeKind string

const (
	EdgeKindData       EdgeKind = "data"       // output of one node → input of next
	EdgeKindControl    EdgeKind = "control"    // ordering dependency only
	EdgeKindPermission EdgeKind = "permission" // permission propagation
	EdgeKindView       EdgeKind = "view"       // visual output reference
)

// Edge represents a directed dependency between two nodes in the DAG.
type Edge struct {
	FromNodeID string   `json:"fromNodeId"`
	ToNodeID   string   `json:"toNodeId"`
	Kind       EdgeKind `json:"kind"`
}

// ── Project ───────────────────────────────────────────────────────────────────

// Project is the top-level container for workflows, data, and artifacts.
// On disk, it is a directory named <name>.refinery.
type Project struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Directory string    `json:"directory"` // absolute path to <name>.refinery dir
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// ── ExecutionRun ──────────────────────────────────────────────────────────────

// ExecutionError is a structured error produced during node execution.
type ExecutionError struct {
	Code        string            `json:"code"`
	Message     string            `json:"message"`
	Details     map[string]any    `json:"details,omitempty"`
	Recoverable bool              `json:"recoverable"`
	Suggestions []SuggestedAction `json:"suggestions,omitempty"`
}

type SuggestedAction struct {
	Label    string         `json:"label"`
	ActionID string         `json:"actionId"`
	Params   map[string]any `json:"params,omitempty"`
}

// PermissionSpec declares what a node is allowed to do.
type PermissionSpec struct {
	NetworkHosts []string `json:"networkHosts,omitempty"`
	ReadPaths    []string `json:"readPaths,omitempty"`
	WritePaths   []string `json:"writePaths,omitempty"`
	Secrets      []string `json:"secrets,omitempty"`
	AllowRun     bool     `json:"allowRun,omitempty"`
	TimeoutMs    int      `json:"timeoutMs,omitempty"`
	MemoryMB     int      `json:"memoryMb,omitempty"`
}

// SQLTransformSpec is the spec JSON for duckdb runtime nodes.
// SQL must be a SELECT statement; the result becomes the output artifact.
type SQLTransformSpec struct {
	SQL              string   `json:"sql"`
	InputArtifactIDs []string `json:"input_artifact_ids,omitempty"`
	OutputName       string   `json:"output_name"`
	TimeoutMs        int      `json:"timeout_ms,omitempty"`
}

// TypeScriptScriptSpec is the spec JSON for script_typescript nodes.
type TypeScriptScriptSpec struct {
	Code             string         `json:"code"`
	Mode             string         `json:"mode"` // "row" | "table" | "run"
	InputArtifactIDs []string       `json:"input_artifact_ids,omitempty"`
	OutputName       string         `json:"output_name"`
	Permissions      PermissionSpec `json:"permissions,omitempty"`
	TimeoutMs        int            `json:"timeout_ms,omitempty"`
}

// VisualSpec is the spec for a VisualNode.
type VisualSpec struct {
	InputArtifactID string          `json:"inputArtifactId"`
	ChartType       string          `json:"chartType"`
	EncodingJSON    json.RawMessage `json:"encodingJson,omitempty"`
	FiltersJSON     json.RawMessage `json:"filtersJson,omitempty"`
}
