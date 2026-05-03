// Package dag implements the async reactive DAG of compute nodes that
// powers Refinery's execution model.
package dag

import (
	"fmt"
	"sync"
)

// NodeID uniquely identifies a node in the DAG.
type NodeID = string

// DAG is an acyclic directed graph of compute nodes.
// Edges represent data dependencies: an edge A→B means B depends on A's output.
// The DAG validates acyclicity on every mutation.
type DAG struct {
	mu         sync.RWMutex
	nodes      map[NodeID]Node
	edges      map[NodeID][]NodeID // node → its dependencies (predecessors)
	children   map[NodeID][]NodeID // node → downstream dependents
	dirtyNodes map[NodeID]bool     // nodes flagged as dirty
	staleNodes map[NodeID]bool     // nodes flagged as stale (transitively)
}

// New returns an empty, valid DAG.
func New() *DAG {
	return &DAG{
		nodes:      make(map[NodeID]Node),
		edges:      make(map[NodeID][]NodeID),
		children:   make(map[NodeID][]NodeID),
		dirtyNodes: make(map[NodeID]bool),
		staleNodes: make(map[NodeID]bool),
	}
}

// AddNode registers a node. Returns an error if a node with the same ID exists.
func (d *DAG) AddNode(n Node) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	id := n.ID()
	if _, ok := d.nodes[id]; ok {
		return fmt.Errorf("dag: node %q already exists", id)
	}
	d.nodes[id] = n
	if d.edges[id] == nil {
		d.edges[id] = nil
	}
	return nil
}

// AddEdge adds a dependency edge: `to` depends on `from`.
// Returns an error if the edge would create a cycle.
func (d *DAG) AddEdge(from, to NodeID) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if _, ok := d.nodes[from]; !ok {
		return fmt.Errorf("dag: node %q not found", from)
	}
	if _, ok := d.nodes[to]; !ok {
		return fmt.Errorf("dag: node %q not found", to)
	}

	d.edges[to] = append(d.edges[to], from)
	d.children[from] = append(d.children[from], to)

	if d.hasCycle() {
		// Roll back
		d.edges[to] = d.edges[to][:len(d.edges[to])-1]
		d.children[from] = d.children[from][:len(d.children[from])-1]
		return fmt.Errorf("dag: adding edge %s→%s would create a cycle", from, to)
	}
	return nil
}

// RemoveNode removes a node and all its incident edges.
func (d *DAG) RemoveNode(id NodeID) {
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.nodes, id)
	delete(d.edges, id)
	delete(d.children, id)
	for k, deps := range d.edges {
		filtered := deps[:0]
		for _, dep := range deps {
			if dep != id {
				filtered = append(filtered, dep)
			}
		}
		d.edges[k] = filtered
	}
}

// Node returns a node by ID.
func (d *DAG) Node(id NodeID) (Node, bool) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	n, ok := d.nodes[id]
	return n, ok
}

// TopologicalOrder returns all node IDs in a valid execution order (dependencies first).
func (d *DAG) TopologicalOrder() ([]NodeID, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.topoSort()
}

// Dependents returns the direct downstream nodes of id.
func (d *DAG) Dependents(id NodeID) []NodeID {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return append([]NodeID(nil), d.children[id]...)
}

// Dependencies returns the direct upstream nodes of id.
func (d *DAG) Dependencies(id NodeID) []NodeID {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return append([]NodeID(nil), d.edges[id]...)
}

// hasCycle uses DFS to detect cycles (must be called with lock held).
func (d *DAG) hasCycle() bool {
	visited := make(map[NodeID]bool)
	inStack := make(map[NodeID]bool)
	var dfs func(id NodeID) bool
	dfs = func(id NodeID) bool {
		visited[id] = true
		inStack[id] = true
		for _, dep := range d.edges[id] {
			if !visited[dep] {
				if dfs(dep) {
					return true
				}
			} else if inStack[dep] {
				return true
			}
		}
		inStack[id] = false
		return false
	}
	for id := range d.nodes {
		if !visited[id] {
			if dfs(id) {
				return true
			}
		}
	}
	return false
}

// topoSort returns nodes in topological order (Kahn's algorithm). Must hold read lock.
func (d *DAG) topoSort() ([]NodeID, error) {
	inDegree := make(map[NodeID]int, len(d.nodes))
	for id := range d.nodes {
		inDegree[id] = len(d.edges[id])
	}

	queue := make([]NodeID, 0)
	for id, deg := range inDegree {
		if deg == 0 {
			queue = append(queue, id)
		}
	}

	var order []NodeID
	for len(queue) > 0 {
		n := queue[0]
		queue = queue[1:]
		order = append(order, n)
		for _, child := range d.children[n] {
			inDegree[child]--
			if inDegree[child] == 0 {
				queue = append(queue, child)
			}
		}
	}

	if len(order) != len(d.nodes) {
		return nil, fmt.Errorf("dag: cycle detected during topological sort")
	}
	return order, nil
}

// RemoveEdge removes the dependency edge from→to.
func (d *DAG) RemoveEdge(from, to NodeID) {
	d.mu.Lock()
	defer d.mu.Unlock()
	deps := d.edges[to]
	filtered := make([]NodeID, 0, len(deps))
	for _, dep := range deps {
		if dep != from {
			filtered = append(filtered, dep)
		}
	}
	d.edges[to] = filtered

	ch := d.children[from]
	chFiltered := make([]NodeID, 0, len(ch))
	for _, child := range ch {
		if child != to {
			chFiltered = append(chFiltered, child)
		}
	}
	d.children[from] = chFiltered
}

// MarkDirty marks a node dirty and propagates stale state to all downstream nodes.
func (d *DAG) MarkDirty(id NodeID) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.dirtyNodes[id] = true
	d.propagateStale(id)
}

// propagateStale recursively marks all reachable downstream nodes stale.
// Must be called with the write lock held.
func (d *DAG) propagateStale(id NodeID) {
	for _, child := range d.children[id] {
		if !d.staleNodes[child] {
			d.staleNodes[child] = true
			d.propagateStale(child)
		}
	}
}

// IsDirty reports whether a node has been marked dirty.
func (d *DAG) IsDirty(id NodeID) bool {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.dirtyNodes[id]
}

// IsStale reports whether a node is transitively stale.
func (d *DAG) IsStale(id NodeID) bool {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.staleNodes[id]
}

// ClearState resets dirty and stale flags for a single node.
func (d *DAG) ClearState(id NodeID) {
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.dirtyNodes, id)
	delete(d.staleNodes, id)
}

// AllNodes returns a snapshot of all nodes in the DAG.
func (d *DAG) AllNodes() []Node {
	d.mu.RLock()
	defer d.mu.RUnlock()
	result := make([]Node, 0, len(d.nodes))
	for _, n := range d.nodes {
		result = append(result, n)
	}
	return result
}

// AllEdges returns all (from, to) dependency pairs in the DAG.
func (d *DAG) AllEdges() [][2]NodeID {
	d.mu.RLock()
	defer d.mu.RUnlock()
	var edges [][2]NodeID
	for to, deps := range d.edges {
		for _, from := range deps {
			edges = append(edges, [2]NodeID{from, to})
		}
	}
	return edges
}
