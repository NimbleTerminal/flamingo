// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// With a module named, everything outside it is dimmed on every screen, and
// m shows it all again. The title says which it is.
func TestAModuleDimsWhatIsOutsideIt(t *testing.T) {
	m, err := New(readProfile(t, "small.json"), "small.json")
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	m.SetModule("example.com/app") // of the small profile, only package main is the program's own
	m.Update(tea.WindowSizeMsg{Width: 160, Height: 13})
	arrive(t, m)
	dimmed := func() (n int) {
		for _, s := range spansNow(t, m) {
			if int(s.Layer) >= len(m.grouping.Names) {
				n++
			}
		}
		return n
	}
	if got := lines(m)[0]; !strings.Contains(got, "outside example.com/app dimmed") {
		t.Errorf("the title is %q, want it to say what is dimmed", got)
	}
	// The overview: the worker only waits, in the runtime.
	spans := spansNow(t, m)
	if dimmed() == 0 || dimmed() == len(spans) {
		t.Errorf("%d of the overview's %d spans are dimmed, want the worker's and not main's", dimmed(), len(spans))
	}
	for _, s := range spans {
		if (s.Y == 0) == (int(s.Layer) >= len(m.grouping.Names)) {
			t.Errorf("the span %+v: the first row is main's, lit, and the second the worker's, dimmed", s)
		}
	}
	// The merged graph, and the table.
	press(m, "f")
	if dimmed() != 1 {
		t.Errorf("%d of the graph's boxes are dimmed, want runtime.futex alone", dimmed())
	}
	press(m, "t")
	if !m.lit(m.funcs[1].Func) || m.lit(m.funcs[0].Func) {
		t.Errorf("of the table's rows, main.work is lit %v and runtime.futex %v", m.lit(m.funcs[1].Func), m.lit(m.funcs[0].Func))
	}
	// A search and the module together: what is lit is in both.
	search(m, "futex")
	if m.lit(m.funcs[0].Func) || m.lit(m.funcs[1].Func) {
		t.Error("with a search for futex and the module, something is lit")
	}
	press(m, "m")
	if !m.lit(m.funcs[0].Func) || strings.Contains(lines(m)[0], "dimmed") {
		t.Errorf("after m the match outside the module is lit %v, and the title %q", m.lit(m.funcs[0].Func), lines(m)[0])
	}
	// n on the overview goes through the search's matches, in the module
	// or not.
	press(m, "esc", "m", "n")
	if !strings.Contains(lines(m)[0], "match 1 of 2") {
		t.Errorf("with the module on, the title after n is %q", lines(m)[0])
	}
	// With no module named, m does nothing.
	plain := smallModel(t, 160, 13)
	request := plain.request
	press(plain, "m")
	if plain.request != request || strings.Contains(lines(plain)[0], "dimmed") {
		t.Error("m with no module named did something")
	}
}
