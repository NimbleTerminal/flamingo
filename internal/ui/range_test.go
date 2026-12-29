// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

package ui

import (
	"reflect"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"nimbleterminal.dev/flamingo/internal/profile"
)

// [ puts the start of the range at the left edge of the screen and ] its end
// at the right edge. The title says what the range is, and a line over the
// picture shows where.
func TestTheBracketsMarkARangeAtTheScreensEdges(t *testing.T) {
	m := smallModel(t, 140, 13)
	if m.ranged || m.selection().Start != 0 || m.selection().End != 41*ms || m.selection().Threads != nil {
		t.Fatalf("to begin with the selection is %+v, want all of the profile", m.selection())
	}
	press(m, "+", "+") // 15.375 ms to 25.625 ms
	arrive(t, m)
	press(m, "[")
	if s := m.selection(); !m.ranged || s.Start != m.win.X0 || s.End != 41*ms {
		t.Errorf("after [: the selection is %+v, want from the screen's left edge, %d, to the profile's end", s, m.win.X0)
	}
	press(m, "]")
	if s := m.selection(); s.Start != m.win.X0 || s.End != m.win.X0+m.win.Span {
		t.Errorf("after ]: the selection is %+v, want what the window %+v shows", s, m.win)
	}
	if got := lines(m)[0]; !strings.Contains(got, "range 15.38 ms to 25.62 ms (10.25 ms)") {
		t.Errorf("the title is %q, want the range and its length", got)
	}
	// The ruler is a line of its own, over the whole picture here, and the
	// screen is still the terminal's.
	arrive(t, m)
	got := lines(m)
	if len(got) != 13 || m.headerRows() != headerRows+1 {
		t.Fatalf("%d lines with a header of %d, want 13 and %d", len(got), m.headerRows(), headerRows+1)
	}
	if ruler := got[headerRows]; ruler != strings.Repeat(" ", m.gutter)+strings.Repeat(rulerMark, m.geometry.Cells.X) {
		t.Errorf("the ruler is %q, want a line over all of the picture", ruler)
	}
	press(m, "-")
	arrive(t, m)
	if ruler := strings.TrimRight(lines(m)[headerRows], " "); strings.Count(ruler, rulerMark) < m.geometry.Cells.X/2-1 || strings.Count(ruler, rulerMark) > m.geometry.Cells.X/2+1 || !strings.HasPrefix(ruler, strings.Repeat(" ", m.gutter+m.geometry.Cells.X/4-1)) {
		t.Errorf("zoomed out the ruler is %q, want the middle half of the picture", ruler)
	}
	// A start past the end takes the end to the profile's, and an end
	// before the start the start.
	for range 20 {
		press(m, "right")
	}
	press(m, "+", "+", "[")
	if s := m.selection(); s.Start != m.win.X0 || s.End != 41*ms {
		t.Errorf("[ past the range's end: the selection is %+v", s)
	}
	for range 80 {
		press(m, "left")
	}
	press(m, "]")
	if s := m.selection(); s.Start != 0 || s.End != m.win.Span {
		t.Errorf("] before the range's start: the selection is %+v, want from the profile's start to the screen's right edge", s)
	}
	// It is kept on a flame chart, where the brackets work too.
	press(m, "enter")
	arrive(t, m)
	if !m.ranged || m.headerRows() != headerRows+1 || !strings.Contains(lines(m)[0], "range 0 ns to ") {
		t.Errorf("on a flame chart: ranged %v, header %d, title %q", m.ranged, m.headerRows(), lines(m)[0])
	}
	if s := m.selection(); !reflect.DeepEqual(s.Threads, []bool{true, false, false}) || s.End != m.win.Span {
		t.Errorf("on the first thread's flame chart the selection is %+v, want that thread and the range", s)
	}
	press(m, "esc")
	// All of the profile is no range.
	press(m, "0", "[", "]")
	if m.ranged || m.headerRows() != headerRows {
		t.Errorf("with all of the profile marked: ranged %v, header %d", m.ranged, m.headerRows())
	}
	// Esc takes the range away before the search.
	search(m, "main")
	press(m, "+", "[", "esc")
	if m.ranged || m.match == nil {
		t.Errorf("after Esc: ranged %v, search %v; want the range gone and the search kept", m.ranged, m.match)
	}
	press(m, "esc")
	if m.match != nil {
		t.Error("a second Esc kept the search")
	}
}

