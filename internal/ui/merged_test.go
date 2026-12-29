// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

package ui

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// boxesNow is the boxes of the picture in view: each its row, its function
// and what it spans, in milliseconds.
func boxesNow(m *Model) []string {
	var out []string
	for _, b := range m.boxes {
		out = append(out, fmt.Sprintf("%d %s %d-%d", b.Depth, m.p.Funcs[b.Func].Name, b.Start/ms, b.End/ms))
	}
	return out
}

func wantBoxes(t *testing.T, m *Model, what string, want ...string) {
	t.Helper()
	if got := boxesNow(m); !reflect.DeepEqual(got, want) {
		t.Errorf("%s: the boxes are %v, want %v", what, got, want)
	}
}

func wantTitle(t *testing.T, m *Model, what string, parts ...string) {
	t.Helper()
	got := lines(m)[0]
	for _, p := range parts {
		if !strings.Contains(got, p) {
			t.Errorf("%s: the title is %q, which has no %q", what, got, p)
		}
	}
}

// The small profile adds up to 12 ms: the worker's 7 ms in runtime.futex,
// and main's 5 ms in main.main, 4 of them in main.work under it.
func TestFOpensTheMergedGraphOfTheSelection(t *testing.T) {
	m := smallModel(t, 160, 13)
	press(m, "+")
	arrive(t, m)
	win := m.win
	press(m, "f")
	if m.screen != graphScreen {
		t.Fatalf("after f the screen is %d", m.screen)
	}
	arrive(t, m)
	wantTitle(t, m, "of everything", "merged flame graph  2 threads  all 41.00 ms  12.00 ms sampled")
	wantBoxes(t, m, "of everything", "0 runtime.futex 0-7", "0 main.main 7-12", "1 main.work 7-11")
	if m.win.X0 != 0 || m.win.Span != 12*ms || m.headerRows() != headerRows {
		t.Errorf("the graph's window is %+v under a header of %d, want all 12 ms and no ruler", m.win, m.headerRows())
	}
	got := lines(m)
	if !strings.HasPrefix(got[1], "runtime.futex  proc.go  self 7.00 ms  total 7.00 ms  58% of the selection") {
		t.Errorf("the line under the title is %q, want the heaviest box, which is selected", got[1])
	}
	if strings.Contains(got[0], "showing") || strings.Contains(got[len(got)-1], "pan") || !strings.Contains(got[len(got)-1], "enter zoom") {
		t.Errorf("the title and the keys are those of a screen of time:\n%s\n%s", got[0], got[len(got)-1])
	}
	// Its spans are the boxes', on their groups' layers.
	if spans := spansNow(t, m); len(spans) != 3 || spans[0].Layer != uint16(m.grouping.Waiting) || spans[2].Layer != uint16(m.grouping.Of[m.boxes[2].Func]) || spans[2].Y != -1 {
		t.Errorf("the graph's spans are %+v", spans)
	}
	press(m, "esc")
	if m.screen != overviewScreen || m.win != win {
		t.Errorf("after Esc: screen %d at %+v, want the overview where it was, %+v", m.screen, m.win, win)
	}

	// Of the marked threads, and of a range.
	press(m, "0", " ", "f")
	wantTitle(t, m, "of the first thread", "1 of 2 threads", "5.00 ms sampled")
	wantBoxes(t, m, "of the first thread", "0 main.main 0-5", "1 main.work 0-4")
	press(m, "esc", "a", "+", "+", "+", "+")
	for range 40 {
		press(m, "left")
	}
	press(m, "]", "f") // the first sixteenth: 2.5625 ms
	wantTitle(t, m, "of a range", "2 threads  0 ns to 2.56 ms (2.56 ms)", "3.12 ms sampled")
	press(m, "esc", "esc", "0")
	arrive(t, m)

	// From a flame chart, of its thread.
	press(m, "down", "enter", "f")
	wantTitle(t, m, "from the worker's flame chart", "thread worker 12  all 41.00 ms  7.00 ms sampled")
	wantBoxes(t, m, "from the worker's flame chart", "0 runtime.futex 0-7")
	press(m, "esc")
	if m.screen != flameScreen || m.thread != m.order[1] {
		t.Errorf("after Esc: screen %d, thread %d; want the worker's flame chart", m.screen, m.thread)
	}
}

