// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

package ui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"nimbleterminal.dev/flamingo/internal/profile"
	"nimbleterminal.dev/flamingo/internal/view"
)

func TestShortName(t *testing.T) {
	for full, want := range map[string]string{
		"go/printer.(*printer).expr":   "printer.(*printer).expr",
		"github.com/a/b.F":             "b.F",
		"memcpy":                       "memcpy",
		"":                             "",
		"main.main":                    "main.main",
		"runtime.futex":                "runtime.futex",
		"slices.SortFunc[go/ast.Node]": "slices.SortFunc[go/ast.Node]", // a slash in the type arguments is not the package's
		"a/b.Map[go/ast.Node].Get":     "b.Map[go/ast.Node].Get",
		"operator/(int, int)":          "operator/(int, int)", // not a Go name
		"internal/runtime/syscall/linux.Syscall6": "linux.Syscall6",
	} {
		if got := ShortName(full); got != want {
			t.Errorf("ShortName(%q) = %q, want %q", full, got, want)
		}
	}
}

// open opens the thread on a row of the overview with the mouse and Enter,
// and delivers the flame chart's picture.
func open(t *testing.T, m *Model, row int) {
	t.Helper()
	m.Update(tea.MouseMotionMsg{X: m.gutter + 1, Y: m.headerRows() + row})
	press(m, "enter")
	if m.screen != flameScreen {
		t.Fatalf("Enter on row %d did not open a flame chart", row)
	}
	arrive(t, m)
}

func TestEnterOpensTheThreadUnderTheMouseAndEscReturns(t *testing.T) {
	m := smallModel(t, 100, 4) // one row of picture
	press(m, "+", "down")
	arrive(t, m)
	win := m.win
	if m.top != 1 {
		t.Fatalf("scrolled to row %d, want 1", m.top)
	}
	request := m.request
	open(t, m, 0) // the row on screen is the second thread
	if m.thread != 1 || m.win != win || m.top != 0 {
		t.Errorf("opened thread %d at %+v from row %d; want thread 1 at the overview's window %+v from row 0", m.thread, m.win, m.top, win)
	}
	if m.request == request {
		t.Error("opening a thread asked for no new picture")
	}
	for _, s := range spansNow(t, m) {
		if s.Y != 0 || s.Layer != uint16(m.grouping.Waiting) {
			t.Errorf("the open thread only waits, and has the span %+v", s)
		}
	}
	if got := lines(m)[0]; !strings.Contains(got, "thread worker 12") || strings.Contains(got, "2 threads") {
		t.Errorf("title %q, want the open thread's name and id", got)
	}
	press(m, "+")
	zoomed := m.win
	request = m.request
	press(m, "esc")
	if m.screen != overviewScreen || m.win != zoomed || m.top != 1 || m.request == request {
		t.Errorf("after Esc: screen %d at %+v from row %d; want the overview at the flame chart's window from row 1, and a new picture", m.screen, m.win, m.top)
	}
	arrive(t, m)
	if got := lines(m)[0]; !strings.Contains(got, "2 threads") {
		t.Errorf("back on the overview the title is %q", got)
	}
	// Backspace returns too, and neither does anything on the overview.
	open(t, m, 0)
	press(m, "backspace")
	if m.screen != overviewScreen {
		t.Error("Backspace did not return to the overview")
	}
	request = m.request
	press(m, "esc", "backspace")
	if m.screen != overviewScreen || m.request != request {
		t.Error("Esc on the overview did something")
	}
}

func TestEnterWithTheMouseElsewhereOpensTheTopRow(t *testing.T) {
	m := smallModel(t, 100, 13)
	press(m, "enter") // the mouse has not moved
	if m.screen != flameScreen || m.thread != 0 {
		t.Errorf("Enter with no mouse: screen %d thread %d, want the first row's thread 0", m.screen, m.thread)
	}
	press(m, "esc")
	arrive(t, m)
	m.Update(tea.MouseMotionMsg{X: m.gutter + 1, Y: headerRows + 7}) // a row with no thread
	press(m, "enter")
	if m.screen != flameScreen || m.thread != 0 {
		t.Errorf("Enter over a row with no thread: screen %d thread %d, want the first row's thread 0", m.screen, m.thread)
	}
}

