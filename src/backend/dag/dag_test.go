package dag_test

import (
	"testing"

	"refinery/src/backend/domain"
)

// ── Domain type tests ─────────────────────────────────────────────────────────

func TestNodeTypeScriptTS(t *testing.T) {
	if string(domain.NodeTypeScriptTS) != "script_typescript" {
		t.Fatalf("expected script_typescript, got %q", domain.NodeTypeScriptTS)
	}
}

func TestNodeStateConstants(t *testing.T) {
	expected := []domain.NodeState{
		domain.NodeStateDraft, domain.NodeStateValidated, domain.NodeStatePlanned,
		domain.NodeStateQueued, domain.NodeStateSucceeded, domain.NodeStateCancelled,
		domain.NodeStateCommitted, domain.NodeStateSkipped,
	}
	for _, s := range expected {
		if s == "" {
			t.Fatal("empty node state constant")
		}
	}
}

// ── DAG extension tests ───────────────────────────────────────────────────────

// TestRemoveEdge verifies removing an edge disconnects nodes.
func TestRemoveEdge(t *testing.T) {
	d := newTestDAG(t)
	d.MustAddNode("a", "import")
	d.MustAddNode("b", "transform")
	if err := d.AddEdge("a", "b"); err != nil {
		t.Fatal(err)
	}
	d.RemoveEdge("a", "b")
	deps := d.Dependencies("b")
	if len(deps) != 0 {
		t.Fatalf("expected 0 deps after remove, got %d", len(deps))
	}
	children := d.Dependents("a")
	if len(children) != 0 {
		t.Fatalf("expected 0 children after remove, got %d", len(children))
	}
}

// TestMarkDirtyAndStale checks dirty/stale propagation.
func TestMarkDirtyAndStale(t *testing.T) {
	d := newTestDAG(t)
	d.MustAddNode("a", "import")
	d.MustAddNode("b", "transform")
	d.MustAddNode("c", "export")
	_ = d.AddEdge("a", "b")
	_ = d.AddEdge("b", "c")

	d.MarkDirty("b")

	if !d.IsDirty("b") {
		t.Fatal("expected b to be dirty")
	}
	if !d.IsStale("c") {
		t.Fatal("expected c to be stale (downstream of b)")
	}
	// a is upstream, not downstream — should NOT be dirty or stale
	if d.IsDirty("a") {
		t.Fatal("a should not be dirty")
	}
	if d.IsStale("a") {
		t.Fatal("a should not be stale")
	}
}

// TestMarkDirtyChain checks multi-hop stale propagation.
func TestMarkDirtyChain(t *testing.T) {
	d := newTestDAG(t)
	d.MustAddNode("a", "import")
	d.MustAddNode("b", "transform")
	d.MustAddNode("c", "transform")
	d.MustAddNode("e", "export")
	_ = d.AddEdge("a", "b")
	_ = d.AddEdge("b", "c")
	_ = d.AddEdge("c", "e")

	d.MarkDirty("a")

	if !d.IsDirty("a") {
		t.Fatal("a should be dirty")
	}
	for _, id := range []string{"b", "c", "e"} {
		if !d.IsStale(id) {
			t.Fatalf("expected %s to be stale", id)
		}
	}
}

// TestClearState verifies dirty/stale flags reset after clear.
func TestClearState(t *testing.T) {
	d := newTestDAG(t)
	d.MustAddNode("a", "import")
	d.MustAddNode("b", "transform")
	_ = d.AddEdge("a", "b")
	d.MarkDirty("a")
	d.ClearState("a")
	d.ClearState("b")
	if d.IsDirty("a") {
		t.Fatal("a should not be dirty after clear")
	}
	if d.IsStale("b") {
		t.Fatal("b should not be stale after clear")
	}
}

// TestAllNodes returns snapshot of all nodes.
func TestAllNodes(t *testing.T) {
	d := newTestDAG(t)
	d.MustAddNode("x", "import")
	d.MustAddNode("y", "import")
	all := d.AllNodes()
	if len(all) != 2 {
		t.Fatalf("expected 2, got %d", len(all))
	}
}

// TestAllEdges snapshot.
func TestAllEdges(t *testing.T) {
	d := newTestDAG(t)
	d.MustAddNode("a", "import")
	d.MustAddNode("b", "transform")
	d.MustAddNode("c", "export")
	_ = d.AddEdge("a", "b")
	_ = d.AddEdge("b", "c")
	edges := d.AllEdges()
	if len(edges) != 2 {
		t.Fatalf("expected 2 edges, got %d", len(edges))
	}
}

// TestCycleDetection verifies cycle detection still works with extensions.
func TestCycleDetection(t *testing.T) {
	d := newTestDAG(t)
	d.MustAddNode("a", "import")
	d.MustAddNode("b", "transform")
	_ = d.AddEdge("a", "b")
	if err := d.AddEdge("b", "a"); err == nil {
		t.Fatal("expected cycle error")
	}
}

// TestTopologicalOrder verifies dependency-first ordering.
func TestTopologicalOrder(t *testing.T) {
	d := newTestDAG(t)
	d.MustAddNode("a", "import")
	d.MustAddNode("b", "transform")
	d.MustAddNode("c", "export")
	_ = d.AddEdge("a", "b")
	_ = d.AddEdge("b", "c")
	order, err := d.TopologicalOrder()
	if err != nil {
		t.Fatal(err)
	}
	pos := make(map[string]int)
	for i, id := range order {
		pos[id] = i
	}
	if pos["a"] > pos["b"] || pos["b"] > pos["c"] {
		t.Fatalf("bad order: %v", order)
	}
}
