// SPDX-License-Identifier: GPL-3.0-only

package engine

import (
	"strings"

	"scampi.dev/scampi/internal/spec"
)

// stepNode represents a step in the dependency graph.
type stepNode struct {
	step        spec.Step
	idx         int
	requires    []*stepNode            // steps that must complete before this one
	requiresSet map[*stepNode]struct{} // O(1) dedup for addEdge
	requiredBy  []*stepNode            // steps that wait for this one
	pending     int                    // runtime counter for scheduling
}

// ordering classifies how a step participates in the step graph.
type ordering uint8

const (
	// orderWork orders against declared resources only.
	orderWork ordering = iota
	// orderJoin waits for preceding work, releases what follows.
	orderJoin
	// orderFence waits for everything before and blocks everything after.
	orderFence
)

// orderingOf picks a step's class. Declared resources win: a step that says
// what it touches is ordered by that and nothing else, which is how a user
// opts out of either conservative default.
func orderingOf(act spec.Step) ordering {
	if hasResources(act) {
		return orderWork
	}
	if _, ok := act.(spec.StepJoin); ok {
		return orderJoin
	}
	return orderFence
}

// hasResources returns true if the step declares any required or provided
// resources.
func hasResources(act spec.Step) bool {
	if r, ok := act.(spec.StepRequires); ok && len(r.Requires()) > 0 {
		return true
	}
	if p, ok := act.(spec.StepProvides); ok && len(p.Provides()) > 0 {
		return true
	}
	return false
}

// buildStepGraph constructs a dependency graph from steps based on their
// declared resource requirements and provisions. Independent steps (no
// resource overlap) run in parallel; dependent steps run in order.
func buildStepGraph(steps []spec.Step) []*stepNode {
	nodes := make([]*stepNode, len(steps))
	for i, act := range steps {
		nodes[i] = &stepNode{step: act, idx: i}
	}

	// Map provided resources to the step that provides them.
	producers := map[spec.Resource]*stepNode{}
	for _, n := range nodes {
		if p, ok := n.step.(spec.StepProvides); ok {
			for _, r := range p.Provides() {
				producers[r] = n
			}
		}
	}

	// For each step that requires a resource, depend on the provider.
	// For path resources, also add parent-directory edges (a provided path
	// /foo/bar implies /foo exists via MkdirAll semantics).
	for _, n := range nodes {
		if r, ok := n.step.(spec.StepRequires); ok {
			for _, in := range r.Requires() {
				if producer := producers[in]; producer != nil && producer != n {
					addEdge(producer, n)
				}
			}
		}
		if p, ok := n.step.(spec.StepProvides); ok {
			for _, out := range p.Provides() {
				if out.Kind == spec.ResourcePath {
					for r, producer := range producers {
						if producer != n && r.Kind == spec.ResourcePath &&
							strings.HasPrefix(out.Name, r.Name+"/") {
							addEdge(producer, n)
						}
					}
				}
			}
		}
	}

	// Fence and join edges
	// -----------------------------------------------------------------------------
	// A step that declares nothing cannot be reordered safely, so it fences:
	// nothing crosses it in either direction. A join fences one way only - it
	// waits for the work declared above it but releases what follows, so
	// peers with nothing between them still run concurrently.
	//
	// Instead of connecting every fence to every other node (O(n^2) edges),
	// consecutive fences chain and edges fan in/out to the neighboring work
	// nodes. Same execution order, O(n) edges.
	var lastFence *stepNode
	var workSinceFence []*stepNode
	var joinsSinceFence []*stepNode

	for _, n := range nodes {
		if lastFence != nil {
			addEdge(lastFence, n)
		}

		switch orderingOf(n.step) {
		case orderWork:
			workSinceFence = append(workSinceFence, n)

		case orderJoin:
			for _, p := range workSinceFence {
				addEdge(p, n)
			}
			joinsSinceFence = append(joinsSinceFence, n)

		case orderFence:
			for _, p := range workSinceFence {
				addEdge(p, n)
			}
			// Joins release what follows, but a fence is what follows
			// everything, so it still waits for them.
			for _, p := range joinsSinceFence {
				addEdge(p, n)
			}
			workSinceFence = workSinceFence[:0]
			joinsSinceFence = joinsSinceFence[:0]
			lastFence = n
		}
	}

	return nodes
}

// addEdge adds a dependency edge from -> to, skipping duplicates.
func addEdge(from, to *stepNode) {
	if to.requiresSet == nil {
		to.requiresSet = map[*stepNode]struct{}{}
	}
	if _, dup := to.requiresSet[from]; dup {
		return
	}
	to.requiresSet[from] = struct{}{}
	to.requires = append(to.requires, from)
	from.requiredBy = append(from.requiredBy, to)
}

// initStepPending sets pending counts based on unmet requirements.
func initStepPending(nodes []*stepNode) {
	for _, n := range nodes {
		n.pending = len(n.requires)
	}
}
