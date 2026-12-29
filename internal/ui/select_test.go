// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"nimbleterminal.dev/flamingo/internal/profile"
	"nimbleterminal.dev/flamingo/internal/view"
)

// fiveModel is the program on five threads, the small profile's two and
// three more that wait, in a terminal of width by height cells.
func fiveModel(t *testing.T, width, height int) *Model {
	t.Helper()
	p := readProfile(t, "small.json")
	for i := range 3 {
		p.Threads = append(p.Threads, profile.Thread{TID: int64(100 + i), Name: "more", Entries: p.Threads[1].Entries})
	}
	m, err := New(p, "five")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m.Close)
	m.Update(tea.WindowSizeMsg{Width: width, Height: height})
	arrive(t, m)
	return m
}

// The arrows move the selected thread, and the rows scroll only as far as
// keeps it on screen.
func TestTheArrowsSelectAThreadAndTheRowsFollow(t *testing.T) {
	m := smallModel(t, 100, 13) // 10 rows of picture, 2 threads
	request := m.request
	press(m, "down", "j", "pgdown")
	if m.sel != 1 || m.top != 0 || m.request != request {
		t.Errorf("down past the last of two threads in ten rows: row %d selected from row %d, a new picture asked for %v; want row 1, from 0, and none", m.sel, m.top, m.request != request)
	}

	m = fiveModel(t, 100, 5) // two rows of picture
	for _, step := range []struct {
		keys     []string
		sel, top int
	}{
		{[]string{"down"}, 1, 0}, // it was on screen
		{[]string{"j"}, 2, 1},    // and now the rows follow
		{[]string{"j", "j", "j", "j"}, 4, 3},
		{[]string{"pgup"}, 2, 2},
		{[]string{"k", "up", "up"}, 0, 0},
		{[]string{"pgdown", "pgdown"}, 4, 3},
		{[]string{"up"}, 3, 3},
	} {
		press(m, step.keys...)
		if m.sel != step.sel || m.top != step.top {
			t.Errorf("after %v: row %d selected from row %d, want row %d from %d", step.keys, m.sel, m.top, step.sel, step.top)
		}
	}
	// A taller terminal shows them all: nothing is left scrolled off.
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 20})
	if m.top != 0 || m.sel != 3 {
		t.Errorf("after the terminal grew: row %d selected from row %d, want 3 from 0", m.sel, m.top)
	}
	// And a shorter one scrolls to the selection.
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 4})
	if m.top != 3 {
		t.Errorf("in one row of picture the first row is %d, want the selected one, 3", m.top)
	}
}

// Enter opens the selected thread, wherever the mouse is.
func TestEnterOpensTheSelectedThread(t *testing.T) {
	m := smallModel(t, 100, 13)
	press(m, "enter") // nothing has been selected: the first row is
	if m.screen != flameScreen || m.thread != m.order[0] {
		t.Errorf("Enter at the start: screen %d thread %d, want the first row's thread", m.screen, m.thread)
	}
	press(m, "esc")
	arrive(t, m)
	m.Update(tea.MouseMotionMsg{X: m.gutter + 1, Y: headerRows + 1}) // the mouse is over the second row
	press(m, "enter")
	if m.screen != flameScreen || m.thread != m.order[0] {
		t.Errorf("Enter with the mouse over another row: screen %d thread %d, want the selected row's thread", m.screen, m.thread)
	}
	press(m, "esc")
	arrive(t, m)
	press(m, "down", "enter")
	if m.screen != flameScreen || m.thread != m.order[1] {
		t.Errorf("down, Enter: screen %d thread %d, want the second row's thread", m.screen, m.thread)
	}
	press(m, "esc")
	if m.screen != overviewScreen || m.sel != 1 {
		t.Errorf("back on the overview row %d is selected, want the one that was opened, 1", m.sel)
	}
}

