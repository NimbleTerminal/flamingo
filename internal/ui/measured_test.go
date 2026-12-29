// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

package ui

import (
	"os"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"nimbleterminal.dev/flamingo/internal/ffprofile"
)

// The small profile as a Chronon that measures would write it. The thread
// main was off a CPU from 2 ms to 3 ms, while in main.main, held the GIL for
// its first 2 ms, and the collector ran from 1 ms to 1.5 ms. The worker was
// off a CPU throughout.
var measuredSmall = []string{
	`"name": "main", "isMainThread": true,`, `"name": "main", "isMainThread": true, "markers": {"length": 5,
		"startTime": [0, 2, 3, 0, 1], "endTime": [2, 3, 5, 2, 1.5],
		"data": [{"type": "OnCPU"}, {"type": "OffCPU"}, {"type": "OnCPU"}, {"type": "HasGIL"}, {"type": "GCCollecting"}]},`,
	`"name": "worker", "isMainThread": false,`, `"name": "worker", "isMainThread": false, "markers": {"length": 1,
		"startTime": [2], "endTime": [41], "data": [{"type": "OffCPU"}]},`,
}

// Where the profile measured which threads were on a CPU, waiting is that:
// the group is off CPU, with no guess in its name, and it is the time and
// not the function that decides.
func TestWaitingIsOffCPUWhereTheProfileMeasuredIt(t *testing.T) {
	m := smallModel(t, 200, 13, measuredSmall...)
	screen := strings.Join(lines(m), "\n")
	if !strings.Contains(screen, "■ off CPU") || strings.Contains(screen, "by name") {
		t.Errorf("the screen names waiting as a guess, or not as off CPU:\n%s", screen)
	}
	if got := lines(m)[1]; !strings.HasPrefix(got, "thread main 11  sampled 5.00 ms  off CPU 1.00 ms  has GIL 2.00 ms  GC collecting 500.0 µs") {
		t.Errorf("the line under the title is %q", got)
	}
	// What is under the mouse says what was measured then.
	for _, tc := range []struct {
		row  int
		x    uint64
		want string
	}{
		{0, ms / 2, "main.work  2 frames  on CPU, has GIL"},
		{0, ms + ms/4, "main.work  2 frames  on CPU, has GIL, GC collecting"},
		{0, 2*ms + ms/2, "main.main  1 frame  off CPU"},
		{0, 4 * ms, "main.work  2 frames  on CPU"},
		{1, 5 * ms, "runtime.futex  1 frame  off CPU"},
	} {
		if got := over(t, m, tc.row, tc.x); !strings.HasSuffix(got, tc.want) {
			t.Errorf("row %d at %d ns: %q, want it to end %q", tc.row, tc.x, got, tc.want)
		}
	}
	// The overview draws the millisecond off a CPU as waiting, though the
	// thread was in main.main, and hides it with the rest.
	waiting := 0
	for _, s := range spansNow(t, m) {
		if s.Y == 0 && s.Layer == uint16(m.grouping.Waiting) {
			waiting++
		}
	}
	if waiting != 1 || m.busy[0] != 4*ms || m.busy[1] != 0 {
		t.Errorf("%d stretches of the thread main are drawn as off CPU, and the threads are busy for %d ns and %d; want 1, 4 ms and none", waiting, m.busy[0], m.busy[1])
	}
	press(m, "?")
	if got := strings.Join(lines(m), "\n"); !strings.Contains(got, "hide or show off CPU") {
		t.Errorf("the keys do not say what w hides:\n%s", got)
	}
	press(m, "?", "w", "f")
	wantTitle(t, m, "without off CPU", "4.00 ms sampled without off CPU")
	wantBoxes(t, m, "without off CPU", "0 main.main 0-4", "1 main.work 0-4")
	press(m, "w")
	wantTitle(t, m, "with it", "12.00 ms sampled")
}

// The captures made with a Chronon that measures, where they are on disk
// (they are not committed): a Go program with two threads that spin, and a
// Python one with threads that spin, sleep and collect.
func TestTheLocalMeasuredCaptures(t *testing.T) {
	for _, name := range []string{"go-018.gecko", "py-018.gecko"} {
		f, err := os.Open("../../testdata/local/" + name)
		if err != nil {
			t.Skip("no testdata/local/" + name)
		}
		p, err := ffprofile.Read(f)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
		m, err := New(p, name)
		if err != nil {
			t.Fatal(err)
		}
		m.Update(tea.WindowSizeMsg{Width: 200, Height: 20})
		if !p.CPUMeasured || !m.grouping.Measured {
			t.Errorf("%s: the capture is not taken to have measured which threads were on a CPU", name)
		}
		busy, covered, gil, collecting := uint64(0), uint64(0), 0, 0
		for i, th := range p.Threads {
			busy, covered = busy+m.busy[i], covered+m.covered[i]
			gil, collecting = gil+len(th.HasGIL), collecting+len(th.Collecting)
		}
		t.Logf("%s: %d threads, on a CPU for %d ms of %d ms sampled, %d stretches with the GIL, %d of collecting", name, len(p.Threads), busy/ms, covered/ms, gil, collecting)
		if busy == 0 || busy >= covered || (strings.HasPrefix(name, "py") && (gil == 0 || collecting == 0)) {
			t.Errorf("%s: on a CPU for %d ns of %d, with %d stretches of the GIL and %d of collecting", name, busy, covered, gil, collecting)
		}
		m.Close()
	}
}