func TestAClickOpensAThreadAndADragDoesNot(t *testing.T) {
	m := smallModel(t, 100, 13)
	at := tea.Mouse{X: m.gutter + 20, Y: headerRows + 1, Button: tea.MouseLeft}
	m.Update(tea.MouseClickMsg(at))
	m.Update(tea.MouseReleaseMsg(at))
	if m.screen != flameScreen || m.thread != 1 {
		t.Fatalf("a click on row 1: screen %d thread %d, want thread 1's flame chart", m.screen, m.thread)
	}
	// A click on the flame chart opens nothing and changes nothing.
	arrive(t, m)
	request := m.request
	m.Update(tea.MouseClickMsg(at))
	m.Update(tea.MouseReleaseMsg(at))
	if m.screen != flameScreen || m.thread != 1 || m.request != request {
		t.Error("a click on the flame chart did something")
	}
	press(m, "esc")
	arrive(t, m)
	// A press, a move and a release is a drag.
	press(m, "+")
	arrive(t, m)
	m.Update(tea.MouseClickMsg(at))
	moved := at
	moved.X -= 5
	m.Update(tea.MouseMotionMsg(moved))
	m.Update(tea.MouseReleaseMsg(moved))
	if m.screen != overviewScreen {
		t.Error("a drag opened a thread")
	}
	// Nor does a click on a row with no thread, on the names, or with
	// another button.
	for _, click := range []tea.Mouse{
		{X: m.gutter + 20, Y: headerRows + 6, Button: tea.MouseLeft},
		{X: 3, Y: headerRows, Button: tea.MouseLeft},
		{X: m.gutter + 20, Y: headerRows, Button: tea.MouseRight},
		{X: m.gutter + 20, Y: 0, Button: tea.MouseLeft},
	} {
		m.Update(tea.MouseClickMsg(click))
		m.Update(tea.MouseReleaseMsg(click))
		if m.screen != overviewScreen {
			t.Fatalf("a click at %+v opened a thread", click)
		}
	}
}

// deepModel is the program on a thread whose one stack is depth frames deep.
func deepModel(t *testing.T, depth, width, height int) *Model {
	t.Helper()
	p := &profile.Profile{Interval: ms}
	s := profile.NoStack
	for d := range depth {
		p.Funcs = append(p.Funcs, profile.Func{Name: fmt.Sprintf("deep.f%d", d), File: "deep.go"})
		s = p.Intern(s, profile.FuncID(d))
	}
	p.Threads = []profile.Thread{{TID: 1, Name: "deep", Entries: []profile.Entry{{At: 0, Count: 1, Stack: s}, {At: ms, Count: 1, Stack: s}}}}
	m, err := New(p, "deep")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m.Close)
	m.Update(tea.WindowSizeMsg{Width: width, Height: height})
	arrive(t, m)
	return m
}

func TestFlameScrollStopsAtTheDeepestRow(t *testing.T) {
	m := deepModel(t, 300, 100, 13) // ten rows of picture
	open(t, m, 0)
	for range 50 {
		press(m, "pgdown")
	}
	if m.top != 290 {
		t.Errorf("scrolled down as far as it goes: row %d, want 290, the deepest frame on the bottom row", m.top)
	}
	press(m, "down")
	if m.top != 290 {
		t.Errorf("down from the bottom: row %d", m.top)
	}
	arrive(t, m)
	// The gutter numbers every fifth depth.
	got := lines(m)
	if !strings.HasSuffix(strings.TrimRight(got[headerRows][:m.gutter], " "), "290") || !strings.HasSuffix(strings.TrimRight(got[headerRows+5][:m.gutter], " "), "295") {
		t.Errorf("the gutter beside depths 290 and 295 is %q and %q", got[headerRows][:m.gutter], got[headerRows+5][:m.gutter])
	}
	if strings.TrimSpace(got[headerRows+1][:m.gutter]) != "" {
		t.Errorf("the gutter beside depth 291 is %q, want nothing", got[headerRows+1][:m.gutter])
	}
	// Back on the overview the one thread needs no scrolling.
	press(m, "esc")
	if m.top != 0 {
		t.Errorf("back on the overview: row %d, want 0", m.top)
	}
}

