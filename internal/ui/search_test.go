// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"nimbleterminal.dev/flamingo/internal/profile"
)

// search types a query after / and presses Enter.
func search(m *Model, query string) {
	press(m, "/")
	for _, r := range query {
		press(m, string(r))
	}
	press(m, "enter")
}

func TestSlashEnterAppliesASearch(t *testing.T) {
	m := smallModel(t, 100, 13)
	request := m.request
	press(m, "/")
	if !m.searching {
		t.Fatal("/ did not open the search")
	}
	if last := lines(m)[12]; !strings.HasPrefix(last, "/") || strings.Contains(last, "quit") {
		t.Errorf("while searching the last line is %q, want the search and not the keys", last)
	}
	press(m, "w", "o", "r", "k")
	if last := lines(m)[12]; !strings.HasPrefix(last, "/work") {
		t.Errorf("after typing, the last line is %q", last)
	}
	if m.match != nil || m.request != request {
		t.Error("the search was applied before Enter")
	}
	press(m, "enter")
	if m.searching || m.match == nil || m.match.Query != "work" {
		t.Fatalf("after Enter: searching %v, match %+v", m.searching, m.match)
	}
	if m.request == request {
		t.Error("a search asked for no new picture")
	}
	arrive(t, m)
	got := lines(m)
	if !strings.Contains(got[0], "/work/  1 function  33% of sampled time") {
		t.Errorf("title %q, want the search, 1 function and 33%% of sampled time", got[0])
	}
	if !strings.Contains(got[12], "quit") {
		t.Errorf("after Enter the last line is %q, want the keys again", got[12])
	}
	// The overview's spans: thread 0 lit where work is on the stack, the rest on twin layers.
	G := uint16(len(m.grouping.Names))
	lit := 0
	for _, s := range spansNow(t, m) {
		if s.Layer < G {
			lit++
			if s.Y != 0 || s.End > 5*ms {
				t.Errorf("the span %+v is lit, and work was not on that stack", s)
			}
		}
	}
	if lit != 2 {
		t.Errorf("%d lit spans, want the two stretches of main.work", lit)
	}
}

