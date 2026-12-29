// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

package profile

import (
	"math"
	"math/rand/v2"
	"reflect"
	"testing"
)

const ms = uint64(1_000_000)

func TestCoverJoinsAMergedRunAndLeavesAHole(t *testing.T) {
	e := []Entry{{At: 2 * ms, Count: 3, Stack: 5}, {At: 7 * ms, Count: 2, Stack: 5}, {At: 40 * ms, Count: 1, Stack: 5}}
	// Entries 0 and 1 have the same stack, so they may be the two ends of
	// one merged run of 3+2 samples: 4 intervals apart is expected, and 5
	// is no hole. Entries 1 and 2 are expected 2 apart and are 33: a hole,
	// so entry 1 covers one interval.
	want := []Run{{2 * ms, 7 * ms, 5, 3, false}, {7 * ms, 8 * ms, 5, 2, false}, {40 * ms, 41 * ms, 5, 1, false}}
	if got := Cover(e, ms); !reflect.DeepEqual(got, want) {
		t.Fatalf("Cover = %v\nwant    %v", got, want)
	}
}

func TestCoverOfDifferentStacks(t *testing.T) {
	e := []Entry{{At: 0, Count: 1, Stack: 1}, {At: 1 * ms, Count: 1, Stack: 2}, {At: 2 * ms, Count: 1, Stack: 1}, {At: 9 * ms, Count: 1, Stack: 1}}
	// 2 ms to 9 ms is 7 intervals against an expected 1: a hole.
	want := []Run{{0, 1 * ms, 1, 1, false}, {1 * ms, 2 * ms, 2, 1, false}, {2 * ms, 3 * ms, 1, 1, false}, {9 * ms, 10 * ms, 1, 1, false}}
	if got := Cover(e, ms); !reflect.DeepEqual(got, want) {
		t.Fatalf("Cover = %v\nwant    %v", got, want)
	}
}

// A long merged run of different stacks is a hole where the same distance
// between the ends of one merged run is not: the counts say how far apart
// its two entries may be.
func TestCoverTrustsADistanceOnlyAsFarAsTheCountsAllow(t *testing.T) {
	same := []Entry{{At: 0, Count: 331, Stack: 3}, {At: 660 * ms, Count: 330, Stack: 3}}
	if got := Cover(same, ms); got[0].End != 660*ms {
		t.Errorf("the two ends of a merged run of 661 samples: the first covers to %d, want to the second at 660 ms", got[0].End)
	}
	other := []Entry{{At: 0, Count: 331, Stack: 3}, {At: 660 * ms, Count: 330, Stack: 4}}
	if got := Cover(other, ms); got[0].End != 1*ms {
		t.Errorf("two different stacks 660 intervals apart: the first covers to %d, want one interval", got[0].End)
	}
	// Up to five times the expected distance is the cadence wandering.
	for _, tc := range []struct {
		gap  uint64
		hole bool
	}{{5 * ms, false}, {5*ms + 1, true}} {
		got := Cover([]Entry{{At: 0, Count: 1, Stack: 1}, {At: tc.gap, Count: 1, Stack: 2}}, ms)
		if hole := got[0].End != tc.gap; hole != tc.hole {
			t.Errorf("a gap of %d ns at an interval of 1 ms: hole %v, want %v", tc.gap, hole, tc.hole)
		}
	}
}

func TestCoverOfOneEntryAndOfNone(t *testing.T) {
	if got, want := Cover([]Entry{{At: 5 * ms, Count: 1, Stack: 0}}, ms), []Run{{5 * ms, 6 * ms, 0, 1, false}}; !reflect.DeepEqual(got, want) {
		t.Errorf("Cover of one entry = %v, want %v", got, want)
	}
	if got := Cover(nil, ms); len(got) != 0 {
		t.Errorf("Cover of nothing = %v", got)
	}
}

// A sample with no stack covers time like any other.
func TestCoverKeepsAnEntryWithNoStack(t *testing.T) {
	got := Cover([]Entry{{At: 0, Count: 1, Stack: NoStack}, {At: ms, Count: 1, Stack: 2}}, ms)
	if want := []Run{{0, ms, NoStack, 1, false}, {ms, 2 * ms, 2, 1, false}}; !reflect.DeepEqual(got, want) {
		t.Errorf("Cover = %v, want %v", got, want)
	}
}

// Two entries at one time: the first has no time to cover, and is left out.
// The end of x: a run stops there and does not wrap.
func TestCoverAtTheEdges(t *testing.T) {
	got := Cover([]Entry{{At: 3 * ms, Count: 1, Stack: 1}, {At: 3 * ms, Count: 1, Stack: 2}}, ms)
	if want := []Run{{3 * ms, 4 * ms, 2, 1, false}}; !reflect.DeepEqual(got, want) {
		t.Errorf("two entries at one time: %v, want %v", got, want)
	}
	const top = math.MaxUint64
	got = Cover([]Entry{{At: top - 10, Count: 1, Stack: 1}}, ms)
	if want := []Run{{top - 10, top, 1, 1, false}}; !reflect.DeepEqual(got, want) {
		t.Errorf("an entry at the end of x: %v, want %v", got, want)
	}
	if got := Cover([]Entry{{At: top, Count: 1, Stack: 1}}, ms); len(got) != 0 {
		t.Errorf("an entry at the very end of x: %v, want none", got)
	}
	// An interval of 0 is taken as 1, so nothing is empty.
	if got := Cover([]Entry{{At: 7, Count: 1, Stack: 1}}, 0); len(got) != 1 || got[0].End != 8 {
		t.Errorf("an interval of 0: %v, want [7, 8)", got)
	}
}

// For any entries in time order: a run for each entry that has time to
// cover, in order, none empty, none overlapping the next, each starting at
// its entry.
func TestCoverNeverOverlaps(t *testing.T) {
	rng := rand.New(rand.NewPCG(7, 11))
	for range 2000 {
		interval := 1 + rng.Uint64N(5000)
		n := rng.IntN(40)
		entries := make([]Entry, n)
		at := rng.Uint64N(1000)
		for i := range entries {
			entries[i] = Entry{At: at, Count: 1 + rng.Int32N(50), Stack: StackID(rng.IntN(3)) - 1}
			switch rng.IntN(4) {
			case 0: // the same time again
			case 1:
				at += rng.Uint64N(100 * interval)
			default:
				at += 1 + rng.Uint64N(3*interval)
			}
		}
		runs := Cover(entries, interval)
		want := 0
		for i, e := range entries {
			if i+1 < len(entries) && entries[i+1].At == e.At {
				continue
			}
			if want >= len(runs) {
				t.Fatalf("entries %v: %d runs, want more", entries, len(runs))
			}
			r := runs[want]
			if r.Start != e.At || r.Stack != e.Stack || r.Count != e.Count || r.End <= r.Start {
				t.Fatalf("entries %v: run %d is %v for the entry %v", entries, want, r, e)
			}
			if i+1 < len(entries) && r.End > entries[i+1].At {
				t.Fatalf("entries %v: run %v passes the next entry at %d", entries, r, entries[i+1].At)
			}
			want++
		}
		if len(runs) != want {
			t.Fatalf("entries %v: %d runs, want %d", entries, len(runs), want)
		}
	}
}
