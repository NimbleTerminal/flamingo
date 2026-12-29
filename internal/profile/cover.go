// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

package profile

import (
	"math"
	"sort"
)

// Run is the time one entry covers: [Start, End), which is never empty.
type Run struct {
	Start, End uint64
	Stack      StackID
	Count      int32
	// Off is whether the profile measured the thread to be off a CPU for
	// the run. It is set only by Profile.Runs, of a profile that measured.
	Off bool
}

// holeFactor is how many times the expected distance two neighbouring
// entries may be apart before the time between them is a hole.
const holeFactor = 5

// Cover returns the time each entry of a thread covers, in order. interval
// is the sampling interval.
//
// A profile says when each sample was taken, not how long it stands for. An
// entry covers the time to the next entry, unless there is a hole between
// them: then, and for the last entry, it covers one interval. A hole is
// where the thread was not sampled (it did not exist yet, or the capture
// kept only running threads), and must not be drawn as if it were.
//
// Two neighbours are expected one interval apart. But a writer may merge a
// run of samples with one stack into two entries, the first and the last,
// each with a count: neighbours with the same stack are expected as far
// apart as their counts allow, count + count − 1 intervals. There is a hole
// where the real distance is more than holeFactor times the expected one.
//
// An entry at the same time as the next has no time to cover and no run.
func Cover(entries []Entry, interval uint64) []Run {
	interval = max(interval, 1)
	runs := make([]Run, 0, len(entries))
	for i, e := range entries {
		end := e.At + interval
		if end < e.At {
			end = math.MaxUint64
		}
		if i+1 < len(entries) {
			next := entries[i+1]
			expected := uint64(1)
			if next.Stack == e.Stack {
				expected = uint64(max(int64(e.Count)+int64(next.Count)-1, 1))
			}
			// distance > holeFactor·expected·interval, without the
			// product, which may not fit.
			if distance := next.At - e.At; distance/interval < holeFactor*expected ||
				(distance/interval == holeFactor*expected && distance%interval == 0) {
				end = next.At
			}
			end = min(end, next.At)
		}
		if end > e.At {
			runs = append(runs, Run{Start: e.At, End: end, Stack: e.Stack, Count: e.Count})
		}
	}
	return runs
}

// Runs returns the time each entry of a thread covers, as Cover does, and
// for a profile that measured which threads were on a CPU, cut where the
// thread left one or came back: each piece is all on a CPU or all off it
// (Run.Off).
func (p *Profile) Runs(thread int) []Run {
	th := p.Threads[thread]
	runs := Cover(th.Entries, p.Interval)
	if !p.CPUMeasured || len(th.OffCPU) == 0 {
		return runs
	}
	out := make([]Run, 0, len(runs)+2*len(th.OffCPU))
	off := th.OffCPU
	for _, r := range runs {
		for r.Start < r.End {
			// The stretches that ended before the run are done with.
			for len(off) > 0 && off[0].End <= r.Start {
				off = off[1:]
			}
			piece := r
			switch {
			case len(off) == 0 || off[0].Start >= r.End:
			case off[0].Start > r.Start:
				piece.End = off[0].Start
			default:
				piece.End, piece.Off = min(r.End, off[0].End), true
			}
			out = append(out, piece)
			r.Start = piece.End
		}
	}
	return out
}

// In reports whether x is in one of the stretches, which are in time order
// and do not overlap.
func In(stretches []Stretch, x uint64) bool {
	i := sort.Search(len(stretches), func(i int) bool { return stretches[i].End > x })
	return i < len(stretches) && stretches[i].Start <= x
}

// Overlap returns how much of [start, end) is in the stretches.
func Overlap(stretches []Stretch, start, end uint64) uint64 {
	total := uint64(0)
	for i := sort.Search(len(stretches), func(i int) bool { return stretches[i].End > start }); i < len(stretches) && stretches[i].Start < end; i++ {
		total += min(stretches[i].End, end) - max(stretches[i].Start, start)
	}
	return total
}
