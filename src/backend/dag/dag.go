package dag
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
	mu       sync.RWMutex
	nodes    map[NodeID]Node
	edges    map[NodeID][]NodeID // node → its dependencies (predecessors)
	children map[NodeID][]NodeID // node → downstream dependents
}

// New returns an empty, valid DAG.
func New() *DAG {
	return &DAG{
		nodes:    make(map[NodeID]Node),
		edges:    make(map[NodeID][]NodeID),
		children: make(map[NodeID][]NodeID),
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
