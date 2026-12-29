// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

package profile

import "sort"

// NodeID indexes Tree.Nodes.
type NodeID int32

const (
	// NoNode is the parent of a tree's root.
	NoNode NodeID = -1
	// NoFunc is the function of a root that stands for every stack, and
	// not for a function.
	NoFunc FuncID = -1
)

// Node is a function at one place in a merged tree.
type Node struct {
	Func   FuncID // NoFunc at the root of Merged and of Inverted
	Parent NodeID // NoNode at the root
	// Depth is the row of the node's box: 0 for a root that is a function
	// and for the children of one that is not, which is itself at −1.
	Depth int32
	// Self is the time that goes no further than this node, and Total
	// that time and the totals of its children.
	Self, Total uint64
	// Children are the nodes below it: the heaviest first, and of those
	// as heavy the first by its function's name.
	Children []NodeID
	// Stack is the profile's stack that a node of Merged is, and NoStack
	// for its root and for the nodes of every other tree, which are of
	// many stacks.
	Stack StackID
}

// Tree is stacks merged by function: time added up over every stack that
// has the same functions from the tree's root to a node. Nodes[0] is the
// root, and a node comes after its parent.
type Tree struct {
	Nodes []Node
}

// Total returns the time of the whole tree: its root's.
func (t *Tree) Total() uint64 { return t.Nodes[0].Total }

// Merged returns the tree of w's stacks merged from the root: under its
// root, which is no function, the functions that threads began in, and
// under each function what it called. A node's own time is the time in
// which its function was the last of the stack, and the root's the time
// with no stack.
//
// A profile's stacks are a tree by function already, so this is the stacks
// that have time.
func Merged(p *Profile, w *Weights) *Tree {
	totals := w.totals(p)
	t := &Tree{Nodes: []Node{{Func: NoFunc, Parent: NoNode, Depth: -1, Self: w.NoStack, Total: w.Total, Stack: NoStack}}}
	nodes := make([]NodeID, len(p.Stacks))
	for s, n := range p.Stacks {
		nodes[s] = NoNode
		if totals[s] == 0 {
			continue
		}
		parent := NodeID(0)
		if n.Parent != NoStack {
			parent = nodes[n.Parent] // which has the time of s, and so a node
		}
		nodes[s] = t.add(Node{Func: n.Func, Parent: parent, Depth: n.Depth, Self: w.Self[s], Total: totals[s], Stack: StackID(s)})
	}
	t.sortChildren(p)
	return t
}

// Inverted returns the tree of w's stacks merged from the leaf: under its
// root, which is no function, the functions that stacks ended in, and under
// each function what called it. A node's own time is the time in which its
// function was the first of the stack, and the root's the time with no
// stack. Its total is Merged's.
func Inverted(p *Profile, w *Weights) *Tree {
	t := &Tree{Nodes: []Node{{Func: NoFunc, Parent: NoNode, Depth: -1, Self: w.NoStack, Total: w.Total, Stack: NoStack}}}
	children := map[childKey]NodeID{}
	for s, self := range w.Self {
		if self == 0 {
			continue
		}
		n := NodeID(0)
		for a := StackID(s); a != NoStack; a = p.Stacks[a].Parent {
			n = t.child(children, n, p.Stacks[a].Func)
			t.Nodes[n].Total += self
		}
		t.Nodes[n].Self += self
	}
	t.sortChildren(p)
	return t
}

// Callees returns what a function called, as a tree whose root is the
// function: for each of w's stacks that has f on it, the frames from f down
// to the leaf, merged from f. Where f is on a stack more than once, calling
// itself, it is the outermost f that is the root, and the others are among
// its callees. The root's total is the time f was on the stack, each
// stretch once: Functions' total for f.
func Callees(p *Profile, w *Weights, f FuncID) *Tree {
	totals := w.totals(p)
	t := &Tree{Nodes: []Node{{Func: f, Parent: NoNode, Stack: NoStack}}}
	children := map[childKey]NodeID{}
	nodes := make([]NodeID, len(p.Stacks))
	for s, n := range p.Stacks {
		nodes[s] = NoNode
		switch {
		case totals[s] == 0:
			continue
		case n.Parent != NoStack && nodes[n.Parent] != NoNode: // below an f
			nodes[s] = t.child(children, nodes[n.Parent], n.Func)
		case n.Func == f: // the outermost
			nodes[s] = 0
		default:
			continue
		}
		t.Nodes[nodes[s]].Self += w.Self[s]
	}
	// A node comes after its parent, so from the end each is complete
	// when it is added to its parent.
	for n := len(t.Nodes) - 1; n >= 0; n-- {
		t.Nodes[n].Total += t.Nodes[n].Self
		if parent := t.Nodes[n].Parent; parent != NoNode {
			t.Nodes[parent].Total += t.Nodes[n].Total
		}
	}
	t.sortChildren(p)
	return t
}