func TestFlameHoverNamesTheBox(t *testing.T) {
	m := smallModel(t, 100, 13)
	open(t, m, 0)
	if got, want := over(t, m, 1, ms/2), "main.work  main.go:20  2.00 ms  depth 1"; got != want {
		t.Errorf("over depth 1 at 0.5 ms: %q, want %q", got, want)
	}
	if got, want := over(t, m, 0, 2*ms+ms/2), "main.main  main.go:9  5.00 ms  depth 0"; got != want {
		t.Errorf("over depth 0 at 2.5 ms: %q, want %q", got, want)
	}
	for _, at := range []struct {
		row int
		x   uint64
	}{{1, 2*ms + ms/2}, {2, ms}, {0, 20 * ms}} {
		if got := over(t, m, at.row, at.x); got != "" {
			t.Errorf("over depth %d at %d ns, where there is no box: %q", at.row, at.x, got)
		}
	}
	// A function with no line, as Chronon's native ones are, has its file alone.
	press(m, "esc")
	arrive(t, m)
	open(t, m, 1)
	if got, want := over(t, m, 0, 5*ms), "runtime.futex  proc.go  6.00 ms  depth 0"; got != want {
		t.Errorf("over the waiting thread at 5 ms: %q, want %q", got, want)
	}
}

func texts(m *Model) []string {
	var out []string
	for _, tx := range m.texts {
		out = append(out, fmt.Sprintf("%d:%s", tx.Row, tx.S))
	}
	return out
}

func TestNamesGoToTheBoxesWideEnough(t *testing.T) {
	m := smallModel(t, 82, 13) // a flame chart of 80 cells: its gutter is two
	if len(m.texts) != 0 {
		t.Fatalf("the overview has names: %v", texts(m))
	}
	open(t, m, 0)
	// The whole 41 ms: main.main is nine cells and has its name; the two
	// main.work boxes are three cells each and have none.
	if got := texts(m); len(got) != 1 || got[0] != "0:main.main" {
		t.Errorf("names over the whole profile: %v, want main.main on row 0 alone", got)
	}
	// The first 5 ms: all three boxes are wide enough.
	press(m, "+", "+", "+")
	for range 20 {
		press(m, "left")
	}
	arrive(t, m)
	if m.win.X0 != 0 {
		t.Fatalf("the window starts at %d", m.win.X0)
	}
	got := texts(m)
	if len(got) != 3 || got[0] != "0:main.main" || got[1] != "1:main.work" || got[2] != "1:main.work" {
		t.Errorf("names over the first 5 ms: %v, want main.main on row 0 and main.work twice on row 1", got)
	}
	main := m.grouping.Of[m.boxes[0].Func]
	for _, tx := range m.texts {
		if tx.Bg != m.paint.Bg(main, false) || tx.Fg != m.paint.Fg(main, false) {
			t.Errorf("the name %q is not in its group's colours", tx.S)
		}
		if tx.Width < 4 {
			t.Errorf("the name %q has %d cells", tx.S, tx.Width)
		}
	}
	// Scrolled down a row, the names follow their boxes.
	// (Two depths in ten rows cannot scroll, so a short terminal.)
	m.Update(tea.WindowSizeMsg{Width: 82, Height: 4})
	arrive(t, m)
	press(m, "down")
	arrive(t, m)
	if got := texts(m); len(got) != 2 || got[0] != "0:main.work" {
		t.Errorf("names scrolled down a row: %v, want main.work twice on row 0", got)
	}
	// Back on the overview there are none.
	press(m, "esc")
	arrive(t, m)
	if len(m.texts) != 0 {
		t.Errorf("back on the overview there are names: %v", texts(m))
	}
}