// The selected thread's name is marked, and where a terminal is too narrow
// for names the mark alone is left of its row.
func TestTheSelectedThreadIsMarked(t *testing.T) {
	m := smallModel(t, 100, 13)
	if _, selected := m.gutterLabels(); selected != 0 {
		t.Errorf("the gutter marks row %d, want the first", selected)
	}
	press(m, "down")
	if _, selected := m.gutterLabels(); selected != 1 {
		t.Errorf("after down the gutter marks row %d, want 1", selected)
	}
	if got := lines(m); !strings.HasPrefix(got[2], "  main 11 ") || !strings.HasPrefix(got[3], "worker 12 ") {
		t.Errorf("the rows start %q and %q, want the names as they were", got[2][:12], got[3][:12])
	}

	narrow := smallModel(t, 40, 13)
	if narrow.gutter != 2 || narrow.geometry.Cells.X != 38 {
		t.Errorf("a narrow terminal has a gutter of %d and a picture of %d cells, want 2 and 38", narrow.gutter, narrow.geometry.Cells.X)
	}
	press(narrow, "down")
	if got := lines(narrow); !strings.HasPrefix(got[2], "  ") || !strings.HasPrefix(got[3], view.SelectedMark+" ") {
		t.Errorf("the rows start %q and %q, want the mark beside the second", []rune(got[2])[:2], []rune(got[3])[:2])
	}
	// A terminal with no room for the mark and a picture has no gutter.
	tiny := smallModel(t, view.MinCols+1, 13)
	if tiny.gutter != 0 || tiny.tooSmall() {
		t.Errorf("a terminal of %d cells has a gutter of %d, too small %v; want no gutter and a picture", view.MinCols+1, tiny.gutter, tiny.tooSmall())
	}
}

// The line under the title says what is selected until the mouse is over the
// picture, and again once a key moves the selection.
func TestTheDetailLineDescribesTheSelection(t *testing.T) {
	m := smallModel(t, 100, 13)
	if got := lines(m)[1]; !strings.HasPrefix(got, "thread main 11  sampled 5.00 ms  waiting (by name) 0 ns  ") {
		t.Errorf("with no mouse the line under the title is %q, want the selected thread", got)
	}
	over(t, m, 1, 5*ms)
	if got := lines(m)[1]; !strings.HasPrefix(got, "thread worker 12  ") || !strings.Contains(got, "runtime.futex") || strings.Contains(got, "sampled") {
		t.Errorf("with the mouse over the second row the line is %q", got)
	}
	press(m, "down")
	if got := lines(m)[1]; !strings.HasPrefix(got, "thread worker 12  sampled 7.00 ms  waiting (by name) 7.00 ms  ") {
		t.Errorf("after down the line is %q, want the selected thread though the mouse has not moved", got)
	}
	m.Update(tea.MouseMotionMsg{X: m.gutter + cellAt(t, m, ms/2), Y: headerRows})
	if got := lines(m)[1]; !strings.HasPrefix(got, "thread main 11  ") || !strings.Contains(got, "main.work") {
		t.Errorf("after the mouse moved the line is %q, want what is under it", got)
	}
}

// A click on a thread's name selects it and opens nothing; a click on its
// row of the picture selects and opens it.
func TestAClickSelectsAThread(t *testing.T) {
	m := smallModel(t, 100, 13)
	name := tea.Mouse{X: 3, Y: headerRows + 1, Button: tea.MouseLeft}
	m.Update(tea.MouseClickMsg(name))
	m.Update(tea.MouseReleaseMsg(name))
	if m.screen != overviewScreen || m.sel != 1 {
		t.Errorf("a click on the second name: screen %d, row %d selected; want the overview and row 1", m.screen, m.sel)
	}
	for _, miss := range []tea.Mouse{
		{X: 3, Y: headerRows + 5, Button: tea.MouseLeft}, // no thread there
		{X: 3, Y: headerRows, Button: tea.MouseRight},
		{X: 3, Y: 0, Button: tea.MouseLeft},
	} {
		m.Update(tea.MouseClickMsg(miss))
		m.Update(tea.MouseReleaseMsg(miss))
		if m.sel != 1 {
			t.Fatalf("a click at %+v selected row %d", miss, m.sel)
		}
	}
	row := tea.Mouse{X: m.gutter + 20, Y: headerRows, Button: tea.MouseLeft}
	m.Update(tea.MouseClickMsg(row))
	m.Update(tea.MouseReleaseMsg(row))
	if m.screen != flameScreen || m.thread != m.order[0] || m.sel != 0 {
		t.Errorf("a click on the first row: screen %d thread %d, row %d selected; want its flame chart and row 0", m.screen, m.thread, m.sel)
	}
}

// selected is the name and the start of the selected box, or "" for none.
func selected(m *Model) (string, uint64) {
	if m.selBox < 0 {
		return "", 0
	}
	b := m.boxes[m.selBox]
	return m.p.Funcs[b.Func].Name, b.Start
}

