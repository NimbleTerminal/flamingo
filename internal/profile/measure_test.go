// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

package profile_test

import (
	"reflect"
	"testing"

	. "nimbleterminal.dev/flamingo/internal/profile"
)

// untimed is mergeProfile's functions and stacks with no threads: what a
// file with no times gives, weighed two ways.
func untimed() *Profile {
	p, runs := mergeProfile()
	w := Weigh(p, runs, Everything(), Filter{})
	p.Threads = nil
	counts := make([]uint64, len(w.Self))
	for s, v := range w.Self {
		counts[s] = v / ms * 3
	}
	p.Measures = []Measure{
		{Name: "samples", Unit: "count", Self: counts, NoStack: 3},
		{Name: "cpu", Unit: "nanoseconds", Self: w.Self, NoStack: w.NoStack},
	}
	return p
}

// A profile with measures has no times, and a measure is weights as a
// selection's are: every merged view is made from them.
func TestAProfileWithMeasuresIsUntimed(t *testing.T) {
	timed, _ := mergeProfile()
	if !timed.Timed() {
		t.Error("a profile of threads and no measures is not timed")
	}
	p := untimed()
	if p.Timed() {
		t.Fatal("a profile with measures is timed")
	}
	w := p.Measures[1].Weights()
	if w.Total != 10*ms || w.NoStack != ms {
		t.Errorf("the cpu measure's weights are %d in all and %d with no stack, want 10 ms and 1 ms", w.Total, w.NoStack)
	}
	sameLines(t, "merged", dump(p, Merged(p, w)), `
(all) 1 10
  main.main 1 9
    main.work 3 3
    runtime.futex 3 3
    main.rec 0 2
      main.rec 1 2
        main.leaf 1 1
`)
	if got := p.Measures[0].Weights().Total; got != 30 {
		t.Errorf("the samples measure's total is %d, want 30", got)
	}
	// The weights are their own: changing them changes no measure.
	w.Self[0] = 99
	if p.Measures[1].Self[0] == 99 {
		t.Error("a measure's weights share its numbers")
	}
}

// Filtered keeps of any weights what a filter counts, as Weigh does of a
// selection's runs.
func TestFilteredWeights(t *testing.T) {
	p, runs := mergeProfile()
	g := NewGrouping(p, runs, 12)
	all := Weigh(p, runs, Everything(), Filter{})
	for _, f := range []Filter{{}, {HideWaiting: g}, {Focus: NewMatch(p, "rec")}, {HideWaiting: g, Focus: NewMatch(p, "main.main")}} {
		if got, want := all.Filtered(p, f), Weigh(p, runs, Everything(), f); !reflect.DeepEqual(got, want) {
			t.Errorf("filtered by %+v:\n got %+v\nwant %+v", f, got, want)
		}
	}
	if got := all.Filtered(p, Filter{}); &got.Self[0] == &all.Self[0] {
		t.Error("weights filtered by nothing share the numbers they came from")
	}
}

// A grouping from weights gives the groups with the most own weight their
// colours, as one from runs does.
func TestGroupingOfWeights(t *testing.T) {
	p, runs := mergeProfile()
	want := NewGrouping(p, runs, 12)
	got := NewGroupingOf(p, Weigh(p, runs, Everything(), Filter{}), 12)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("grouping of the weights %+v\nwant, as of the runs, %+v", got, want)
	}
}

func TestCleanName(t *testing.T) {
	for in, want := range map[string]string{"main.work": "main.work", "a\x1b[2Jb": "a\ufffd[2Jb", "line\nbreak\ttab": "line\ufffdbreak\ufffdtab", "": "", "世界": "世界"} {
		if got := CleanName(in); got != want {
			t.Errorf("CleanName(%q) = %q, want %q", in, got, want)
		}
	}
}

// Two profiles made one keep each side's weights, stack for stack, and a
// function or a stack that both have is one.
func TestCompareMakesOneProfileOfTwo(t *testing.T) {
	p, runs := mergeProfile()
	before := Side{P: p, W: Weigh(p, runs, Everything(), Filter{}), Name: "before", Unit: "nanoseconds"}
	// After: another profile, of some of the same stacks and one of its own.
	q := &Profile{Interval: 1, Funcs: []Func{{Name: "main.fresh"}, {Name: "main.work"}, {Name: "main.main"}}}
	root := q.Intern(NoStack, 2)
	work, fresh := q.Intern(root, 1), q.Intern(root, 0)
	self := make([]uint64, len(q.Stacks))
	self[work], self[fresh] = 30, 10
	after := Side{P: q, W: (Measure{Self: self, NoStack: 2}).Weights(), Name: "after", Unit: "count"}

	c := Compare(before, after)
	if c.Timed() || len(c.Measures) != 2 || c.Shown != 1 || c.Measures[0].Name != "before" || c.Measures[1].Unit != "count" {
		t.Fatalf("the two as one: timed %v, measures %+v, shown %d", c.Timed(), c.Measures, c.Shown)
	}
	// Before has five functions on its stacks and one that is on none.
	if len(c.Funcs) != 6 || len(c.Stacks) != len(p.Stacks)+1 {
		t.Errorf("%d functions and %d stacks, want 6 and %d: before's that are on a stack, and main.fresh and its stack", len(c.Funcs), len(c.Stacks), len(p.Stacks)+1)
	}
	for _, m := range c.Measures {
		if len(m.Self) != len(c.Stacks) {
			t.Fatalf("the measure %s has %d weights for %d stacks", m.Name, len(m.Self), len(c.Stacks))
		}
	}
	// Each side's tree is the tree it had.
	if got, want := dump(c, Merged(c, c.Measures[0].Weights())), dump(p, Merged(p, before.W)); !reflect.DeepEqual(got, want) {
		t.Errorf("before, in the one profile:\n%v\nwant\n%v", got, want)
	}
	sameLines(t, "after, in the one profile", dump(c, Merged(c, c.Measures[1].Weights())), `
(all) 0 0
  main.main 0 0
    main.work 0 0
    main.fresh 0 0
`)
	if w := c.Measures[1].Weights(); w.Total != 42 || w.NoStack != 2 {
		t.Errorf("after adds up to %d, %d of it with no stack; want 42 and 2", w.Total, w.NoStack)
	}
	// The same stack of the two sides is one stack: main>work.
	bt, at := c.Measures[0].Weights().Totals(c), c.Measures[1].Weights().Totals(c)
	both := 0
	for s := range c.Stacks {
		if bt[s] > 0 && at[s] > 0 {
			both++
		}
	}
	if both != 2 {
		t.Errorf("%d stacks have weight on both sides, want main and main>work", both)
	}
	// And a node of the merged tree names its stack.
	tree := Merged(c, c.Measures[1].Weights())
	for n, node := range tree.Nodes {
		if (n == 0) != (node.Stack == NoStack) || (n > 0 && at[node.Stack] != node.Total) {
			t.Errorf("node %d, %+v, is of stack %d, whose total is not its own", n, node, node.Stack)
		}
	}
}
