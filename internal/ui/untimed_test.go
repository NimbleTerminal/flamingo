// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

package ui

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"nimbleterminal.dev/flamingo/internal/folded"
	"nimbleterminal.dev/flamingo/internal/pprof"
	"nimbleterminal.dev/flamingo/internal/pprof/pproftest"
	"nimbleterminal.dev/flamingo/internal/profile"
)

// pprofModel is the program on the small pprof profile: 110 ms of CPU in 11
// samples, of which main.main has 100 ms, main.work 60 of them and
// runtime.futex 40, and an address with no function 10.
func pprofModel(t *testing.T, width, height int) *Model {
	t.Helper()
	p, err := pprof.Read(bytes.NewReader(pproftest.Small().Encode()))
	if err != nil {
		t.Fatal(err)
	}
	m, err := New(p, "cpu.pb.gz")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m.Close)
	m.Update(tea.WindowSizeMsg{Width: width, Height: height})
	arrive(t, m)
	return m
}

// A profile with no times opens on the merged graph of all of it, in the
// file's own unit, and says why it has no screens of time.
func TestAProfileWithNoTimesOpensOnTheMergedGraph(t *testing.T) {
	m := pprofModel(t, 160, 14)
	if m.screen != graphScreen || len(m.back) != 0 {
		t.Fatalf("it opens on screen %d with %d screens behind it", m.screen, len(m.back))
	}
	got := lines(m)
	if len(got) != 14 {
		t.Fatalf("%d lines in a terminal of 14", len(got))
	}
	wantTitle(t, m, "of the cpu", "cpu.pb.gz  merged flame graph  cpu (nanoseconds)  110.00 ms")
	if strings.Contains(got[0], "threads") || strings.Contains(got[0], "sampled") {
		t.Errorf("the title is %q, which speaks of threads or of sampled time", got[0])
	}
	if !strings.HasPrefix(got[2], "this file has no times: its samples are added up, and there is no overview and no flame chart  (2 of its 2 sample types: v for the next)") {
		t.Errorf("the line under the detail is %q, want it to say why there are no screens of time", got[2])
	}
	wantBoxes(t, m, "of the cpu", "0 main.main 0-100", "0 0x7f00dead 100-110", "1 main.work 0-60", "1 runtime.futex 60-100", "2 strings.Index 0-20")
	if !strings.HasPrefix(got[1], "main.main  /src/app/main.go  self 0 ns  total 100.00 ms  91% of the file") {
		t.Errorf("the line under the title is %q", got[1])
	}
	if last := got[len(got)-1]; strings.Contains(last, "esc back") || !strings.Contains(last, "v type") {
		t.Errorf("the keys are %q, want no way back and the key for the next sample type", last)
	}
	// There is nowhere to go back to, and no time to mark or move.
	request := m.request
	press(m, "esc", "[", "]", " ", "a", "+", "-", "backspace")
	if m.screen != graphScreen || m.ranged || m.marked != 0 || m.request != request {
		t.Errorf("after the keys of time: screen %d, ranged %v, %d marked, a new picture %v", m.screen, m.ranged, m.marked, m.request != request)
	}

	// v is the file's next sample type: counts, as the numbers they are.
	press(m, "v")
	wantTitle(t, m, "of the samples", "merged flame graph  samples (count)  11")
	wantBoxes(t, m, "of the samples", "0 main.main 0-0", "0 0x7f00dead 0-0", "1 main.work 0-0", "1 runtime.futex 0-0", "2 strings.Index 0-0")
	if b := m.boxes[0]; b.End-b.Start != 10 {
		t.Errorf("main.main is %d samples wide, want 10", b.End-b.Start)
	}
	if got := lines(m)[1]; !strings.HasPrefix(got, "main.main  /src/app/main.go  self 0  total 10  91% of the file") {
		t.Errorf("of the samples, the line under the title is %q", got)
	}
	press(m, "v")
	wantTitle(t, m, "of the cpu again", "cpu (nanoseconds)  110.00 ms")

	// Without waiting, by the same guess from names and with the same words.
	press(m, "w")
	wantTitle(t, m, "without waiting", "cpu (nanoseconds)  70.00 ms without waiting (by name)")
	press(m, "w")

	// The table, a search, and a function's callers and callees.
	press(m, "t")
	if row := strings.Join(strings.Fields(lines(m)[m.headerRows()+1]), " "); row != "▸ 40.00 ms 36% 60.00 ms 55% ■ main main.work" {
		t.Errorf("the table's first row is %q", row)
	}
	search(m, "futex")
	wantTitle(t, m, "searched", "/futex/  1 function  36% of the file")
	press(m, "c")
	wantTitle(t, m, "callers", "callers and callees  cpu (nanoseconds)  110.00 ms  of main.work")
	press(m, "esc", "f", "esc", "esc")
	if m.screen != graphScreen || len(m.back) != 0 {
		t.Errorf("after going back as far as it goes: screen %d with %d screens behind it", m.screen, len(m.back))
	}
}

