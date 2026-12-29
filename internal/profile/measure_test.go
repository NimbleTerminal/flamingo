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
