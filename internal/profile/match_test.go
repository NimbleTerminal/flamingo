// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

package profile_test

import (
	"math"
	"reflect"
	"testing"

	. "nimbleterminal.dev/flamingo/internal/profile"
)

func TestMatchIsAPlainSubstringIgnoringCase(t *testing.T) {
	p, _ := load(t, "small.json")
	for query, want := range map[string]int{
		"WORK": 1, "work": 1, "main": 2, "main.main": 1, "futex": 1, "RunTime.": 1, ".": 3, "": -1, "  ": -1,
		// Characters that mean something in a regular expression are themselves.
		"[": 0, "(*printer).": 0, "main.*": 0, "^main": 0, "\\": 0, "main\\.work": 0,
		" work ":           1, // spaces around a query are not part of it
		"no such function": 0,
	} {
		m := NewMatch(p, query)
		if want < 0 {
			if m != nil {
				t.Errorf("NewMatch(%q) = %+v, want no search", query, m)
			}
			continue
		}
		if m == nil || m.Count != want {
			t.Errorf("NewMatch(%q) matches %v functions, want %d", query, m, want)
		}
	}
	if m := NewMatch(p, " Work "); m.Query != "Work" {
		t.Errorf("the query is kept as %q, want it trimmed and as typed: Work", m.Query)
	}
}

func TestAStackMatchesWhenAnyFrameDoes(t *testing.T) {
	p, _ := load(t, "small.json")
	main, worker := p.Threads[0].Entries, p.Threads[1].Entries
	m := NewMatch(p, "main.main")
	if !m.Stack(main[0].Stack) || !m.Stack(main[2].Stack) {
		t.Error("main.main is on both of thread 0's stacks, and one does not match")
	}
	if m.Stack(worker[0].Stack) {
		t.Error("thread 1's stack matches main.main, which is not on it")
	}
	if m.Stack(NoStack) {
		t.Error("no stack matches a search")
	}
	// A match on the leaf alone leaves its caller's own stack unmatched.
	m = NewMatch(p, "work")
	if !m.Stack(main[0].Stack) || m.Stack(main[2].Stack) {
		t.Error("work: want main>work matched and main alone not")
	}
	if !m.Funcs[p.Stacks[main[0].Stack].Func] || m.Funcs[p.Stacks[main[2].Stack].Func] {
		t.Error("work: want the function main.work matched and main.main not")
	}
	var none *Match
	if !none.Stack(main[0].Stack) || !none.Stack(NoStack) {
		t.Error("with no search everything matches")
	}
}

func TestShare(t *testing.T) {
	p, runs := load(t, "small.json")
	// work is on the stack for 4 ms of thread 0, of 5 + 7 = 12 ms covered.
	if got := NewMatch(p, "work").Share(runs); math.Abs(got-1.0/3) > 1e-9 {
		t.Errorf("the share of work is %v, want 1/3", got)
	}
	if got := NewMatch(p, "[").Share(runs); got != 0 {
		t.Errorf("the share of a search that matches nothing is %v", got)
	}
	if got := NewMatch(p, ".").Share(runs); got != 1 {
		t.Errorf("the share of a search that matches everything is %v", got)
	}
	if got := NewMatch(p, "work").Share(nil); got != 0 {
		t.Errorf("the share of nothing covered is %v", got)
	}
}

func TestBarsSplitWhereTheMatchChanges(t *testing.T) {
	p, runs := load(t, "small.json")
	g := NewGrouping(p, runs, 12)
	main := g.Of[p.Stacks[p.Threads[0].Entries[0].Stack].Func]
	want := []Bar{
		{Start: 0, End: 2 * ms, Group: main, Matched: true},
		{Start: 2 * ms, End: 3 * ms, Group: main, Matched: false},
		{Start: 3 * ms, End: 5 * ms, Group: main, Matched: true},
	}
	if got := Bars(p, runs[0], g, NewMatch(p, "work")); !reflect.DeepEqual(got, want) {
		t.Errorf("bars %+v\nwant %+v", got, want)
	}
}

func TestAFunctionMatchesByItsOwnName(t *testing.T) {
	p, _ := load(t, "small.json")
	work := p.Stacks[p.Threads[0].Entries[0].Stack].Func
	root := p.Stacks[p.Threads[0].Entries[2].Stack].Func
	m := NewMatch(p, "work")
	if !m.Func(work) || m.Func(root) {
		t.Errorf("work: main.work %v and main.main %v, want true and false", m.Func(work), m.Func(root))
	}
	var none *Match
	if !none.Func(root) {
		t.Error("with no search every function matches")
	}
}
