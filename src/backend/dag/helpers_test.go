package dag_test

import (
	"testing"

	"refinery/src/backend/dag"
)

// testDAG wraps dag.DAG and exposes convenience methods for tests.
type testDAG struct {
	d *dag.DAG
}

func newTestDAG(_ *testing.T) *testDAG {
	return &testDAG{d: dag.New()}
}

func (w *testDAG) MustAddNode(id, typ string) {
	if err := w.d.AddNode(&dag.BaseNode{NodeID: id, NodeType: typ}); err != nil {
		panic("MustAddNode: " + err.Error())
	}
}

func (w *testDAG) AddEdge(from, to string) error {
	return w.d.AddEdge(from, to)
}

func (w *testDAG) RemoveEdge(from, to string) {
	w.d.RemoveEdge(from, to)
}

func (w *testDAG) Dependencies(id string) []string {
	return w.d.Dependencies(id)
}

func (w *testDAG) Dependents(id string) []string {
	return w.d.Dependents(id)
}

func (w *testDAG) MarkDirty(id string) {
	w.d.MarkDirty(id)
}

func (w *testDAG) IsDirty(id string) bool {
	return w.d.IsDirty(id)
}

func (w *testDAG) IsStale(id string) bool {
	return w.d.IsStale(id)
}

func (w *testDAG) ClearState(id string) {
	w.d.ClearState(id)
}

func (w *testDAG) AllNodes() []dag.Node {
	return w.d.AllNodes()
}

func (w *testDAG) AllEdges() [][2]string {
	return w.d.AllEdges()
}

func (w *testDAG) TopologicalOrder() ([]string, error) {
	return w.d.TopologicalOrder()
}