// Without waiting the graph is of what is left, and says so.
func TestWLeavesWaitingOutOfTheMergedGraph(t *testing.T) {
	m := smallModel(t, 160, 13)
	press(m, "f", "w")
	wantTitle(t, m, "without waiting", "5.00 ms sampled  without waiting (by name)")
	wantBoxes(t, m, "without waiting", "0 main.main 0-5", "1 main.work 0-4")
	press(m, "t")
	if got := lines(m); !strings.Contains(got[0], "without waiting (by name)") || strings.Contains(strings.Join(got[headerRows:], "\n"), "runtime.futex") {
		t.Errorf("the table without waiting:\n%s", strings.Join(got, "\n"))
	}
	press(m, "w")
	wantTitle(t, m, "with waiting again", "12.00 ms sampled")
	if strings.Contains(lines(m)[0], "without") {
		t.Errorf("the title still says without: %q", lines(m)[0])
	}
	// The overview it goes back to shows waiting as the table left it.
	press(m, "w", "esc")
	if m.screen != overviewScreen || !m.hideWaiting {
		t.Errorf("back on screen %d waiting is hidden %v", m.screen, m.hideWaiting)
	}
}

// The arrows select boxes, Enter zooms into the selected one and Esc back
// out, and i inverts the graph. Nothing moves or zooms it as time is moved.
func TestTheKeysOfTheMergedGraph(t *testing.T) {
	m := smallModel(t, 160, 13)
	press(m, "f")
	arrive(t, m)
	for _, step := range []struct {
		key, name string
	}{
		{"right", "main.main"}, {"down", "main.work"}, {"up", "main.main"}, {"left", "runtime.futex"},
		{"left", "runtime.futex"}, {".", "main.main"}, {",", "runtime.futex"}, {"l", "main.main"}, {"j", "main.work"},
	} {
		press(m, step.key)
		if name, _ := selected(m); name != step.name {
			t.Errorf("after %q the selected box is %s, want %s", step.key, name, step.name)
		}
	}
	whole := m.win
	press(m, "+", "-", "=")
	m.Update(tea.MouseWheelMsg{X: 50, Y: 5, Button: tea.MouseWheelUp})
	at := tea.Mouse{X: m.gutter + 40, Y: headerRows + 5, Button: tea.MouseLeft}
	m.Update(tea.MouseClickMsg(at))
	at.X += 20
	m.Update(tea.MouseMotionMsg(at))
	m.Update(tea.MouseReleaseMsg(at))
	if m.win != whole {
		t.Errorf("a zoom, a wheel and a drag took the graph's window to %+v", m.win)
	}
	press(m, "up", "enter") // into main.main: 7 ms to 12 ms
	if m.win.X0 != 7*ms || m.win.Span != 5*ms {
		t.Errorf("after Enter on main.main the window is %+v, want its 5 ms from 7 ms", m.win)
	}
	arrive(t, m)
	press(m, "left") // runtime.futex is not on screen
	if name, _ := selected(m); name != "main.main" {
		t.Errorf("zoomed into main.main, left selected %s", name)
	}
	press(m, "down", "enter")
	if m.win.X0 != 7*ms || m.win.Span != 4*ms {
		t.Errorf("after Enter on main.work the window is %+v", m.win)
	}
	press(m, "esc")
	if m.screen != graphScreen || m.win.Span != 5*ms {
		t.Errorf("after Esc: screen %d at %+v, want the graph zoomed into main.main", m.screen, m.win)
	}
	press(m, "esc")
	if m.screen != graphScreen || m.win != whole {
		t.Errorf("after Esc again: screen %d at %+v, want all of the graph", m.screen, m.win)
	}
	press(m, "enter", "0")
	if m.win != whole || len(m.zooms) != 0 {
		t.Errorf("after 0 the window is %+v with %d zooms to go back through", m.win, len(m.zooms))
	}
	// A click selects.
	arrive(t, m)
	at = tea.Mouse{X: m.gutter + cellAt(t, m, 3*ms), Y: headerRows, Button: tea.MouseLeft}
	m.Update(tea.MouseClickMsg(at))
	m.Update(tea.MouseReleaseMsg(at))
	if name, _ := selected(m); name != "runtime.futex" {
		t.Errorf("a click on the first box selected %s", name)
	}

	press(m, "i")
	wantTitle(t, m, "inverted", "merged flame graph, inverted")
	wantBoxes(t, m, "inverted", "0 runtime.futex 0-7", "0 main.work 7-11", "0 main.main 11-12", "1 main.main 7-11")
	press(m, "right")
	if got := lines(m)[1]; !strings.HasPrefix(got, "main.work  main.go  total 4.00 ms  33% of the selection") {
		t.Errorf("inverted, the line under the title is %q, want no time of its own", got)
	}
	press(m, "i", "esc")
	if m.screen != overviewScreen {
		t.Errorf("after i and Esc the screen is %d", m.screen)
	}
}

