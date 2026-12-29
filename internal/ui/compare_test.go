// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

package ui

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"nimbleterminal.dev/flamingo/internal/folded"
	"nimbleterminal.dev/flamingo/internal/profile"
)

func foldedProfile(t testing.TB, text string) *profile.Profile {
	t.Helper()
	p, err := folded.Read(strings.NewReader(text))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// Before: 100 samples, 50 in work and 50 in parse, 10 of those in old.
// After, twice as long: 200 samples, 150 in work, 40 in parse and 10 in
// fresh, which is new.
const (
	beforeStacks = "main;work 50\nmain;parse 40\nmain;parse;old 10\n"
	afterStacks  = "main;work 150\nmain;parse 40\nmain;fresh 10\n"
)

func comparedModel(t *testing.T, width, height int) *Model {
	t.Helper()
	m, err := NewCompared(foldedProfile(t, beforeStacks), foldedProfile(t, afterStacks), "before.folded", "after.folded")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m.Close)
	m.Update(tea.WindowSizeMsg{Width: width, Height: height})
	arrive(t, m)
	return m
}

// binsNow is the step of each box's change, by the box's function.
func binsNow(m *Model) map[string]string {
	out := map[string]string{}
	for i, b := range m.boxes {
		out[m.p.Funcs[b.Func].Name] = diffBins[m.bins[i]].label
	}
	return out
}

// Two profiles open on the merged graph of the second, each box in the
// colour of how its share changed. The title names both and their totals,
// and says it is shares that are compared.
func TestTwoProfilesAreComparedByShare(t *testing.T) {
	m := comparedModel(t, 200, 16)
	if m.screen != graphScreen || !m.diff {
		t.Fatalf("two profiles open on screen %d", m.screen)
	}
	got := lines(m)
	if len(got) != 16 {
		t.Fatalf("%d lines in a terminal of 16", len(got))
	}
	wantTitle(t, m, "of after", "two profiles  merged flame graph of after  after.folded: 200  against before  before.folded: 100  by share")
	screen := strings.Join(got, "\n")
	for _, want := range []string{
		"two profiles, compared by share of each one's total: a change is the share after less the share before, in points  (v: before)",
		"■ −5 or more", "■ about the same", "■ +5 or more", "■ a function the other side has not",
	} {
		if !strings.Contains(screen, want) {
			t.Errorf("the screen has no %q:\n%s", want, screen)
		}
	}
	// The boxes are after's, and their colours the change of their share:
	// work from 50% to 75%, parse and what it calls from 50% to 20%.
	wantBoxes(t, m, "of after", "0 main 0-0", "1 work 0-0", "1 parse 0-0", "1 fresh 0-0")
	if want := map[string]string{"main": "about the same", "work": "+5 or more", "parse": "−5 or more", "fresh": "a function the other side has not"}; !reflect.DeepEqual(binsNow(m), want) {
		t.Errorf("the steps are %v, want %v", binsNow(m), want)
	}
	spans := spansNow(t, m)
	layers := map[uint16]bool{}
	for _, s := range spans {
		layers[s.Layer] = true
	}
	if !layers[binSame] || !layers[6] || !layers[0] || !layers[binOnly] || len(layers) != 4 || len(m.shownPaint().Layers) != 2*len(diffBins) {
		t.Errorf("the spans are on the layers %v of %d, want the four steps' of 16", layers, len(m.shownPaint().Layers))
	}
	press(m, "down")
	if got := lines(m)[1]; !strings.HasPrefix(got, "work  after 150, 75.0%  before 50.0%  change +25.0 points  ■ +5 or more") {
		t.Errorf("the line under the title is %q", got)
	}
	// It cannot be inverted: an inverted box is of many stacks.
	request := m.request
	press(m, "i")
	if m.inverted || m.request != request || strings.Contains(got[len(got)-1], "invert") {
		t.Errorf("i inverted the comparison, or the keys offer it: %q", got[len(got)-1])
	}

	// v is the other side: before's boxes, and the changes still after
	// less before.
	press(m, "v")
	wantTitle(t, m, "of before", "merged flame graph of before  before.folded: 100  against after  after.folded: 200  by share")
	wantBoxes(t, m, "of before", "0 main 0-0", "1 parse 0-0", "1 work 0-0", "2 old 0-0")
	if want := map[string]string{"main": "about the same", "work": "+5 or more", "parse": "−5 or more", "old": "a function the other side has not"}; !reflect.DeepEqual(binsNow(m), want) {
		t.Errorf("of before the steps are %v, want %v", binsNow(m), want)
	}
	if !strings.Contains(strings.Join(lines(m), "\n"), "(v: after)") {
		t.Error("of before, the screen does not say that v is after")
	}
	press(m, "v")
}

