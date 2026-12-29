// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

package profile_test

import (
	"reflect"
	"testing"

	. "nimbleterminal.dev/flamingo/internal/profile"
)

// measuredProfile is one thread that works for 4 ms, in main.work, and then
// sits in runtime.futex for 4 ms. Its own record says it was off a CPU from
// 2 ms to 3 ms, in the middle of the work, and from 5 ms on: not the same
// as its functions' names would say.
func measuredProfile() *Profile {
	p := &Profile{Interval: ms, CPUMeasured: true, Funcs: []Func{{Name: "main.main"}, {Name: "main.work"}, {Name: "runtime.futex"}}}
	root := p.Intern(NoStack, 0)
	work, futex := p.Intern(root, 1), p.Intern(root, 2)
	th := Thread{TID: 1, Name: "t", OffCPU: []Stretch{{2 * ms, 3 * ms}, {5 * ms, 8 * ms}}}
	for i := range 8 {
		s := work
		if i >= 4 {
			s = futex
		}
		th.Entries = append(th.Entries, Entry{At: uint64(i) * ms, Count: 1, Stack: s})
	}
	p.Threads = []Thread{th}
	return p
}

// A thread's runs are cut where its record says it left a CPU or came back
// to one, and each piece says which it was.
func TestRunsAreCutWhereTheThreadLeftTheCPU(t *testing.T) {
	p := measuredProfile()
	var got []Run
	for _, r := range p.Runs(0) {
		// Whole samples only, to compare: pieces of one stack that touch.
		if n := len(got); n > 0 && got[n-1].End == r.Start && got[n-1].Stack == r.Stack && got[n-1].Off == r.Off {
			got[n-1].End = r.End
			continue
		}
		got = append(got, Run{Start: r.Start, End: r.End, Stack: r.Stack, Off: r.Off})
	}
	work, futex := StackID(1), StackID(2)
	want := []Run{
		{Start: 0, End: 2 * ms, Stack: work}, {Start: 2 * ms, End: 3 * ms, Stack: work, Off: true}, {Start: 3 * ms, End: 4 * ms, Stack: work},
		{Start: 4 * ms, End: 5 * ms, Stack: futex}, {Start: 5 * ms, End: 8 * ms, Stack: futex, Off: true},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("runs %+v\nwant %+v", got, want)
	}
	covered := uint64(0)
	for _, r := range p.Runs(0) {
		covered += r.End - r.Start
	}
	if covered != 8*ms {
		t.Errorf("the pieces cover %d ns, want the 8 ms the samples do", covered)
	}
	// A stretch that cuts a run in its middle, and stretches that touch
	// nothing.
	p.Threads[0].OffCPU = []Stretch{{ms / 2, ms/2 + 10}, {20 * ms, 30 * ms}}
	if runs := p.Runs(0); len(runs) != 10 || runs[1].Start != ms/2 || runs[1].End != ms/2+10 || !runs[1].Off || runs[0].Off || runs[2].Off || runs[2].End != ms {
		t.Errorf("with ten nanoseconds off the CPU in the first sample, the first runs are %+v", runs[:min(len(runs), 3)])
	}
	// A profile that did not measure it has its runs whole.
	p.CPUMeasured = false
	if runs := p.Runs(0); len(runs) != 8 || runs[0].Off {
		t.Errorf("of a profile that did not measure, %d runs, the first %+v", len(runs), runs[0])
	}
}

// Where the profile measured it, waiting is the time off a CPU and no guess:
// the group is called that, no function is in it by its name, and what is
// hidden or left out is the time, whatever function it was in.
func TestWaitingIsWhatTheProfileMeasured(t *testing.T) {
	p := measuredProfile()
	runs := [][]Run{p.Runs(0)}
	g := NewGrouping(p, runs, 12)
	if !g.Measured || g.WaitingLabel() != OffCPUName || g.Names[g.Waiting] != "off CPU" {
		t.Fatalf("the grouping is measured %v, and its waiting group is called %q", g.Measured, g.WaitingLabel())
	}
	if g.Of[2] == g.Waiting {
		t.Error("runtime.futex is in the waiting group by its name, in a profile that measured")
	}
	var bars []string
	for _, b := range Bars(p, runs[0], g, nil) {
		bars = append(bars, g.Names[b.Group])
	}
	if want := []string{"main", "off CPU", "main", "runtime", "off CPU"}; !reflect.DeepEqual(bars, want) {
		t.Errorf("the bars' groups are %v, want %v", bars, want)
	}
	if busy := Busy(runs[0], p, g); busy != 4*ms {
		t.Errorf("busy for %d ns, want the 4 ms on a CPU", busy)
	}
	all, on := Weigh(p, runs, Everything(), Filter{}), Weigh(p, runs, Everything(), Filter{HideWaiting: g})
	if all.Total != 8*ms || on.Total != 4*ms || on.Self[1] != 3*ms || on.Self[2] != ms {
		t.Errorf("%d ns in all and %d on a CPU, %d of it in main.work and %d in runtime.futex; want 8 ms, 4, 3 and 1", all.Total, on.Total, on.Self[1], on.Self[2])
	}
	// One that did not measure still guesses, and says so.
	p.CPUMeasured = false
	runs = [][]Run{p.Runs(0)}
	if g = NewGrouping(p, runs, 12); g.Measured || g.WaitingLabel() != WaitingName || g.Of[2] != g.Waiting {
		t.Errorf("of a profile that did not measure, the grouping is measured %v and calls waiting %q", g.Measured, g.WaitingLabel())
	}
}

func TestStretchesAt(t *testing.T) {
	s := []Stretch{{10, 20}, {30, 40}}
	for x, want := range map[uint64]bool{0: false, 10: true, 19: true, 20: false, 29: false, 30: true, 39: true, 40: false, 99: false} {
		if got := In(s, x); got != want {
			t.Errorf("In(%d) = %v, want %v", x, got, want)
		}
	}
	if got := Overlap(s, 15, 35); got != 10 {
		t.Errorf("15 to 35 overlaps the stretches for %d, want 10", got)
	}
	if In(nil, 5) || Overlap(nil, 0, 100) != 0 {
		t.Error("no stretches hold something")
	}
}
