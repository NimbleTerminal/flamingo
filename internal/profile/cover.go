// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

package profile

import "math"

// Run is the time one entry covers: [Start, End), which is never empty.
type Run struct {
	Start, End uint64
	Stack      StackID
	Count      int32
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