// The main thread of the small profile: main.main for 5 ms, and under it
// main.work for the first 2 ms and the last 2.
func TestTheKeysMoveTheSelectedBox(t *testing.T) {
	m := smallModel(t, 100, 13)
	open(t, m, 0)
	if name, _ := selected(m); name != "main.main" {
		t.Fatalf("a thread opens with %q selected, want its root, main.main", name)
	}
	if got := lines(m)[1]; !strings.HasPrefix(got, "main.main  main.go:9  5.00 ms  depth 0") {
		t.Errorf("the line under the title is %q, want the selected box", got)
	}
	for _, step := range []struct {
		key   string
		name  string
		start uint64
	}{
		{"down", "main.work", 0}, // the callee at the time the selection is at
		{".", "main.work", 3 * ms},
		{".", "main.work", 3 * ms}, // there is none after it
		{"up", "main.main", 0},
		{"up", "main.main", 0},     // nor a caller of the root
		{"j", "main.work", 3 * ms}, // down again, where it came from
		{",", "main.work", 0},
		{",", "main.work", 0},
		{"k", "main.main", 0},
		{"pgdown", "main.work", 0},
		{"pgup", "main.main", 0},
	} {
		press(m, step.key)
		if name, start := selected(m); name != step.name || start != step.start {
			t.Errorf("after %q: %s from %d ns is selected, want %s from %d", step.key, name, start, step.name, step.start)
		}
	}
	if got := lines(m)[1]; !strings.HasPrefix(got, "main.main  main.go:9") {
		t.Errorf("the line under the title is %q, want the selected box", got)
	}
}

// Down from a box with no callee at the time the selection is at goes to
// the nearest box of the next depth that is on screen.
func TestDownGoesToTheNearestBoxOfTheNextDepth(t *testing.T) {
	m := smallModel(t, 100, 13)
	open(t, m, 0)
	request := m.request
	at := tea.Mouse{X: m.gutter + cellAt(t, m, 2*ms+ms/4), Y: headerRows, Button: tea.MouseLeft}
	m.Update(tea.MouseClickMsg(at)) // main.main, where it calls nothing
	m.Update(tea.MouseReleaseMsg(at))
	if name, _ := selected(m); name != "main.main" || m.request != request {
		t.Fatalf("a click on the root selected %q and asked for a new picture %v; want main.main and none", name, m.request != request)
	}
	press(m, "down")
	if name, start := selected(m); name != "main.work" || start != 0 {
		t.Errorf("down at 2.25 ms: %s from %d ns, want the main.work that ended a quarter of a millisecond before", name, start)
	}
	at.X, at.Y = m.gutter+cellAt(t, m, 4*ms), headerRows+1
	m.Update(tea.MouseClickMsg(at))
	m.Update(tea.MouseReleaseMsg(at))
	if name, start := selected(m); name != "main.work" || start != 3*ms {
		t.Errorf("a click on the second main.work selected %s from %d ns", name, start)
	}
	// A click where there is no box leaves the selection.
	at.X = m.gutter + cellAt(t, m, 2*ms+ms/2)
	m.Update(tea.MouseClickMsg(at))
	m.Update(tea.MouseReleaseMsg(at))
	if name, start := selected(m); name != "main.work" || start != 3*ms {
		t.Errorf("a click on no box selected %s from %d ns", name, start)
	}
}

// The selected box's name is marked, and a box too narrow for a name has
// the mark alone. The depth beside it is always written.
func TestTheSelectedBoxIsMarked(t *testing.T) {
	m := smallModel(t, 100, 13)
	open(t, m, 0)
	marked := func() (out []view.Text) {
		for _, tx := range m.texts {
			if tx.Selected {
				out = append(out, tx)
			}
		}
		return out
	}
	if got := marked(); len(got) != 1 || got[0].S != "main.main" || got[0].Row != 0 {
		t.Fatalf("the marked names are %+v, want main.main on the first row", got)
	}
	press(m, "down")
	got := marked()
	if len(got) != 1 || got[0].S != "main.work" || got[0].Row != 1 || got[0].Col != 0 {
		t.Fatalf("after down the marked names are %+v, want the first main.work", got)
	}
	if labels, sel := m.gutterLabels(); sel != 1 || labels[1] != "1" {
		t.Errorf("the gutter marks row %d and says %q beside it, want row 1 and its depth", sel, labels[1])
	}
	// On the whole of the worker's 41 ms its last box is one cell at most.
	press(m, "esc")
	arrive(t, m)
	press(m, "down", "enter")
	arrive(t, m)
	press(m, ".", ".")
	arrive(t, m)
	if name, start := selected(m); name != "runtime.futex" || start != 40*ms {
		t.Fatalf("selected %s from %d ns, want the worker's last box", name, start)
	}
	got = marked()
	if len(got) != 1 || got[0].Width > 3 || got[0].Col != cellAt(t, m, 40*ms) && got[0].Col != cellAt(t, m, 40*ms)+1 {
		t.Errorf("the mark of a box of a cell or two is %+v, want it in the box's cells", got)
	}
}

