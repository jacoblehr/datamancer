package dag_test

import (
	"context"
	"testing"

	"refinery/src/backend/dag"
	"refinery/src/backend/domain"
)

// ── fakeStore ────────────────────────────────────────────────────────────────

type fakeStore struct {
	nodes map[string]*domain.Node
	edges []domain.Edge
}

func newFakeStore() *fakeStore {
	return &fakeStore{nodes: make(map[string]*domain.Node)}
}

func (f *fakeStore) SaveNode(n *domain.Node) error {
	f.nodes[n.ID] = n
	return nil
}
func (f *fakeStore) GetNode(id string) (*domain.Node, error) {
	n, ok := f.nodes[id]
	if !ok {
		return nil, nil
	}
	return n, nil
}
func (f *fakeStore) ListNodesByWorkflow(workflowID string) ([]*domain.Node, error) {
	var result []*domain.Node
	for _, n := range f.nodes {
		if n.WorkflowID == workflowID {
			result = append(result, n)
		}
	}
	return result, nil
}
func (f *fakeStore) UpdateNodeState(id string, state domain.NodeState) error {
	if n, ok := f.nodes[id]; ok {
		n.State = state
	}
	return nil
}
func (f *fakeStore) DeleteNode(id string) error {
	delete(f.nodes, id)
	return nil
}
func (f *fakeStore) SaveEdge(fromNodeID, toNodeID string, kind domain.EdgeKind) error {
	f.edges = append(f.edges, domain.Edge{FromNodeID: fromNodeID, ToNodeID: toNodeID, Kind: kind})
	return nil
}
func (f *fakeStore) DeleteEdge(fromNodeID, toNodeID string) error {
	var next []domain.Edge
	for _, e := range f.edges {
		if e.FromNodeID != fromNodeID || e.ToNodeID != toNodeID {
			next = append(next, e)
		}
	}
	f.edges = next
	return nil
}
func (f *fakeStore) ListEdgesByWorkflow(workflowID string) ([]domain.Edge, error) {
	nodeIDs := make(map[string]bool)
	for _, n := range f.nodes {
		if n.WorkflowID == workflowID {
			nodeIDs[n.ID] = true
		}
	}
	var result []domain.Edge
	for _, e := range f.edges {
		if nodeIDs[e.FromNodeID] && nodeIDs[e.ToNodeID] {
			result = append(result, e)
		}
	}
	return result, nil
}
func (f *fakeStore) SaveExecutionEvent(runID, eventType, payloadJSON string) error {
	return nil
}
func (f *fakeStore) ListExecutionEvents(runID string) ([]map[string]string, error) {
	return nil, nil
}

// ── helpers ──────────────────────────────────────────────────────────────────

func makeNode(id, workflowID string, state domain.NodeState) *domain.Node {
	return &domain.Node{
		ID:         id,
		WorkflowID: workflowID,
		Type:       domain.NodeTypeTransform,
		Name:       id,
		Runtime:    domain.RuntimeDuckDB,
		State:      state,
	}
}

// ── tests ────────────────────────────────────────────────────────────────────

func TestGetGraphEmpty(t *testing.T) {
	svc := dag.NewGraphService(newFakeStore())
	graph, err := svc.GetGraph(context.Background(), "wf1")
	if err != nil {
		t.Fatalf("GetGraph error: %v", err)
	}
	if len(graph.Nodes) != 0 {
		t.Errorf("expected 0 nodes, got %d", len(graph.Nodes))
	}
	if len(graph.Edges) != 0 {
		t.Errorf("expected 0 edges, got %d", len(graph.Edges))
	}
}

func TestGetGraphWithNodes(t *testing.T) {
	store := newFakeStore()
	store.SaveNode(makeNode("n1", "wf1", domain.NodeStateIdle))
	store.SaveNode(makeNode("n2", "wf1", domain.NodeStateIdle))
	store.SaveEdge("n1", "n2", domain.EdgeKindData)

	svc := dag.NewGraphService(store)
	graph, err := svc.GetGraph(context.Background(), "wf1")
	if err != nil {
		t.Fatalf("GetGraph error: %v", err)
	}
	if len(graph.Nodes) != 2 {
		t.Errorf("expected 2 nodes, got %d", len(graph.Nodes))
	}
	if len(graph.Edges) != 1 {
		t.Errorf("expected 1 edge, got %d", len(graph.Edges))
	}
}

func TestPlanSingleNode(t *testing.T) {
	store := newFakeStore()
	store.SaveNode(makeNode("n1", "wf1", domain.NodeStateIdle))

	svc := dag.NewGraphService(store)
	plan, err := svc.Plan(context.Background(), "wf1")
	if err != nil {
		t.Fatalf("Plan error: %v", err)
	}
	if len(plan.Steps) != 1 {
		t.Errorf("expected 1 step, got %d", len(plan.Steps))
	}
	if plan.Steps[0].Node.ID != "n1" {
		t.Errorf("expected step node id 'n1', got %q", plan.Steps[0].Node.ID)
	}
}

func TestPlanTopologicalOrder(t *testing.T) {
	store := newFakeStore()
	store.SaveNode(makeNode("n1", "wf1", domain.NodeStateIdle))
	store.SaveNode(makeNode("n2", "wf1", domain.NodeStateIdle))
	store.SaveNode(makeNode("n3", "wf1", domain.NodeStateIdle))
	store.SaveEdge("n1", "n2", domain.EdgeKindData)
	store.SaveEdge("n2", "n3", domain.EdgeKindData)

	svc := dag.NewGraphService(store)
	plan, err := svc.Plan(context.Background(), "wf1")
	if err != nil {
		t.Fatalf("Plan error: %v", err)
	}
	if len(plan.Steps) != 3 {
		t.Fatalf("expected 3 steps, got %d", len(plan.Steps))
	}
	// n1 must come before n2 which must come before n3
	idx := make(map[string]int)
	for i, s := range plan.Steps {
		idx[s.Node.ID] = i
	}
	if idx["n1"] >= idx["n2"] || idx["n2"] >= idx["n3"] {
		t.Errorf("wrong topological order: n1=%d n2=%d n3=%d", idx["n1"], idx["n2"], idx["n3"])
	}
}

func TestMarkNodeDirty(t *testing.T) {
	store := newFakeStore()
	n1 := makeNode("n1", "wf1", domain.NodeStateIdle)
	n2 := makeNode("n2", "wf1", domain.NodeStateIdle)
	store.SaveNode(n1)
	store.SaveNode(n2)
	store.SaveEdge("n1", "n2", domain.EdgeKindData)

	svc := dag.NewGraphService(store)
	err := svc.MarkNodeDirty(context.Background(), "n1")
	if err != nil {
		t.Fatalf("MarkNodeDirty error: %v", err)
	}
	// n1 should be dirty, n2 should be stale
	if n1.State != domain.NodeStateDirty {
		t.Errorf("expected n1 state=dirty, got %q", n1.State)
	}
	if n2.State != domain.NodeStateStale {
		t.Errorf("expected n2 state=stale, got %q", n2.State)
	}
}

func TestPlanCycleDetected(t *testing.T) {
	store := newFakeStore()
	store.SaveNode(makeNode("n1", "wf1", domain.NodeStateIdle))
	store.SaveNode(makeNode("n2", "wf1", domain.NodeStateIdle))
	store.SaveEdge("n1", "n2", domain.EdgeKindData)
	store.SaveEdge("n2", "n1", domain.EdgeKindData) // cycle

	svc := dag.NewGraphService(store)
	_, err := svc.Plan(context.Background(), "wf1")
	if err == nil {
		t.Error("expected error for cycle, got nil")
	}
}