// Callers returns what called a function, as a tree whose root is the
// function: for each of w's stacks that has f on it, the frames from f up
// to the stack's root, merged from f, so that the root's children are what
// called f, and theirs what called them. Where f is on a stack more than
// once it is the outermost f that is the root, as for Callees, so f is not
// among its own callers. A node's own time is the time in which its
// function was the first of the stack. The root's total is Callees'.
func Callers(p *Profile, w *Weights, f FuncID) *Tree {
	totals := w.totals(p)
	t := &Tree{Nodes: []Node{{Func: f, Parent: NoNode, Stack: NoStack}}}
	children := map[childKey]NodeID{}
	below := make([]bool, len(p.Stacks)) // an f is on the stack, at the node or above it
	for s, n := range p.Stacks {
		above := n.Parent != NoStack && below[n.Parent]
		below[s] = above || n.Func == f
		if above || n.Func != f || totals[s] == 0 {
			continue
		}
		// The outermost f of every stack below this node.
		at := NodeID(0)
		t.Nodes[0].Total += totals[s]
		for a := n.Parent; a != NoStack; a = p.Stacks[a].Parent {
			at = t.child(children, at, p.Stacks[a].Func)
			t.Nodes[at].Total += totals[s]
		}
		t.Nodes[at].Self += totals[s]
	}
	t.sortChildren(p)
	return t
}

// childKey finds a node's child by its function.
type childKey struct {
	parent NodeID
	f      FuncID
}

// add adds a node under its parent, and returns it.
func (t *Tree) add(n Node) NodeID {
	id := NodeID(len(t.Nodes))
	t.Nodes = append(t.Nodes, n)
	t.Nodes[n.Parent].Children = append(t.Nodes[n.Parent].Children, id)
	return id
}

// child returns the child of parent that is the function f, making it if it
// is new.
func (t *Tree) child(children map[childKey]NodeID, parent NodeID, f FuncID) NodeID {
	key := childKey{parent, f}
	if id, ok := children[key]; ok {
		return id
	}
	id := t.add(Node{Func: f, Parent: parent, Depth: t.Nodes[parent].Depth + 1, Stack: NoStack})
	children[key] = id
	return id
}

// sortChildren puts every node's children in order: the heaviest first, of
// those as heavy the first by name, and of those of one name the first by
// FuncID.
func (t *Tree) sortChildren(p *Profile) {
	for n := range t.Nodes {
		children := t.Nodes[n].Children
		sort.Slice(children, func(i, j int) bool {
			a, b := t.Nodes[children[i]], t.Nodes[children[j]]
			if a.Total != b.Total {
				return a.Total > b.Total
			}
			if an, bn := p.Funcs[a.Func].Name, p.Funcs[b.Func].Name; an != bn {
				return an < bn
			}
			return a.Func < b.Func
		})
	}
}

// Boxes returns the tree laid out as a flame graph, in the units of its
// time: a node is a box at its depth, as wide as its total, inside its
// parent's box, and a node's children are side by side from where its box
// starts, the heaviest first. What is left of a box after its children is
// the node's own time. A root that is no function has no box, and its
// children are side by side from 0.
//
// The boxes are sorted as Boxes sorts a thread's, by depth and then by
// start, and nodes is the node of each.
func (t *Tree) Boxes() (boxes []Box, nodes []NodeID) {
	if t.Nodes[0].Total == 0 {
		return nil, nil
	}
	// Level by level, each level in the order of the one above: so by
	// depth, and within a depth by start.
	level, starts := []NodeID{0}, []uint64{0}
	if t.Nodes[0].Func == NoFunc {
		level, starts = t.below(level, starts)
	}
	for len(level) > 0 {
		for i, n := range level {
			node := t.Nodes[n]
			boxes = append(boxes, Box{Start: starts[i], End: starts[i] + node.Total, Depth: node.Depth, Func: node.Func})
		}
		nodes = append(nodes, level...)
		level, starts = t.below(level, starts)
	}
	return boxes, nodes
}

// below returns the children of a level of nodes that start at starts, and
// where each child starts.
func (t *Tree) below(level []NodeID, starts []uint64) (children []NodeID, at []uint64) {
	for i, n := range level {
		start := starts[i]
		for _, c := range t.Nodes[n].Children {
			children, at = append(children, c), append(at, start)
			start += t.Nodes[c].Total
		}
	}
	return children, at
}