// A search dims the boxes that do not match, and its share is of the
// selection. n goes through the boxes that match.
func TestASearchOnTheMergedGraph(t *testing.T) {
	m := smallModel(t, 180, 13)
	press(m, "f")
	search(m, "work")
	arrive(t, m)
	wantTitle(t, m, "searched", "/work/  1 function  33% of the selection")
	dim := 0
	for _, s := range spansNow(t, m) {
		if int(s.Layer) >= len(m.grouping.Names) {
			dim++
		}
	}
	if dim != 2 {
		t.Errorf("%d of the graph's three boxes are dimmed, want the two that are not main.work", dim)
	}
	press(m, "n")
	if name, _ := selected(m); name != "main.work" || !strings.Contains(lines(m)[0], "match 1 of 1") {
		t.Errorf("n selected %s, title %q", name, lines(m)[0])
	}
	// Zoomed into a box, n to a match outside it shows all of the graph.
	press(m, "up", "enter")
	search(m, "futex")
	press(m, "n")
	if name, _ := selected(m); name != "runtime.futex" || m.win.Span != 12*ms {
		t.Errorf("n from inside main.main selected %s at %+v, want runtime.futex and all of the graph", name, m.win)
	}
}

// rowsNow is the table's rows on screen: the function of each, with the
// mark of the selected one.
func rowsNow(m *Model) []string {
	var out []string
	for _, l := range lines(m)[m.headerRows()+1:] {
		if f := strings.Fields(l); len(f) > 0 && l != lines(m)[len(lines(m))-1] {
			name := f[len(f)-1]
			if f[0] == "▸" {
				name = "▸" + name
			}
			out = append(out, name)
		}
	}
	return out
}

