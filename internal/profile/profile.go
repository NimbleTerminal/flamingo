// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

// Package profile is a recorded profile and what the pictures are made
// from: the time each sample covers, the groups that colour it, a thread's
// bars and flame boxes, and a search. It knows nothing of files, GPUs or
// terminals.
package profile

import (
	"strings"
	"unicode"
)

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

	// What the profile's own record says of the thread, where it has one:
	// the stretches of time in which it was off a CPU, held Python's GIL
	// or waited for it, and in which Python's collector ran. Each is in
	// time order, and its stretches do not overlap. They are what the
	// profiler measured at each sample, not a guess.
	OffCPU, HasGIL, WaitingForGIL, Collecting []Stretch
}

// Stretch is a stretch of time: [Start, End).
type Stretch struct{ Start, End uint64 }

// Profile is a recorded profile. It is timed, with threads of samples that
// each say when they were taken, or it is untimed, with measures: a file
// that says only how much each stack weighs has no time to draw along.
type Profile struct {
	Interval uint64 // ns, the measured sampling interval, at least 1; of a timed profile
	Funcs    []Func
	// Stacks is a prefix tree by function, shared by all threads: a stack
	// is a node, and its callers are the node's parents. A parent comes
	// before its children.
	Stacks  []StackNode
	Threads []Thread
	// CPUMeasured is whether the file records which threads were on a CPU
	// and when (Thread.OffCPU). Then waiting is the time it measured a
	// thread to be off one, and not a guess from the names of functions.
	CPUMeasured bool

	// Measures is set for a profile whose samples have no times: what the
	// file weighs its samples by, which for pprof is its sample types. It
	// is nil for a timed profile. Shown is the one to show first.
	Measures []Measure
	Shown    int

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

// Measure is one weighing of an untimed profile's samples: so many
// nanoseconds of CPU, bytes allocated, or samples counted. Samples with one
// stack are added up when the file is read: with no time and no thread to
// tell them apart, nothing is lost by it.
type Measure struct {
	// Name and Unit are the file's own: "cpu" and "nanoseconds",
	// "alloc_space" and "bytes", "samples" and "count".
	Name, Unit string
	// Self is, for each StackID, the weight of the samples whose whole
	// stack that is, and NoStack the weight of those with no stack.
	Self    []uint64
	NoStack uint64
}

// Timed reports whether the profile's samples say when they were taken. One
// that has measures does not.
func (p *Profile) Timed() bool { return len(p.Measures) == 0 }

// Weights returns the measure as weights of its own, which every merged
// view is made from.
func (m Measure) Weights() *Weights {
	w := &Weights{Self: append([]uint64(nil), m.Self...), NoStack: m.NoStack, Total: m.NoStack}
	for _, v := range w.Self {
		w.Total += v
	}
	return w
}

// CleanName returns a name from a file with its control characters
// replaced. A function's or a thread's name is the profiled program's, and
// is written to a terminal: a line break or an escape in one must not
// reach it.
func CleanName(s string) string {
	if strings.IndexFunc(s, unicode.IsControl) < 0 {
		return s
	}
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return unicode.ReplacementChar
		}
		return r
	}, s)
}