func TestKeysGoToTheInputWhileSearching(t *testing.T) {
	m := smallModel(t, 100, 13)
	win := m.win
	press(m, "/")
	// q is typed into the line like any letter: were it to quit, the line
	// would not hold it.
	press(m, "q", "w", "+", "0", "h", "j", "/")
	if got := m.input.Value(); got != "qw+0hj/" {
		t.Errorf("the input holds %q, want the keys typed: qw+0hj/", got)
	}
	if m.hideWaiting || m.win != win || m.top != 0 {
		t.Error("a key typed into the search also did what it does outside it")
	}
	// Ctrl+C still quits.
	_, cmd := m.Update(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	if !quits(cmd) {
		t.Error("ctrl+c while searching does not quit")
	}
}

func TestASearchThatMatchesNothing(t *testing.T) {
	m := smallModel(t, 100, 13)
	for _, query := range []string{"[", "(*T).", "no such function", "main.*"} {
		search(m, query)
		arrive(t, m) // a picture still arrives
		got := lines(m)[0]
		if !strings.Contains(got, "/"+query+"/  0 functions") || strings.Contains(got, "error") || strings.Contains(got, "%") {
			t.Errorf("searching %q: title %q, want 0 functions, no share and no error", query, got)
		}
		G := uint16(len(m.grouping.Names))
		spans := spansNow(t, m)
		if len(spans) == 0 {
			t.Fatalf("searching %q left no spans", query)
		}
		for _, s := range spans {
			if s.Layer < G {
				t.Fatalf("searching %q: the span %+v is lit", query, s)
			}
		}
	}
}

func TestEmptyEnterAndEscClear(t *testing.T) {
	m := smallModel(t, 100, 13)
	search(m, "work")
	// Esc while typing closes the input and keeps the search there was.
	press(m, "/", "x", "y", "esc")
	if m.searching || m.match == nil || m.match.Query != "work" {
		t.Fatalf("after Esc in the input: searching %v, match %+v; want the search for work kept", m.searching, m.match)
	}
	// The input starts empty each time.
	press(m, "/")
	if got := m.input.Value(); got != "" {
		t.Errorf("the input opens holding %q", got)
	}
	request := m.request
	press(m, "enter")
	if m.match != nil || m.request == request {
		t.Errorf("Enter on an empty input: match %+v, a new picture %v; want the search cleared", m.match, m.request != request)
	}
	if got := lines(m)[0]; strings.Contains(got, "function") {
		t.Errorf("with no search the title is %q", got)
	}
	// Esc on the overview clears a search.
	search(m, "main")
	request = m.request
	press(m, "esc")
	if m.match != nil || m.request == request || m.screen != overviewScreen {
		t.Errorf("Esc on the overview with a search: match %+v", m.match)
	}
	// Spaces alone are no search.
	search(m, "   ")
	if m.match != nil {
		t.Errorf("a search for spaces: %+v", m.match)
	}
}

func TestASearchSurvivesOpeningAThread(t *testing.T) {
	m := smallModel(t, 82, 13)
	search(m, "work")
	arrive(t, m)
	open(t, m, 0)
	if m.match == nil || m.match.Query != "work" {
		t.Fatal("opening a thread lost the search")
	}
	G := uint16(len(m.grouping.Names))
	main := uint16(m.grouping.Of[m.boxes[0].Func])
	// Depth 0 is main.main, which does not match, and depth 1 main.work.
	spans := spansNow(t, m)
	if len(spans) < 3 {
		t.Fatalf("the flame chart has the spans %+v", spans)
	}
	for _, s := range spans {
		if want := map[int64]uint16{0: G + main, -1: main}[s.Y]; s.Layer != want {
			t.Errorf("the span %+v is on layer %d, want %d", s, s.Layer, want)
		}
	}
	// Its name is in the dimmed colours.
	if len(m.texts) != 1 || m.texts[0].S != "main.main" {
		t.Fatalf("names %v, want main.main alone", texts(m))
	}
	if tx := m.texts[0]; tx.Bg != m.paint.Bg(profile.GroupID(main), true) || tx.Fg != m.paint.Fg(profile.GroupID(main), true) {
		t.Error("the name of a box that does not match is not in the dimmed colours")
	}
	// Esc on the flame chart returns, and keeps the search.
	press(m, "esc")
	if m.screen != overviewScreen || m.match == nil {
		t.Fatalf("Esc on the flame chart: screen %d, match %+v; want the overview with the search", m.screen, m.match)
	}
	arrive(t, m)
	if got := lines(m)[0]; !strings.Contains(got, "/work/") {
		t.Errorf("back on the overview the title is %q", got)
	}
	// A search made on the flame chart is the overview's too.
	open(t, m, 0)
	search(m, "main.main")
	if m.screen != flameScreen {
		t.Fatal("a search on the flame chart left it")
	}
	for _, s := range spansNow(t, m) {
		if lit := s.Layer < G; lit != (s.Y == 0) {
			t.Errorf("searching main.main: the span %+v lit %v", s, lit)
		}
	}
	press(m, "esc")
	lit := 0
	for _, s := range spansNow(t, m) {
		if s.Layer < G {
			lit++
		}
	}
	if lit != 1 { // thread 0's one bar: main.main is on every stack of it
		t.Errorf("back on the overview %d spans are lit, want thread 0's one bar", lit)
	}
}

// The search line is the program's own to draw: the prompt, what is typed
// with the cursor on it, and before anything is typed a hint.
func TestTheSearchLineShowsWhatIsTypedAndItsCursor(t *testing.T) {
	m := smallModel(t, 100, 13)
	press(m, "/")
	if got := lines(m)[12]; !strings.HasPrefix(got, "/") || !strings.Contains(got, "function") {
		t.Errorf("the empty search line is %q, want the prompt and a hint", got)
	}
	press(m, "w", "o", "r", "k")
	if got := strings.TrimRight(lines(m)[12], " "); got != "/work" {
		t.Errorf("the search line is %q, want /work", got)
	}
	// The cursor is a cell in reverse: after the text, then on a letter.
	reversed := func() string {
		raw := strings.Split(m.View().Content, "\n")[12]
		i := strings.Index(raw, "\x1b[7m")
		if i < 0 {
			t.Fatalf("the search line %q has no cursor", raw)
		}
		rest := raw[i+len("\x1b[7m"):]
		return rest[:strings.Index(rest, "\x1b[")]
	}
	if got := reversed(); got != " " {
		t.Errorf("the cursor at the end is on %q, want a space after the text", got)
	}
	press(m, "left", "left")
	if got := reversed(); got != "r" {
		t.Errorf("the cursor two to the left is on %q, want r", got)
	}
	// The line's own keys edit it.
	press(m, "backspace", "x")
	if got := m.input.Value(); got != "wxrk" {
		t.Errorf("after backspace and x at the cursor: %q, want wxrk", got)
	}
	m.Update(tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
	if got := m.input.Value(); got != "rk" {
		t.Errorf("after ctrl+u: %q, want what was after the cursor, rk", got)
	}
	// A paste goes in as one line.
	m.Update(tea.PasteMsg{Content: "print\ner."})
	if got := m.input.Value(); got != "print er.rk" {
		t.Errorf("after a paste of two lines: %q, want print er.rk", got)
	}
	press(m, "enter")
	if m.match == nil || m.match.Query != "print er.rk" {
		t.Errorf("Enter applied %+v", m.match)
	}
}

// A search longer than the terminal is wide keeps its cursor on screen, and
// the line follows the terminal's width.
func TestALongSearchKeepsItsCursorOnScreen(t *testing.T) {
	m := smallModel(t, 100, 13)
	press(m, "/")
	for range 20 {
		press(m, "a", "b", "c", "d", "e", "f")
	}
	press(m, "Z")
	m.Update(tea.WindowSizeMsg{Width: 30, Height: 13})
	got := lines(m)[12]
	if w := ansi.StringWidth(got); w > 30 {
		t.Errorf("the search line is %d cells in a terminal of 30: %q", w, got)
	}
	if !strings.Contains(got, "defZ") || !strings.HasPrefix(got, "/") {
		t.Errorf("the search line %q does not show the prompt and the end of what was typed", got)
	}
	// With the cursor at the start, the start shows.
	m.Update(tea.KeyPressMsg{Code: 'a', Mod: tea.ModCtrl})
	got = lines(m)[12]
	if w := ansi.StringWidth(got); w > 30 || !strings.HasPrefix(got, "/abcdef") {
		t.Errorf("with the cursor at the start the search line is %q (%d cells)", got, w)
	}
}