// The rows follow the selection down a deep stack, and the window of time
// follows it to a box that is off screen.
func TestTheScreenFollowsTheSelectedBox(t *testing.T) {
	deep := deepModel(t, 300, 100, 13) // ten rows of picture
	open(t, deep, 0)
	for range 12 {
		press(deep, "down")
	}
	if b := deep.boxes[deep.selBox]; b.Depth != 12 || deep.top != 3 {
		t.Errorf("twelve down: depth %d selected from row %d, want depth 12 on the last of ten rows", b.Depth, deep.top)
	}
	press(deep, "pgup")
	if b := deep.boxes[deep.selBox]; b.Depth != 2 || deep.top != 2 {
		t.Errorf("a screen up: depth %d selected from row %d, want depth 2 on the first row", b.Depth, deep.top)
	}

	m := smallModel(t, 100, 13)
	open(t, m, 0)
	press(m, "down", "+", "+", "+") // an eighth of the 41 ms, about their middle: none of the thread
	arrive(t, m)
	win := m.win
	if win.X0 < 5*ms {
		t.Fatalf("the window is %+v", win)
	}
	press(m, ",") // there is no box before the first: the key shows where it is
	if name, start := selected(m); name != "main.work" || start != 0 || m.win.X0 != 0 || m.win.Span != win.Span {
		t.Errorf("with no box before it: %s from %d ns at %+v; want the selection as it was, and on screen", name, start, m.win)
	}
	arrive(t, m)
	for range 40 {
		press(m, "right") // away again
	}
	arrive(t, m)
	press(m, ".")
	if name, start := selected(m); name != "main.work" || start != 3*ms {
		t.Fatalf("the next box: %s from %d ns", name, start)
	}
	if m.win.Span != win.Span || m.win.X0 > 3*ms || m.win.X0+m.win.Span <= 3*ms {
		t.Errorf("the window is %+v, want the second main.work, from 3 ms, on screen", m.win)
	}
	arrive(t, m)
	for range 40 {
		press(m, "right") // to the profile's end
	}
	arrive(t, m)
	press(m, ",")
	if name, start := selected(m); name != "main.work" || start != 0 {
		t.Fatalf("the box before: %s from %d ns", name, start)
	}
	if m.win.X0 >= 2*ms || m.win.Span != win.Span {
		t.Errorf("the window is %+v, want the first main.work, which ends at 2 ms, on screen", m.win)
	}
}

// n and N select the next and the previous box that matches the search, in
// time order, and say which of how many it is.
func TestNStepsThroughTheMatchingBoxes(t *testing.T) {
	m := smallModel(t, 140, 13)
	open(t, m, 0)
	request := m.request
	press(m, "n", "N")
	if name, _ := selected(m); name != "main.main" || m.request != request {
		t.Errorf("n with no search selected %q", name)
	}
	search(m, "work")
	arrive(t, m)
	for _, step := range []struct {
		key    string
		start  uint64
		status string
	}{
		{"n", 0, "match 1 of 2"},
		{"n", 3 * ms, "match 2 of 2"},
		{"n", 0, "match 1 of 2"}, // around
		{"N", 3 * ms, "match 2 of 2"},
		{"N", 0, "match 1 of 2"},
	} {
		press(m, step.key)
		if name, start := selected(m); name != "main.work" || start != step.start {
			t.Errorf("after %q: %s from %d ns, want main.work from %d", step.key, name, start, step.start)
		}
		if got := lines(m)[0]; !strings.Contains(got, step.status) {
			t.Errorf("after %q the title is %q, want %q", step.key, got, step.status)
		}
	}
	press(m, "up")
	if got := lines(m)[0]; strings.Contains(got, "match ") {
		t.Errorf("with a box selected that does not match, the title is %q", got)
	}
	// From a box that does not match, the next is the first after it.
	press(m, "n")
	if _, start := selected(m); start != 0 {
		t.Errorf("n from the root: main.work from %d ns, want the one that starts with it", start)
	}
	// The window follows.
	press(m, "+", "+", "+", "+", "+")
	for range 80 {
		press(m, "left")
	}
	arrive(t, m)
	if m.win.X0 != 0 || m.win.Span >= 2*ms {
		t.Fatalf("the window is %+v", m.win)
	}
	press(m, "n")
	if _, start := selected(m); start != 3*ms || m.win.X0 > 3*ms || m.win.X0+m.win.Span <= 3*ms {
		t.Errorf("n to a match off screen: main.work from %d ns in the window %+v", start, m.win)
	}
	// A search that matches nothing has nothing to step through.
	search(m, "nothing-has-this-name")
	win := m.win
	press(m, "n", "N")
	if m.win != win {
		t.Error("n with no match moved the window")
	}
}