// Folded stacks have one measure, of samples counted.
func TestFoldedStacksOnScreen(t *testing.T) {
	p, err := folded.Read(strings.NewReader("main;work;compute 42\nmain;work 8\nmain;wait;runtime.futex 100\n"))
	if err != nil {
		t.Fatal(err)
	}
	m, err := New(p, "out.folded")
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	m.Update(tea.WindowSizeMsg{Width: 140, Height: 14})
	arrive(t, m)
	wantTitle(t, m, "folded", "out.folded  merged flame graph  samples (count)  150")
	got := lines(m)
	if strings.Contains(got[2], "sample types") || strings.Contains(got[len(got)-1], "v type") || !strings.HasPrefix(got[2], "this file has no times") {
		t.Errorf("with one measure the screen is:\n%s", strings.Join(got, "\n"))
	}
	request := m.request
	press(m, "v")
	if m.request != request {
		t.Error("v with one measure asked for a new picture")
	}
}

// A file that weighs nothing has nothing to show, and one whose first
// measure weighs nothing opens on one that does.
func TestAnUntimedProfileOfNothing(t *testing.T) {
	empty := pproftest.Small()
	empty.Samples = nil
	p, err := pprof.Read(bytes.NewReader(empty.Encode()))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := New(p, "empty"); !errors.Is(err, ErrNoSamples) {
		t.Errorf("New on a profile of no samples = %v, want ErrNoSamples", err)
	}
	one := pproftest.Small()
	for i := range one.Samples {
		one.Samples[i].Values[1] = 0
	}
	if p, err = pprof.Read(bytes.NewReader(one.Encode())); err != nil {
		t.Fatal(err)
	}
	m, err := New(p, "counts")
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	if m.p.Measures[m.measure].Name != "samples" {
		t.Errorf("it opens on %s, which weighs nothing", m.p.Measures[m.measure].Name)
	}
}

// A weight is written as time only where the file's unit is one of time.
func TestAmountsAreInTheFilesUnit(t *testing.T) {
	m := pprofModel(t, 100, 13)
	for _, tc := range []struct {
		unit string
		v    uint64
		want string
	}{
		{"nanoseconds", 1_500_000, "1.50 ms"}, {"microseconds", 1_500, "1.50 ms"}, {"milliseconds", 1500, "1.500 s"}, {"seconds", 90, "1.5 min"},
		{"seconds", 1 << 62, "307445734.6 min"}, // more than a clock of nanoseconds holds: its most
		{"bytes", 512, "512 B"}, {"bytes", 1536, "1.5 KiB"}, {"bytes", 5 << 20, "5.00 MiB"}, {"bytes", 3 << 30, "3.00 GiB"},
		{"count", 1_500_000, "1500000"}, {"objects", 7, "7"}, {"", 7, "7"}, {"Nanoseconds", 2000, "2.0 µs"},
	} {
		m.p.Measures = []profile.Measure{{Name: "x", Unit: tc.unit}}
		m.measure = 0
		if got := m.amount(tc.v); got != tc.want {
			t.Errorf("%d %s is written %q, want %q", tc.v, tc.unit, got, tc.want)
		}
	}
}
