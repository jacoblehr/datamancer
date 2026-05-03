package dag

import (
	"context"
	"fmt"

	"refinery/src/backend/domain"
)

// ── Storer interface ─────────────────────────────────────────────────────────

// Storer is the persistence interface required by GraphService.
// It is satisfied by *store.Store.
type Storer interface {
	SaveNode(n *domain.Node) error
	GetNode(id string) (*domain.Node, error)
	ListNodesByWorkflow(workflowID string) ([]*domain.Node, error)
	UpdateNodeState(id string, state domain.NodeState) error
	DeleteNode(id string) error
	SaveEdge(fromNodeID, toNodeID string, kind domain.EdgeKind) error
	DeleteEdge(fromNodeID, toNodeID string) error
	ListEdgesByWorkflow(workflowID string) ([]domain.Edge, error)
	SaveExecutionEvent(runID, eventType, payloadJSON string) error
	ListExecutionEvents(runID string) ([]map[string]string, error)
}

// ── Result types ─────────────────────────────────────────────────────────────

// GraphResult is the read projection of a workflow's compute graph.
type GraphResult struct {
	WorkflowID string         `json:"workflowId"`
	Nodes      []*domain.Node `json:"nodes"`
	Edges      []domain.Edge  `json:"edges"`
}

// PlannedNode is a node with its topological position and reasons for inclusion.
type PlannedNode struct {
	Node    *domain.Node `json:"node"`
	Order   int          `json:"order"`
	Reasons []string     `json:"reasons,omitempty"`
}

// PlanWarning is a non-fatal issue detected during execution planning.
type PlanWarning struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	NodeID  string `json:"nodeId,omitempty"`
}

// ExecutionPlan is the sequenced list of nodes to run and optional warnings.
type ExecutionPlan struct {
	WorkflowID string        `json:"workflowId"`
	Steps      []PlannedNode `json:"steps"`
	Warnings   []PlanWarning `json:"warnings,omitempty"`
}

// ── GraphService ─────────────────────────────────────────────────────────────

// GraphService provides workflow graph operations: querying, planning, and
// invalidation. It keeps the DAG in memory and syncs state changes to the store.
type GraphService struct {
	store Storer
}

// NewGraphService creates a new GraphService backed by the given store.
func NewGraphService(store Storer) *GraphService {
	return &GraphService{store: store}
}

// GetGraph returns the current nodes and edges for a workflow.
func (g *GraphService) GetGraph(ctx context.Context, workflowID string) (*GraphResult, error) {
	nodes, err := g.store.ListNodesByWorkflow(workflowID)
	if err != nil {
		return nil, fmt.Errorf("graph: list nodes: %w", err)
	}
	if nodes == nil {
		nodes = []*domain.Node{}
	}

	edges, err := g.store.ListEdgesByWorkflow(workflowID)
	if err != nil {
		return nil, fmt.Errorf("graph: list edges: %w", err)
	}
	if edges == nil {
		edges = []domain.Edge{}
	}

	return &GraphResult{
		WorkflowID: workflowID,
		Nodes:      nodes,
		Edges:      edges,
	}, nil
}

// Plan builds an execution plan for a workflow by performing a topological sort.
// Returns an error if the graph contains a cycle.
func (g *GraphService) Plan(ctx context.Context, workflowID string) (*ExecutionPlan, error) {
	nodes, err := g.store.ListNodesByWorkflow(workflowID)
	if err != nil {
		return nil, fmt.Errorf("graph: plan list nodes: %w", err)
	}
	edges, err := g.store.ListEdgesByWorkflow(workflowID)
	if err != nil {
		return nil, fmt.Errorf("graph: plan list edges: %w", err)
	}

	// Build in-memory DAG for topology.
	d := New()
	for _, n := range nodes {
		if err := d.AddNode(&BaseNode{NodeID: string(NodeID(n.ID)), NodeType: string(n.Type)}); err != nil {
			return nil, fmt.Errorf("graph: add node %q: %w", n.ID, err)
		}
	}
	for _, e := range edges {
		if err := d.AddEdge(NodeID(e.FromNodeID), NodeID(e.ToNodeID)); err != nil {
			return nil, fmt.Errorf("graph: add edge %s→%s: %w", e.FromNodeID, e.ToNodeID, err)
		}
	}

	order, err := d.TopologicalOrder()
	if err != nil {
		return nil, fmt.Errorf("graph: cycle detected in workflow %q: %w", workflowID, err)
	}

	// Build index for fast lookup.
	nodeMap := make(map[string]*domain.Node, len(nodes))
	for _, n := range nodes {
		nodeMap[n.ID] = n
	}

	steps := make([]PlannedNode, 0, len(order))
	for i, nid := range order {
		n, ok := nodeMap[string(nid)]
		if !ok {
			continue
		}
		steps = append(steps, PlannedNode{Node: n, Order: i})
	}

	return &ExecutionPlan{
		WorkflowID: workflowID,
		Steps:      steps,
	}, nil
}

// MarkNodeDirty marks a node as dirty and propagates stale state to all
// downstream dependents, persisting each state change to the store.
func (g *GraphService) MarkNodeDirty(ctx context.Context, nodeID string) error {
	n, err := g.store.GetNode(nodeID)
	if err != nil {
		return fmt.Errorf("graph: get node: %w", err)
	}
	if n == nil {
		return fmt.Errorf("graph: node %q not found", nodeID)
	}

	// We need the full workflow graph to propagate stale state.
	nodes, err := g.store.ListNodesByWorkflow(n.WorkflowID)
	if err != nil {
		return fmt.Errorf("graph: list nodes: %w", err)
	}
	edges, err := g.store.ListEdgesByWorkflow(n.WorkflowID)
	if err != nil {
		return fmt.Errorf("graph: list edges: %w", err)
	}

	// Build in-memory DAG.
	d := New()
	nodeMap := make(map[string]*domain.Node, len(nodes))
	for _, node := range nodes {
		nodeMap[node.ID] = node
		_ = d.AddNode(&BaseNode{NodeID: string(NodeID(node.ID)), NodeType: string(node.Type)})
	}
	for _, e := range edges {
		_ = d.AddEdge(NodeID(e.FromNodeID), NodeID(e.ToNodeID))
	}

	// Mark dirty with in-memory DAG propagation.
	d.MarkDirty(NodeID(nodeID))

	// Persist dirty and stale states.
	for _, node := range nodes {
		nid := NodeID(node.ID)
		if d.IsDirty(nid) {
			node.State = domain.NodeStateDirty
			if err := g.store.UpdateNodeState(node.ID, domain.NodeStateDirty); err != nil {
				return fmt.Errorf("graph: update dirty state for %q: %w", node.ID, err)
			}
		} else if d.IsStale(nid) {
			node.State = domain.NodeStateStale
			if err := g.store.UpdateNodeState(node.ID, domain.NodeStateStale); err != nil {
				return fmt.Errorf("graph: update stale state for %q: %w", node.ID, err)
			}
		}
	}

	return nil
}
