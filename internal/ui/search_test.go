package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"flamingo/internal/profile"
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
	gen, request := m.gen, m.request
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
	if m.match != nil || m.gen != gen {
		t.Error("the search was applied before Enter")
	}
	press(m, "enter")
	if m.searching || m.match == nil || m.match.Query != "work" {
		t.Fatalf("after Enter: searching %v, match %+v", m.searching, m.match)
	}
	if m.gen == gen || m.request == request {
		t.Error("a search asked for no new spans or no new picture")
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
	for _, s := range m.spans {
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
	_, cmd := m.Update(tea.KeyPressMsg{Code: 'q', Text: "q"})
	if msg := runOne(cmd); msg != nil {
		if _, quit := msg.(tea.QuitMsg); quit {
			t.Fatal("q while searching quit the program")
		}
	}
	press(m, "w", "+", "0", "h", "j", "/")
	if got := m.input.Value(); got != "qw+0hj/" {
		t.Errorf("the input holds %q, want the keys typed: qw+0hj/", got)
	}
	if m.hideWaiting || m.win != win || m.top != 0 {
		t.Error("a key typed into the search also did what it does outside it")
	}
	// Ctrl+C still quits.
	_, cmd = m.Update(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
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
		if len(m.spans) == 0 {
			t.Fatalf("searching %q left no spans", query)
		}
		for _, s := range m.spans {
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
	gen := m.gen
	press(m, "enter")
	if m.match != nil || m.gen == gen {
		t.Errorf("Enter on an empty input: match %+v, new spans %v; want the search cleared", m.match, m.gen != gen)
	}
	if got := lines(m)[0]; strings.Contains(got, "function") {
		t.Errorf("with no search the title is %q", got)
	}
	// Esc on the overview clears a search.
	search(m, "main")
	gen = m.gen
	press(m, "esc")
	if m.match != nil || m.gen == gen || m.screen != overviewScreen {
		t.Errorf("Esc on the overview with a search: match %+v", m.match)
	}
	// Spaces alone are no search.
	search(m, "   ")
	if m.match != nil {
		t.Errorf("a search for spaces: %+v", m.match)
	}
}

func TestASearchSurvivesOpeningAThread(t *testing.T) {
	m := smallModel(t, 99, 13)
	search(m, "work")
	arrive(t, m)
	open(t, m, 0)
	if m.match == nil || m.match.Query != "work" {
		t.Fatal("opening a thread lost the search")
	}
	G := uint16(len(m.grouping.Names))
	main := uint16(m.grouping.Of[m.boxes[0].Func])
	for i, s := range m.spans {
		name := m.p.Funcs[m.boxes[i].Func].Name
		if want := map[string]uint16{"main.main": G + main, "main.work": main}[name]; s.Layer != want {
			t.Errorf("the box of %s is on layer %d, want %d", name, s.Layer, want)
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
	for i, s := range m.spans {
		if lit := s.Layer < G; lit != (m.p.Funcs[m.boxes[i].Func].Name == "main.main") {
			t.Errorf("searching main.main: the box of %s lit %v", m.p.Funcs[m.boxes[i].Func].Name, lit)
		}
	}
	press(m, "esc")
	lit := 0
	for _, s := range m.spans {
		if s.Layer < G {
			lit++
		}
	}
	if lit != 1 { // thread 0's one bar: main.main is on every stack of it
		t.Errorf("back on the overview %d spans are lit, want thread 0's one bar", lit)
	}
}

// runOne runs a command once and returns its message. A batch, which a key
// typed into the search makes, comes back as it is: its commands, the
// cursor's blink among them, are not run.
func runOne(cmd tea.Cmd) tea.Msg {
	if cmd == nil {
		return nil
	}
	return cmd()
}
