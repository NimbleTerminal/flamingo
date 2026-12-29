// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

package profile

import (
	"math"
	"sort"
)

// Selection is what a merged view is of: a range of time and a set of
// threads. The whole profile is one selection among others (Everything).
type Selection struct {
	// Start and End are the range of time, [Start, End). A range that
	// ends no later than it starts holds nothing.
	Start, End uint64
	// Threads says of each of the profile's threads whether it is in, by
	// its index in Profile.Threads; a thread past its end is not. Nil is
	// every thread.
	Threads []bool
}

// Everything is the selection of a whole profile: all time, every thread.
func Everything() Selection { return Selection{End: math.MaxUint64} }

// Has reports whether a thread is in the selection, by its index in
// Profile.Threads.
func (s Selection) Has(thread int) bool {
	return s.Threads == nil || (thread >= 0 && thread < len(s.Threads) && s.Threads[thread])
}

// Filter says which of a selection's time counts. The zero Filter is all of
// it.
type Filter struct {
	// HideWaiting, when not nil, leaves out this grouping's waiting: the
	// time a profile measured its threads to be off a CPU, or of one that
	// did not, the time whose stack ends in a function on a list of names,
	// which is a guess (WaitingName).
	HideWaiting *Grouping
	// Focus, when not nil, keeps only the time that has a function
	// matching this search somewhere on its stack. Time with no stack has
	// none.
	Focus *Match
}

// Weights is a selection's time, stack by stack: what the merged tree, the
// function table and a function's callers and callees are all made from.
//
// The time is the time covered: what Cover's runs cover of the selection's
// range, on its threads. A run that crosses an edge of the range counts up
// to the edge. The holes that Cover leaves between samples too far apart
// are no run's, and count for nothing.
//
// The sums are not guarded against passing the end of uint64: a profile's
// time is in nanoseconds, of which that is 584 years.
type Weights struct {
	// Self is, for each StackID, the time in which that was the whole
	// stack: its node the last frame.
	Self []uint64
	// NoStack is the time of samples that have no stack.
	NoStack uint64
	// Total is all of it: the sum of Self, and NoStack.
	Total uint64
}

// Weigh returns the time of a selection that a filter counts, by stack.
// runs is each thread's, from Cover, in the order of p.Threads.
func Weigh(p *Profile, runs [][]Run, s Selection, f Filter) *Weights {
	w := &Weights{Self: make([]uint64, len(p.Stacks))}
	if s.End <= s.Start {
		return w
	}
	for thread, rs := range runs {
		if !s.Has(thread) {
			continue
		}
		// A thread's runs are in time order and do not overlap, so the
		// first that ends inside the range is found by halving.
		first := sort.Search(len(rs), func(i int) bool { return rs[i].End > s.Start })
		for _, r := range rs[first:] {
			if r.Start >= s.End {
				break
			}
			if f.HideWaiting != nil && f.HideWaiting.OfRun(p, r) == f.HideWaiting.Waiting {
				continue
			}
			if f.Focus != nil && !f.Focus.Stack(r.Stack) {
				continue
			}
			covered := min(r.End, s.End) - max(r.Start, s.Start)
			if r.Stack == NoStack {
				w.NoStack += covered
			} else {
				w.Self[r.Stack] += covered
			}
			w.Total += covered
		}
	}
	return w
}

// Filtered returns what a filter counts of the weights, as weights of their
// own: for weights that came from no runs, an untimed profile's.
func (w *Weights) Filtered(p *Profile, f Filter) *Weights {
	out := &Weights{Self: make([]uint64, len(w.Self))}
	if f.Focus == nil {
		out.NoStack = w.NoStack // which is not waiting, and matches no search
	}
	out.Total = out.NoStack
	for s, self := range w.Self {
		if self == 0 || (f.HideWaiting != nil && f.HideWaiting.OfStack(p, StackID(s)) == f.HideWaiting.Waiting) || (f.Focus != nil && !f.Focus.Stack(StackID(s))) {
			continue
		}
		out.Self[s] = self
		out.Total += self
	}
	return out
}

// Matched returns how much of the time has a function matching a search
// somewhere on its stack: what a Filter with that Focus would have kept.
// With no search, a nil m, it is all of the time.
func (w *Weights) Matched(m *Match) uint64 {
	if m == nil {
		return w.Total
	}
	matched := uint64(0)
	for s, self := range w.Self {
		if self > 0 && m.Stack(StackID(s)) {
			matched += self
		}
	}
	return matched
}

// Totals returns, for each StackID, the weight of everything whose stack
// begins with that stack's frames: its own, and that of every stack below
// it. It is the total of the stack's node in Merged.
func (w *Weights) Totals(p *Profile) []uint64 { return w.totals(p) }

// totals returns, for each StackID, the time in which the stack began with
// that node's frames: the node's own time and that of every stack below it.
func (w *Weights) totals(p *Profile) []uint64 {
	totals := make([]uint64, len(p.Stacks))
	copy(totals, w.Self)
	// A parent comes before its children, so from the end each node is
	// complete when it is added to its parent.
	for s := len(p.Stacks) - 1; s >= 0; s-- {
		if parent := p.Stacks[s].Parent; parent != NoStack {
			totals[parent] += totals[s]
		}
	}
	return totals
}
