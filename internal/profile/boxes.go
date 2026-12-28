// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

package profile

import "sort"

// Box is one function at one depth of a thread's flame chart, for as long as
// it stays on the stack: over [Start, End).
type Box struct {
	Start, End uint64
	Depth      int32
	Func       FuncID
}

// Boxes returns a thread's flame boxes, sorted by depth and then by start.
//
// A box at a depth is a run of the thread's runs, each starting where the
// one before ends, whose stacks agree from the root down to that depth. The
// stacks are a tree by function, so a caller is one box while it calls
// different things from different lines. A run with no stack has no box, and
// ends the boxes before it.
func Boxes(p *Profile, runs []Run) []Box {
	var boxes []Box
	// open is the boxes not yet ended, one for each depth of the stack of
	// the run before: its node at that depth and where the box started.
	type opened struct {
		node  StackID
		start uint64
	}
	var open []opened
	var path []StackID // the new nodes of a run's stack, deepest first
	end := uint64(0)   // where the run before ended
	closeFrom := func(depth int) {
		for d := depth; d < len(open); d++ {
			boxes = append(boxes, Box{Start: open[d].start, End: end, Depth: int32(d), Func: p.Stacks[open[d].node].Func})
		}
		open = open[:depth]
	}
	for _, r := range runs {
		if r.Start != end {
			closeFrom(0)
		}
		// The depths the run shares with the run before: walk up from its
		// leaf to the first node that is open. A node is its whole stack,
		// so everything above a shared node is shared too.
		path = path[:0]
		shared := 0
		for s := r.Stack; s != NoStack; s = p.Stacks[s].Parent {
			if d := int(p.Stacks[s].Depth); d < len(open) && open[d].node == s {
				shared = d + 1
				break
			}
			path = append(path, s)
		}
		closeFrom(shared)
		for i := len(path) - 1; i >= 0; i-- {
			open = append(open, opened{node: path[i], start: r.Start})
		}
		end = r.End
	}
	closeFrom(0)
	// A depth's boxes were ended in time order.
	sort.SliceStable(boxes, func(i, j int) bool { return boxes[i].Depth < boxes[j].Depth })
	return boxes
}

// BoxAt returns the box at depth that holds x, from boxes as Boxes sorts
// them.
func BoxAt(boxes []Box, depth int32, x uint64) (Box, bool) {
	// The first box that is past (depth, x): the one before it may hold x.
	i := sort.Search(len(boxes), func(i int) bool {
		return boxes[i].Depth > depth || (boxes[i].Depth == depth && boxes[i].Start > x)
	})
	if i == 0 || boxes[i-1].Depth != depth || x >= boxes[i-1].End {
		return Box{}, false
	}
	return boxes[i-1], true
}

// Deepest returns the number of depths boxes has: one more than its last
// box's depth, and 0 for none.
func Deepest(boxes []Box) int {
	if len(boxes) == 0 {
		return 0
	}
	return int(boxes[len(boxes)-1].Depth) + 1
}