// A drag with the right button, or with Alt held, marks the range from the
// cell it began in to the cell it is at. A plain drag still moves the time.
func TestADragWithTheRightButtonMarksARange(t *testing.T) {
	m := smallModel(t, 140, 13)
	cell := func(x uint64) int { return m.gutter + cellAt(t, m, x) }
	for _, tc := range []struct {
		name string
		down tea.Mouse
	}{
		{"the right button", tea.Mouse{X: cell(10 * ms), Y: headerRows, Button: tea.MouseRight}},
		{"Alt and the left button", tea.Mouse{X: cell(10 * ms), Y: headerRows + 1, Button: tea.MouseLeft, Mod: tea.ModAlt}},
	} {
		press(m, "esc")
		win := m.win
		m.Update(tea.MouseClickMsg(tc.down))
		if m.ranged {
			t.Fatalf("%s: a press alone marked a range", tc.name)
		}
		to := tc.down
		to.X = cell(20 * ms)
		m.Update(tea.MouseMotionMsg(to))
		if s := m.selection(); !m.ranged || s.Start > 10*ms || s.Start < 9*ms || s.End <= 20*ms || s.End > 21*ms || m.win != win {
			t.Errorf("%s, from 10 ms to 20 ms: the selection is %+v at the window %+v; want that range, and the window as it was", tc.name, s, m.win)
		}
		to.X = cell(5 * ms) // back past where it began
		m.Update(tea.MouseMotionMsg(to))
		m.Update(tea.MouseReleaseMsg(to))
		if s := m.selection(); s.Start > 5*ms || s.Start < 4*ms || s.End <= 10*ms || s.End > 11*ms || m.screen != overviewScreen {
			t.Errorf("%s, back to 5 ms: the selection is %+v on screen %d; want 5 ms to 10 ms, on the overview", tc.name, s, m.screen)
		}
		// Released, a move marks no more.
		to.X = cell(30 * ms)
		m.Update(tea.MouseMotionMsg(tea.Mouse{X: to.X, Y: to.Y}))
		if s := m.selection(); s.End > 11*ms {
			t.Errorf("%s: a move after the release took the range to %+v", tc.name, s)
		}
	}
	// A click of the right button marks nothing and opens nothing.
	press(m, "esc")
	at := tea.Mouse{X: cell(10 * ms), Y: headerRows, Button: tea.MouseRight}
	m.Update(tea.MouseClickMsg(at))
	m.Update(tea.MouseReleaseMsg(at))
	if m.ranged || m.screen != overviewScreen {
		t.Errorf("a click of the right button: ranged %v, screen %d", m.ranged, m.screen)
	}
	// A plain drag moves the time and marks nothing.
	press(m, "+")
	arrive(t, m)
	win := m.win
	at = tea.Mouse{X: cell(20 * ms), Y: headerRows, Button: tea.MouseLeft}
	m.Update(tea.MouseClickMsg(at))
	at.X -= 10
	m.Update(tea.MouseMotionMsg(at))
	m.Update(tea.MouseReleaseMsg(at))
	if m.ranged || m.win == win {
		t.Errorf("a plain drag: ranged %v, window %+v", m.ranged, m.win)
	}
}

// Space marks the selected thread for the merged views, and a takes every
// mark away: with none marked they are of every thread.
func TestSpaceMarksAThread(t *testing.T) {
	m := fiveModel(t, 140, 13)
	press(m, "down", " ", "down", "down", " ")
	want := make([]bool, len(m.p.Threads))
	want[m.order[1]], want[m.order[3]] = true, true
	if s := m.selection(); !reflect.DeepEqual(s.Threads, want) {
		t.Errorf("the selection's threads are %v, want the second and fourth rows' %v", s.Threads, want)
	}
	got := lines(m)
	if !strings.Contains(got[0], "2 of 5 threads marked") {
		t.Errorf("the title is %q", got[0])
	}
	for row := range 5 {
		mark := string([]rune(got[headerRows+row])[m.gutter-1])
		if marked := row == 1 || row == 3; (mark == threadMark) != marked || (!marked && mark != " ") {
			t.Errorf("beside row %d is %q, marked %v", row, mark, marked)
		}
	}
	press(m, " ") // the fourth again
	want[m.order[3]] = false
	if s := m.selection(); !reflect.DeepEqual(s.Threads, want) || m.marked != 1 {
		t.Errorf("after space again the threads are %v", s.Threads)
	}
	press(m, "a")
	if s := m.selection(); s.Threads != nil || m.marked != 0 || strings.Contains(lines(m)[0], "marked") {
		t.Errorf("after a the threads are %v, and the title %q", s.Threads, lines(m)[0])
	}
	// A flame chart's selection is its thread, whatever is marked.
	press(m, " ", "up", "enter")
	if s := m.selection(); !s.Has(m.thread) || s.Has(m.order[3]) {
		t.Errorf("on a flame chart the selection's threads are %v, want thread %d alone", s.Threads, m.thread)
	}
	var none profile.Selection
	if reflect.DeepEqual(m.selection(), none) {
		t.Error("the selection is of nothing")
	}
}