// The table of two profiles has every function of either, with its share
// before and after and the change, the largest change first.
func TestTheTableOfTwoProfiles(t *testing.T) {
	m := comparedModel(t, 200, 16)
	press(m, "t")
	got := lines(m)
	head := got[m.headerRows()]
	if !strings.Contains(head, "change ▾") || !strings.Contains(head, "self, before → after") || !strings.Contains(head, "total, before → after") {
		t.Errorf("the headings are %q", head)
	}
	var rows []string
	for _, l := range got[m.headerRows()+1 : len(got)-1] {
		if f := strings.Fields(l); len(f) > 0 {
			rows = append(rows, strings.Join(f, " "))
		}
	}
	want := []string{
		"▸ +25.0 50.0% → 75.0% +25.0 50.0% → 75.0% ■ other work",
		"-20.0 40.0% → 20.0% -30.0 50.0% → 20.0% ■ other parse",
		"-10.0 10.0% → 0.0% -10.0 10.0% → 0.0% ■ other old",
		"+5.0 0.0% → 5.0% +5.0 0.0% → 5.0% ■ other fresh",
		"0.0 0.0% → 0.0% 0.0 100.0% → 100.0% ■ other main",
	}
	if !reflect.DeepEqual(rows, want) {
		t.Errorf("the rows are\n%s\nwant\n%s", strings.Join(rows, "\n"), strings.Join(want, "\n"))
	}
	// Of the other side the rows say the same: before, then after.
	press(m, "v")
	if row := strings.Join(strings.Fields(lines(m)[m.headerRows()+1]), " "); row != want[0] {
		t.Errorf("of before the first row is %q, want it as it was", row)
	}
	press(m, "v", "s")
	if head := lines(m)[m.headerRows()]; !strings.Contains(head, "self, before → after ▾") || m.p.Funcs[m.funcs[0].Func].Name != "work" || m.p.Funcs[m.funcs[2].Func].Name != "fresh" {
		t.Errorf("by own share of after: %q, first %s", head, m.p.Funcs[m.funcs[0].Func].Name)
	}
	press(m, "s", "s", "s")
	if m.sortBy != byChange {
		t.Errorf("after four orders the order is %d, want by change again", m.sortBy)
	}
	// A function's callers and callees are of the side on screen, in the
	// groups' colours.
	press(m, "down", "c")
	wantBoxes(t, m, "callers of parse", "0 main 0-0", "1 parse 0-0")
	if m.byChangeColoured() || len(m.shownPaint().Layers) != 2*len(m.grouping.Names) {
		t.Error("a function's callers and callees are coloured by change")
	}
	press(m, "esc", "f")
	if m.screen != graphScreen || !m.byChangeColoured() {
		t.Errorf("back on the graph the screen is %d, coloured by change %v", m.screen, m.byChangeColoured())
	}
}

// Waiting is left out of both sides, a search dims, and e writes the side
// on screen.
func TestTwoProfilesWithoutWaitingSearchedAndWritten(t *testing.T) {
	m, err := NewCompared(foldedProfile(t, "main;work 50\nmain;runtime.futex 50\n"), foldedProfile(t, "main;work 50\nmain;runtime.futex 150\n"), "a.folded", "b.folded")
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	m.Update(tea.WindowSizeMsg{Width: 200, Height: 16})
	arrive(t, m)
	if got := binsNow(m)["work"]; got != "−5 or more" {
		t.Errorf("with waiting counted, work is %q: from a half to a quarter", got)
	}
	press(m, "w")
	wantTitle(t, m, "without waiting", "b.folded: 50  against before  a.folded: 50  by share without waiting (by name)")
	if got := binsNow(m)["work"]; got != "about the same" {
		t.Errorf("without waiting, work is %q: all of both", got)
	}
	out := saving(m)
	press(m, "e")
	if len(*out) != 1 || (*out)[0].name != "b.folded" || (*out)[0].data != "main;work 50\n" {
		t.Errorf("e wrote %+v", *out)
	}
	press(m, "w")
	search(m, "futex")
	dim := 0
	for _, s := range spansNow(t, m) {
		if int(s.Layer) >= len(diffBins) {
			dim++
		}
	}
	if dim != 2 {
		t.Errorf("%d boxes are dimmed under a search for futex, want main and work", dim)
	}
	// Two profiles with nothing in them cannot be compared, and one with
	// times is compared with one without by their shares.
	empty := &profile.Profile{Interval: 1, Measures: []profile.Measure{{Name: "samples", Unit: "count"}}}
	if _, err := NewCompared(empty, empty, "a", "b"); !errors.Is(err, ErrNothingToCompare) {
		t.Errorf("two empty profiles: %v", err)
	}
	mixed, err := NewCompared(readProfile(t, "small.json"), foldedProfile(t, "main.main;main.work 3\nmain.main 1\n"), "small.json", "counted")
	if err != nil {
		t.Fatal(err)
	}
	defer mixed.Close()
	mixed.Update(tea.WindowSizeMsg{Width: 200, Height: 16})
	if got := lines(mixed)[0]; !strings.Contains(got, "counted: 4  against before  small.json: 12.00 ms  by share") {
		t.Errorf("of a profile with times against one without, the title is %q", got)
	}
}
