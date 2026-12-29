// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

package profile

import "sort"

// Bar is a stretch of a thread's row in the overview: the time [Start, End)
// in which its leaf function was of one group, and either matched the search
// or did not.
type Bar struct {
	Start, End uint64
	Group      GroupID
	Matched    bool
}

// Bars returns a thread's bars, in time order: each a run of the thread's
// runs that touch and have the same group and the same Matched. With no
// search, a nil m, everything is matched.
func Bars(p *Profile, runs []Run, g *Grouping, m *Match) []Bar {
	return BarsWhere(p, runs, g, m.Stack)
}

// BarsWhere is Bars with Matched said of each run's stack by lit: for a
// rule that is more than a search.
func BarsWhere(p *Profile, runs []Run, g *Grouping, lit func(StackID) bool) []Bar {
	var bars []Bar
	for _, r := range runs {
		b := Bar{Start: r.Start, End: r.End, Group: g.OfStack(p, r.Stack), Matched: lit(r.Stack)}
		if n := len(bars); n > 0 && bars[n-1].End == b.Start && bars[n-1].Group == b.Group && bars[n-1].Matched == b.Matched {
			bars[n-1].End = b.End
			continue
		}
		bars = append(bars, b)
	}
	return bars
}

// Busy returns the time a thread's runs cover outside the waiting group.
func Busy(runs []Run, p *Profile, g *Grouping) uint64 {
	busy := uint64(0)
	for _, r := range runs {
		if g.OfStack(p, r.Stack) != g.Waiting {
			busy += r.End - r.Start
		}
	}
	return busy
}

// RunAt returns the run that covers x, from runs in time order.
func RunAt(runs []Run, x uint64) (Run, bool) {
	i := sort.Search(len(runs), func(i int) bool { return runs[i].Start > x })
	if i == 0 || x >= runs[i-1].End {
		return Run{}, false
	}
	return runs[i-1], true
}
