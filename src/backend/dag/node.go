package dag

import "context"

// Node is a compute unit in the DAG.
// Nodes are stateless — they transform an input Payload into an output Payload.
type Node interface {
	ID() string
	Type() string
	Execute(ctx context.Context, inputs map[string]Payload) (Payload, error)
}

// Payload is the data passed between nodes (typically a Dataset ID or inline data).
type Payload struct {
	DatasetID string
	Metadata  map[string]interface{}
}

// NodeState is the execution state of a node within a Run.
type NodeState string

const (
	NodeStatePending  NodeState = "pending"
	NodeStateRunning  NodeState = "running"
	NodeStateDone     NodeState = "done"
	NodeStateStale    NodeState = "stale"
	NodeStateError    NodeState = "error"
	NodeStateDisabled NodeState = "disabled"
)

// BaseNode provides the ID and Type fields shared by all node implementations.
type BaseNode struct {
	NodeID   string `json:"id"`
	NodeType string `json:"type"`
}

func (b BaseNode) ID() string   { return b.NodeID }
func (b BaseNode) Type() string { return b.NodeType }
func (b *BaseNode) Execute(_ context.Context, _ map[string]Payload) (Payload, error) {
	return Payload{}, nil
}

// ImportNode loads raw file data into a Dataset.
type ImportNode struct {
	BaseNode
	FilePath string `json:"filePath"`
	Format   string `json:"format"` // csv | xlsx | json
}

func (n *ImportNode) Execute(_ context.Context, _ map[string]Payload) (Payload, error) {
	// Execution is delegated to the scheduler which uses the importer package.
	// This stub satisfies the interface for graph construction.
	return Payload{}, nil
}

// TransformNode applies a column or row transform to an upstream Dataset.
type TransformNode struct {
	BaseNode
	StepID string `json:"stepId"`
}

func (n *TransformNode) Execute(_ context.Context, _ map[string]Payload) (Payload, error) {
	return Payload{}, nil
}

// AnalysisNode profiles a Dataset and produces Issues + ColumnProfiles.
type AnalysisNode struct {
	BaseNode
}

func (n *AnalysisNode) Execute(_ context.Context, _ map[string]Payload) (Payload, error) {
	return Payload{}, nil
}

// ExportNode writes a Dataset to disk in the requested format.
type ExportNode struct {
	BaseNode
	OutputPath string `json:"outputPath"`
	Format     string `json:"format"` // csv | xlsx
}

func (n *ExportNode) Execute(_ context.Context, _ map[string]Payload) (Payload, error) {
	return Payload{}, nil
}
