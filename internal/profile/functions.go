// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

package profile

import "sort"

// FuncWeight is a function's time in a selection.
type FuncWeight struct {
	Func FuncID
	// Self is the time in which the function was the last of the stack.
	Self uint64
	// Total is the time in which it was anywhere on the stack. A stretch
	// of time counts once however many times the function is on the stack
	// then, so a function that calls itself has no more than there was.
	Total uint64
}

// Functions returns the function table of w: every function that is on a
// stack with time, the one with the largest total first, of those the one
// with the most time of its own, and of those the first by name.
func Functions(p *Profile, w *Weights) []FuncWeight {
	totals := w.totals(p)
	self, total := make([]uint64, len(p.Funcs)), make([]uint64, len(p.Funcs))

	// A node's total goes to its function unless the function is already
	// on the stack above it, which then has that time in its own total.
	// So the stacks are walked from their roots, with a count of how many
	// times each function is on the way down to the node in hand. A node's
	// children are found from a list of each node's first child and next
	// sibling: the stacks themselves only name parents.
	first, next := make([]StackID, len(p.Stacks)), make([]StackID, len(p.Stacks))
	roots := NoStack
	for s := len(p.Stacks) - 1; s >= 0; s-- {
		first[s] = NoStack
	}
	for s := len(p.Stacks) - 1; s >= 0; s-- {
		if totals[s] == 0 {
			continue
		}
		if parent := p.Stacks[s].Parent; parent == NoStack {
			next[s], roots = roots, StackID(s)
		} else {
			next[s], first[parent] = first[parent], StackID(s)
		}
	}
	onStack := make([]int32, len(p.Funcs))
	// path is the nodes from a root down to the one in hand, and after
	// each the sibling to go to once everything below it is done.
	type step struct{ node, then StackID }
	var path []step
	for s := roots; s != NoStack; {
		f := p.Stacks[s].Func
		self[f] += w.Self[s]
		if onStack[f] == 0 {
			total[f] += totals[s]
		}
		onStack[f]++
		path = append(path, step{s, next[s]})
		s = first[s]
		// With nothing below, back up to a node that has a sibling left.
		for s == NoStack && len(path) > 0 {
			done := path[len(path)-1]
			path = path[:len(path)-1]
			onStack[p.Stacks[done.node].Func]--
			s = done.then
		}
	}

	var table []FuncWeight
	for f := range p.Funcs {
		if total[f] > 0 {
			table = append(table, FuncWeight{Func: FuncID(f), Self: self[f], Total: total[f]})
		}
	}
	sort.Slice(table, func(i, j int) bool {
		a, b := table[i], table[j]
		switch {
		case a.Total != b.Total:
			return a.Total > b.Total
		case a.Self != b.Self:
			return a.Self > b.Self
		case p.Funcs[a.Func].Name != p.Funcs[b.Func].Name:
			return p.Funcs[a.Func].Name < p.Funcs[b.Func].Name
		}
		return a.Func < b.Func
	})
	return table
}