// On the overview a match is a stretch of a thread with a matching function
// on the stack: n selects its thread and brings it on screen.
func TestNStepsThroughTheMatchesOfTheOverview(t *testing.T) {
	m := smallModel(t, 140, 13)
	search(m, "futex") // the worker: 2 ms to 8 ms, and 40 ms to 41 ms
	arrive(t, m)
	if got := lines(m)[0]; strings.Contains(got, "match ") {
		t.Errorf("before n the title is %q", got)
	}
	press(m, "n")
	if m.sel != 1 || !strings.Contains(lines(m)[0], "match 1 of 2 at 2.00 ms") {
		t.Errorf("n: row %d selected, title %q; want the worker's row and match 1 of 2 at 2.00 ms", m.sel, lines(m)[0])
	}
	press(m, "n")
	if !strings.Contains(lines(m)[0], "match 2 of 2 at 40.00 ms") {
		t.Errorf("n again: title %q", lines(m)[0])
	}
	press(m, "up", "+", "+", "+", "+") // 19.2 ms to 21.8 ms, about
	arrive(t, m)
	if m.sel != 0 || m.win.X0 < 8*ms || m.win.X0+m.win.Span > 40*ms {
		t.Fatalf("row %d, window %+v", m.sel, m.win)
	}
	span := m.win.Span
	press(m, "n") // the first that starts later than the window does
	if m.sel != 1 || m.win.Span != span || m.win.X0 > 40*ms || m.win.X0+span <= 40*ms || !strings.Contains(lines(m)[0], "match 2 of 2") {
		t.Errorf("n from between the two: row %d, window %+v, title %q; want the second match on screen", m.sel, m.win, lines(m)[0])
	}
	press(m, "N")
	if m.win.X0 >= 8*ms || m.win.X0+span <= 2*ms || !strings.Contains(lines(m)[0], "match 1 of 2") {
		t.Errorf("N: window %+v, title %q; want the first match on screen", m.win, lines(m)[0])
	}
	// Another search starts again.
	search(m, "main")
	if got := lines(m)[0]; strings.Contains(got, "match ") {
		t.Errorf("after another search the title is %q", got)
	}
}

// ? lists the keys of the screen in view over the picture, and any key takes
// the list away and does nothing else.
func TestQuestionMarkListsTheKeys(t *testing.T) {
	m := smallModel(t, 100, 20)
	body := func() string { return strings.Join(lines(m)[headerRows:19], "\n") }
	if strings.Contains(body(), "select a thread") {
		t.Fatal("the keys are listed before ? is pressed")
	}
	press(m, "?")
	got := body()
	for _, want := range []string{"select a thread", "open its flame chart", "the next and the previous match", "quit"} {
		if !strings.Contains(got, want) {
			t.Errorf("the list of the overview's keys has no %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "caller") || len(lines(m)) != 20 {
		t.Errorf("the overview's list names a caller, or the screen is %d lines:\n%s", len(lines(m)), got)
	}
	press(m, "down") // closes the list, and selects nothing
	if strings.Contains(body(), "select a thread") || m.sel != 0 {
		t.Errorf("after a key the list is still there, or row %d is selected", m.sel)
	}
	open(t, m, 0)
	press(m, "?")
	got = body()
	for _, want := range []string{"the caller", "the box before", "back to the threads"} {
		if !strings.Contains(got, want) {
			t.Errorf("the list of a flame chart's keys has no %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "waiting") {
		t.Errorf("the flame chart's list names waiting, which it does not hide:\n%s", got)
	}
	if cmds := press(m, "q"); !quits(cmds[0]) {
		t.Error("q with the list open did not quit")
	}
	// A picture too short for the list shows the start of it.
	short := smallModel(t, 100, 6)
	press(short, "?")
	if got := lines(short); len(got) != 6 || !strings.Contains(got[headerRows], "keys") {
		t.Errorf("in a terminal of six lines:\n%s", strings.Join(got, "\n"))
	}
}