func TestTTheTableOfFunctions(t *testing.T) {
	m := smallModel(t, 160, 13)
	press(m, "t")
	if m.screen != tableScreen || m.gutter != 0 {
		t.Fatalf("after t: screen %d, gutter %d", m.screen, m.gutter)
	}
	wantTitle(t, m, "the table", "functions  2 threads  all 41.00 ms  12.00 ms sampled")
	got := lines(m)
	if len(got) != 13 {
		t.Fatalf("the table's screen has %d lines, want the terminal's 13", len(got))
	}
	for i, l := range got {
		if w := ansi.StringWidth(l); w > 160 {
			t.Errorf("line %d is %d cells wide", i, w)
		}
	}
	if head := got[headerRows]; !strings.Contains(head, "self ▾") || !strings.Contains(head, "total") || !strings.Contains(head, "group") || !strings.Contains(head, "function") {
		t.Errorf("the headings are %q", head)
	}
	if row := strings.Join(strings.Fields(got[headerRows+1]), " "); row != "▸ 7.00 ms 58% 7.00 ms 58% ■ waiting (by name) runtime.futex" {
		t.Errorf("the first row is %q", row)
	}
	if row := strings.Join(strings.Fields(got[headerRows+3]), " "); row != "1.00 ms 8% 5.00 ms 42% ■ main main.main" {
		t.Errorf("the third row is %q", row)
	}
	if want := []string{"▸runtime.futex", "main.work", "main.main"}; !reflect.DeepEqual(rowsNow(m), want) {
		t.Errorf("by own time the rows are %v, want %v", rowsNow(m), want)
	}
	press(m, "s")
	if want := []string{"▸runtime.futex", "main.main", "main.work"}; !reflect.DeepEqual(rowsNow(m), want) || !strings.Contains(lines(m)[headerRows], "total ▾") {
		t.Errorf("by total the rows are %v, want %v, under %q", rowsNow(m), want, lines(m)[headerRows])
	}
	press(m, "s")
	if want := []string{"main.main", "main.work", "▸runtime.futex"}; !reflect.DeepEqual(rowsNow(m), want) || !strings.Contains(lines(m)[headerRows], "function ▾") {
		t.Errorf("by name the rows are %v, want %v: the selected function still selected", rowsNow(m), want)
	}
	press(m, "up")
	if got := lines(m)[1]; !strings.HasPrefix(got, "main.work  main.go  self 4.00 ms  total 4.00 ms") {
		t.Errorf("the line under the title is %q, want the selected function", got)
	}
	// Enter searches for the selected function, and n goes through the
	// rows that match.
	press(m, "enter")
	if m.match == nil || m.match.Query != "main.work" || m.screen != tableScreen {
		t.Fatalf("after Enter the search is %+v on screen %d", m.match, m.screen)
	}
	wantTitle(t, m, "searched", "/main.work/  1 function  33% of the selection")
	press(m, "down", "n")
	if want := []string{"main.main", "▸main.work", "runtime.futex"}; !reflect.DeepEqual(rowsNow(m), want) {
		t.Errorf("after n the rows are %v", rowsNow(m))
	}
	// A click selects a row, and the headings none.
	for _, click := range []struct{ y, row int }{{headerRows + 1, 0}, {headerRows, 0}, {headerRows + 3, 2}, {headerRows + 7, 2}} {
		at := tea.Mouse{X: 30, Y: click.y, Button: tea.MouseLeft}
		m.Update(tea.MouseClickMsg(at))
		m.Update(tea.MouseReleaseMsg(at))
		if m.row != click.row {
			t.Errorf("after a click on line %d row %d is selected, want %d", click.y, m.row, click.row)
		}
	}
	// f is the graph of the same selection, and Esc from either goes back
	// to the overview.
	press(m, "f")
	if m.screen != graphScreen || len(m.back) != 1 {
		t.Fatalf("after f: screen %d, %d screens to go back through", m.screen, len(m.back))
	}
	press(m, "t")
	if m.sortBy != byName {
		t.Errorf("the table opened again is in order %d, want by name as it was left", m.sortBy)
	}
	press(m, "esc")
	if m.screen != overviewScreen {
		t.Errorf("after Esc the screen is %d", m.screen)
	}
}

// The table scrolls with its selection.
func TestTheTableScrollsWithItsSelection(t *testing.T) {
	m, err := New(readProfile(t, "chronon-slice.json"), "slice")
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 10}) // seven lines: headings and six rows
	arrive(t, m)
	press(m, "t")
	if len(m.funcs) < 20 {
		t.Fatalf("the slice has %d functions", len(m.funcs))
	}
	press(m, "pgdown")
	if m.row != 6 || m.top != 1 {
		t.Errorf("a screen down: row %d from row %d, want 6 from 1", m.row, m.top)
	}
	for range 500 {
		press(m, "down")
	}
	if last := len(m.funcs) - 1; m.row != last || m.top != last-5 || len(lines(m)) != 10 {
		t.Errorf("at the end: row %d of %d from row %d, on %d lines", m.row, last, m.top, len(lines(m)))
	}
	press(m, "pgup", "pgup")
	if want := len(m.funcs) - 13; m.row != want || m.top != want {
		t.Errorf("two screens up: row %d from row %d, want %d", m.row, m.top, want)
	}
}

