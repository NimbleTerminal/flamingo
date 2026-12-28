// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

// Package profile is a recorded profile and what the pictures are made
// from: the time each sample covers, the groups that colour it, a thread's
// bars and flame boxes, and a search. It knows nothing of files, GPUs or
// terminals.
package profile

// FuncID indexes Profile.Funcs, and StackID Profile.Stacks.
type (
	FuncID  int32
	StackID int32
)

// NoStack is the stack of a sample that has none, and the parent of a root.
const NoStack StackID = -1

// Func is a function: its name, and where it is defined when that is known.
type Func struct {
	Name, File string
	Line       int // 0 when unknown
}

// StackNode is one frame of a stack, and with its parents the whole stack
// down to it.
type StackNode struct {
	Func   FuncID
	Parent StackID // NoStack at the root
	Depth  int32   // 0 at the root
}

// Entry is one row of a thread's samples: Count samples with one stack, the
// first of them at At.
type Entry struct {
	At    uint64 // ns from the profile's start
	Count int32  // samples it stands for, at least 1
	Stack StackID
}

// Thread is one thread's samples, in time order.
type Thread struct {
	PID, TID      int64
	Name, Process string
	Entries       []Entry
}

// Profile is a recorded profile.
type Profile struct {
	Interval uint64 // ns, the measured sampling interval, at least 1
	Funcs    []Func
	// Stacks is a prefix tree by function, shared by all threads: a stack
	// is a node, and its callers are the node's parents. A parent comes
	// before its children.
	Stacks  []StackNode
	Threads []Thread

	// index finds a node by its parent and function. It is made from
	// Stacks when first needed.
	index map[stackKey]StackID
}

type stackKey struct {
	parent StackID
	fn     FuncID
}

// Intern returns the node of f called from parent, making it if it is new.
func (p *Profile) Intern(parent StackID, f FuncID) StackID {
	if p.index == nil {
		p.index = make(map[stackKey]StackID, len(p.Stacks))
		for id, n := range p.Stacks {
			p.index[stackKey{n.Parent, n.Func}] = StackID(id)
		}
	}
	key := stackKey{parent, f}
	if id, ok := p.index[key]; ok {
		return id
	}
	depth := int32(0)
	if parent != NoStack {
		depth = p.Stacks[parent].Depth + 1
	}
	id := StackID(len(p.Stacks))
	p.Stacks = append(p.Stacks, StackNode{Func: f, Parent: parent, Depth: depth})
	p.index[key] = id
	return id
}

// Path returns the functions of s from the root to the leaf, or nil for
// NoStack.
func (p *Profile) Path(s StackID) []FuncID {
	if s == NoStack {
		return nil
	}
	path := make([]FuncID, p.Stacks[s].Depth+1)
	for ; s != NoStack; s = p.Stacks[s].Parent {
		path[p.Stacks[s].Depth] = p.Stacks[s].Func
	}
	return path
}

// At returns the ancestor of s at depth, s itself at its own depth, or
// NoStack if s is shallower than that.
func (p *Profile) At(s StackID, depth int32) StackID {
	if s == NoStack || depth < 0 || p.Stacks[s].Depth < depth {
		return NoStack
	}
	for p.Stacks[s].Depth > depth {
		s = p.Stacks[s].Parent
	}
	return s
}
