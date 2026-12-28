// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

package profile_test

import (
	"os"
	"reflect"
	"testing"
	"time"

	"nimbleterminal.dev/flamingo/internal/ffprofile"
	. "nimbleterminal.dev/flamingo/internal/profile"
)

const ms = uint64(1_000_000)

func load(t *testing.T, name string) (*Profile, [][]Run) {
	t.Helper()
	f, err := os.Open("../../testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	p, err := ffprofile.Read(f)
	if err != nil {
		t.Fatal(err)
	}
	runs := make([][]Run, len(p.Threads))
	for i, th := range p.Threads {
		runs[i] = Cover(th.Entries, p.Interval)
	}
	return p, runs
}

type namedBox struct {
	Name       string
	Depth      int32
	Start, End uint64
}

func named(p *Profile, boxes []Box) []namedBox {
	var out []namedBox
	for _, b := range boxes {
		out = append(out, namedBox{p.Funcs[b.Func].Name, b.Depth, b.Start, b.End})
	}
	return out
}

func TestBoxesOfSmall(t *testing.T) {
	p, runs := load(t, "small.json")
	want := []namedBox{{"main.main", 0, 0, 5 * ms}, {"main.work", 1, 0, 2 * ms}, {"main.work", 1, 3 * ms, 5 * ms}}
	if got := named(p, Boxes(p, runs[0])); !reflect.DeepEqual(got, want) {
		t.Errorf("thread 0 boxes %v\nwant           %v", got, want)
	}
	want = []namedBox{{"runtime.futex", 0, 2 * ms, 8 * ms}, {"runtime.futex", 0, 40 * ms, 41 * ms}}
	if got := named(p, Boxes(p, runs[1])); !reflect.DeepEqual(got, want) {
		t.Errorf("thread 1 boxes %v\nwant           %v", got, want)
	}
	if got := Boxes(p, runs[2]); len(got) != 0 {
		t.Errorf("the empty thread has boxes %v", got)
	}
}

func TestBarsOfSmall(t *testing.T) {
	p, runs := load(t, "small.json")
	g := NewGrouping(p, runs, 12)
	bars := Bars(p, runs[0], g, nil)
	if len(bars) != 1 || bars[0].Start != 0 || bars[0].End != 5*ms || g.Names[bars[0].Group] != "main" || !bars[0].Matched {
		t.Errorf("thread 0 bars %+v, want one matched bar of 0 to 5 ms in main (groups %v)", bars, g.Names)
	}
	want := []Bar{{Start: 2 * ms, End: 8 * ms, Group: g.Waiting, Matched: true}, {Start: 40 * ms, End: 41 * ms, Group: g.Waiting, Matched: true}}
	if got := Bars(p, runs[1], g, nil); !reflect.DeepEqual(got, want) {
		t.Errorf("thread 1 bars %+v, want %+v", got, want)
	}
	if got := Busy(runs[0], p, g); got != 5*ms {
		t.Errorf("thread 0 is busy %d ns, want 5 ms", got)
	}
	if got := Busy(runs[1], p, g); got != 0 {
		t.Errorf("thread 1 is busy %d ns, want none: it only waits", got)
	}
}

// A sample with no stack covers time, in the group other, and has no box.
func TestANullStackCoversTimeButMakesNoBox(t *testing.T) {
	p, runs := load(t, "small.json")
	none := []Run{{Start: 0, End: 3 * ms, Stack: NoStack, Count: 1}, {Start: 3 * ms, End: 4 * ms, Stack: NoStack, Count: 1}}
	g := NewGrouping(p, runs, 12)
	if got, want := Bars(p, none, g, nil), []Bar{{Start: 0, End: 4 * ms, Group: g.Other, Matched: true}}; !reflect.DeepEqual(got, want) {
		t.Errorf("bars %+v, want %+v", got, want)
	}
	if got := Boxes(p, none); len(got) != 0 {
		t.Errorf("boxes %v, want none", got)
	}
	if got := Busy(none, p, g); got != 4*ms {
		t.Errorf("busy %d ns, want 4 ms: not known to be waiting", got)
	}
	// Between two stacks it ends their boxes.
	s := p.Threads[0].Entries[0].Stack
	mixed := []Run{{Start: 0, End: ms, Stack: s}, {Start: ms, End: 2 * ms, Stack: NoStack}, {Start: 2 * ms, End: 3 * ms, Stack: s}}
	want := []namedBox{{"main.main", 0, 0, ms}, {"main.main", 0, 2 * ms, 3 * ms}, {"main.work", 1, 0, ms}, {"main.work", 1, 2 * ms, 3 * ms}}
	if got := named(p, Boxes(p, mixed)); !reflect.DeepEqual(got, want) {
		t.Errorf("boxes %v\nwant  %v", got, want)
	}
}

// What must hold of any profile's boxes and bars, on the slice of a real
// capture.
func TestBoxProperties(t *testing.T) {
	p, runs := load(t, "chronon-slice.json")
	checkBoxProperties(t, p, runs)
}

// The same of the whole capture the slice was cut from, where it is on disk
// (it is not committed).
func TestBoxPropertiesOfTheLocalCapture(t *testing.T) {
	if _, err := os.Stat("../../testdata/local/out.gecko"); err != nil {
		t.Skip("no testdata/local/out.gecko")
	}
	started := time.Now()
	p, runs := load(t, "local/out.gecko")
	loaded := time.Now()
	boxes, deepest := 0, 0
	for _, thread := range runs {
		b := Boxes(p, thread)
		boxes += len(b)
		deepest = max(deepest, Deepest(b))
	}
	t.Logf("read and covered in %v; %d boxes, %d deep, in %v", loaded.Sub(started), boxes, deepest, time.Since(loaded))
	checkBoxProperties(t, p, runs)
}

func checkBoxProperties(t *testing.T, p *Profile, runs [][]Run) {
	t.Helper()
	g := NewGrouping(p, runs, 12)
	for ti, thread := range runs {
		boxes := Boxes(p, thread)
		covered, stacked := uint64(0), uint64(0)
		for _, r := range thread {
			covered += r.End - r.Start
			if r.Stack != NoStack {
				stacked += r.End - r.Start
			}
		}
		if (stacked > 0) != (len(boxes) > 0) {
			t.Fatalf("thread %d has %d ns of runs with a stack and %d boxes", ti, stacked, len(boxes))
		}
		root := uint64(0)
		for i, b := range boxes {
			if b.End <= b.Start {
				t.Fatalf("thread %d: box %+v is empty", ti, b)
			}
			if i > 0 {
				prev := boxes[i-1]
				if prev.Depth > b.Depth || (prev.Depth == b.Depth && prev.End > b.Start) {
					t.Fatalf("thread %d: box %+v follows %+v: out of order or overlapping", ti, b, prev)
				}
				// Two boxes that touch at one depth are two functions,
				// or have two parents: or they would be one box.
			}
			if b.Depth == 0 {
				root += b.End - b.Start
				continue
			}
			parent, ok := BoxAt(boxes, b.Depth-1, b.Start)
			if !ok || parent.End < b.End {
				t.Fatalf("thread %d: box %+v does not lie within one box a level up (%+v, %v)", ti, b, parent, ok)
			}
		}
		if root != stacked {
			t.Errorf("thread %d: the boxes at depth 0 cover %d ns and the runs with a stack %d", ti, root, stacked)
		}
		// Every run's leaf is the deepest box at its start.
		for _, r := range thread {
			if r.Stack == NoStack {
				continue
			}
			leaf := p.Stacks[r.Stack]
			if b, ok := BoxAt(boxes, leaf.Depth, r.Start); !ok || b.Func != leaf.Func {
				t.Fatalf("thread %d: at %d depth %d the box is %+v (%v), want function %d", ti, r.Start, leaf.Depth, b, ok, leaf.Func)
			}
			if b, ok := BoxAt(boxes, leaf.Depth+1, r.Start); ok {
				t.Fatalf("thread %d: at %d there is a box %+v below the leaf", ti, r.Start, b)
			}
		}
		bars := Bars(p, thread, g, nil)
		total := uint64(0)
		for i, b := range bars {
			total += b.End - b.Start
			if b.End <= b.Start || (i > 0 && bars[i-1].End > b.Start) {
				t.Fatalf("thread %d: bar %+v is empty or overlaps the one before", ti, b)
			}
			if i > 0 && bars[i-1].End == b.Start && bars[i-1].Group == b.Group && bars[i-1].Matched == b.Matched {
				t.Fatalf("thread %d: bars %+v and %+v touch and are alike: they should be one", ti, bars[i-1], b)
			}
		}
		if total != covered {
			t.Errorf("thread %d: the bars cover %d ns and the runs %d", ti, total, covered)
		}
	}
}