// c shows the selected function's callers above it and its callees below.
func TestCCallersAndCallees(t *testing.T) {
	m := smallModel(t, 160, 13)
	press(m, "c") // nothing on the overview
	if m.screen != overviewScreen {
		t.Fatalf("c on the overview opened screen %d", m.screen)
	}
	press(m, "t", "down", "c") // main.work
	if m.screen != sandwichScreen {
		t.Fatalf("after c the screen is %d", m.screen)
	}
	arrive(t, m)
	wantTitle(t, m, "of main.work", "callers and callees of main.work  2 threads  all 41.00 ms  12.00 ms sampled")
	wantBoxes(t, m, "of main.work", "0 main.main 0-4", "1 main.work 0-4")
	if name, _ := selected(m); name != "main.work" || m.mid != 1 {
		t.Errorf("%s is selected and the function's row is %d, want main.work on row 1", name, m.mid)
	}
	if labels, sel := m.gutterLabels(); sel != 1 || labels[1] != "0" || labels[0] != "" {
		t.Errorf("the gutter is %q with row %d marked, want the function's row numbered 0", labels[:2], sel)
	}
	if got := lines(m)[1]; !strings.HasPrefix(got, "main.work  main.go  self 4.00 ms  total 4.00 ms  33% of the selection") {
		t.Errorf("the line under the title is %q", got)
	}
	press(m, "up")
	if got := lines(m)[1]; !strings.HasPrefix(got, "main.main  main.go  total 4.00 ms  33% of the selection") {
		t.Errorf("on the caller the line under the title is %q, want no time of its own", got)
	}
	if labels, _ := m.gutterLabels(); labels[0] != "-1" {
		t.Errorf("the caller's row is numbered %q, want -1", labels[0])
	}
	// Enter on the caller is its callers and callees.
	press(m, "enter")
	wantTitle(t, m, "of main.main", "callers and callees of main.main")
	wantBoxes(t, m, "of main.main", "0 main.main 0-5", "1 main.work 0-4")
	press(m, "enter", "c") // on the function itself: nothing more
	if len(m.back) != 3 {
		t.Errorf("%d screens to go back through, want the overview, the table and main.work's", len(m.back))
	}
	press(m, "esc")
	wantTitle(t, m, "back", "callers and callees of main.work")
	press(m, "esc")
	if m.screen != tableScreen || m.row != 1 {
		t.Errorf("after Esc: screen %d, row %d; want the table where it was", m.screen, m.row)
	}
	// Waiting hidden while on a function's callers is hidden on the table
	// it goes back to.
	press(m, "c", "w", "esc")
	if m.screen != tableScreen || len(m.funcs) != 2 {
		t.Errorf("back on the table, without waiting, there are %d functions", len(m.funcs))
	}
	press(m, "w", "esc")

	// From a box of a flame chart, of its thread.
	press(m, "enter", "down", "c")
	wantTitle(t, m, "from a flame chart", "callers and callees of main.work  thread main 11", "5.00 ms sampled")
	press(m, "esc")
	if m.screen != flameScreen {
		t.Errorf("after Esc the screen is %d", m.screen)
	}
}

// A selection in which nothing was sampled says so on each merged screen.
func TestAMergedScreenOfNothing(t *testing.T) {
	m := smallModel(t, 160, 13)
	press(m, "+", "+", "[", "]", " ") // 15 ms to 26 ms of the main thread
	for _, key := range []string{"f", "t"} {
		press(m, key)
		got := lines(m)
		if !strings.Contains(got[0], "0 ns sampled") || !strings.Contains(strings.Join(got[1:], "\n"), "nothing was sampled in this selection") || len(got) != 13 {
			t.Errorf("after %q:\n%s", key, strings.Join(got, "\n"))
		}
		press(m, "down", "up", "enter", "n", "c", "i", "s", "left", "right", ",", ".", "0", "w", "w")
	}
	press(m, "esc")
	if m.screen != overviewScreen {
		t.Errorf("after Esc the screen is %d", m.screen)
	}
}

// A function's callers are above it nearest first: what called it on the
// row above, and what called that above again.
func TestTheCallersAreNearestTheFunctionFirst(t *testing.T) {
	m := deepModel(t, 5, 160, 13) // deep.f0 calls deep.f1, and so on to deep.f4
	press(m, "t")
	for m.p.Funcs[m.funcs[m.row].Func].Name != "deep.f2" {
		press(m, "down")
	}
	press(m, "c")
	wantBoxes(t, m, "of the middle of five", "0 deep.f0 0-2", "1 deep.f1 0-2", "2 deep.f2 0-2", "3 deep.f3 0-2", "4 deep.f4 0-2")
	if labels, sel := m.gutterLabels(); m.mid != 2 || sel != 2 || labels[0] != "" || labels[2] != "0" || m.gutter != 3 {
		t.Errorf("the function is on row %d, row %d is marked, and the gutter of %d cells says %q", m.mid, sel, m.gutter, labels[:5])
	}
}