// Names are short: the package's last element and the function.
func TestNamesAreShort(t *testing.T) {
	m, err := New(readProfile(t, "chronon-slice.json"), "slice")
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	m.Update(tea.WindowSizeMsg{Width: 200, Height: 40})
	arrive(t, m)
	open(t, m, 0)
	if len(m.texts) == 0 {
		t.Fatal("the busiest thread's flame chart has no names")
	}
	for _, tx := range m.texts {
		if strings.Contains(strings.SplitN(tx.S, "(", 2)[0], "/") && !strings.Contains(tx.S, "[") {
			t.Errorf("the name %q has its package's path", tx.S)
		}
		if tx.Row < 0 || tx.Row >= m.geometry.Cells.Y || tx.Col < 0 || tx.Col+tx.Width > m.geometry.Cells.X {
			t.Errorf("the name %q is at row %d, cells %d to %d, outside the picture", tx.S, tx.Row, tx.Col, tx.Col+tx.Width)
		}
	}
}

// Hiding waiting is for the overview: a flame chart keeps its waiting boxes.
func TestTheFlameChartKeepsItsWaitingBoxes(t *testing.T) {
	m := smallModel(t, 100, 13)
	press(m, "w")
	arrive(t, m)
	open(t, m, 1)
	if st := m.style(); !st.Visible[0] {
		t.Error("with waiting hidden, the flame chart's style hides the waiting layer")
	}
	press(m, "esc")
	if st := m.style(); st.Visible[0] {
		t.Error("back on the overview waiting is shown again")
	}
}

// A picture of the flame chart that arrives after Esc is not shown as the
// overview, nor read as one.
func TestAPictureOfTheOtherScreenIsDropped(t *testing.T) {
	m := smallModel(t, 100, 13)
	press(m, "enter")
	g := m.geometry
	pixels := view.Snap(g.Cells, g.Pixels)
	v, _ := view.Rows(m.win, 0, g.Cells, pixels)
	late := frameMsg{request: m.request, geometry: g, pixels: pixels, view: v, screen: flameScreen}
	press(m, "esc")
	on := m.on
	m.Update(late)
	if m.on != on {
		t.Error("a picture of the flame chart was put on screen after Esc")
	}
}

// The rows scroll as far as the deepest box in the time on screen, not the
// thread's deepest anywhere: a screen down is never a screen of nothing
// because one stack, some other time, was deep.
func TestFlameScrollsOnlyAsDeepAsTheWindowIs(t *testing.T) {
	p := &profile.Profile{Interval: ms}
	deep, shallow := profile.NoStack, profile.NoStack
	for d := range 300 {
		p.Funcs = append(p.Funcs, profile.Func{Name: fmt.Sprintf("deep.f%d", d)})
		deep = p.Intern(deep, profile.FuncID(d))
		if d == 2 {
			shallow = deep
		}
	}
	// 300 frames deep for the first millisecond, 3 for the next three.
	p.Threads = []profile.Thread{{TID: 1, Name: "t", Entries: []profile.Entry{
		{At: 0, Count: 1, Stack: deep}, {At: ms, Count: 1, Stack: shallow}, {At: 2 * ms, Count: 1, Stack: shallow}, {At: 3 * ms, Count: 1, Stack: shallow},
	}}}
	m, err := New(p, "deep then shallow")
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 13})
	arrive(t, m)
	open(t, m, 0)
	for range 50 {
		press(m, "pgdown")
	}
	if m.top != 290 {
		t.Fatalf("with the deep stack on screen: row %d, want 290", m.top)
	}
	// The second half of the profile has three depths, which ten rows hold.
	press(m, "+", "right")
	if m.win.X0 < ms {
		t.Fatalf("the window starts at %d, want after the deep stack", m.win.X0)
	}
	if m.top != 0 {
		t.Errorf("with only three depths on screen: row %d, want 0", m.top)
	}
	press(m, "pgdown")
	if m.top != 0 {
		t.Errorf("a screen down over three depths: row %d, want 0", m.top)
	}
	press(m, "0")
	press(m, "pgdown")
	if m.top != 10 {
		t.Errorf("a screen down with the deep stack back on screen: row %d, want 10", m.top)
	}
}
