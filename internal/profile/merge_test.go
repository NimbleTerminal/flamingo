// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

package profile_test

import (
	"fmt"
	"math"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	. "nimbleterminal.dev/flamingo/internal/profile"
)

// mergeProfile is three threads over six functions, one of them recursive
// and one never run:
//
//	thread 0  0–2 ms main>work, 2–3 main, 3–4 main>futex, 4–5 main>rec>rec, 5–6 main>rec>rec>leaf
//	thread 1  0–2 ms main>futex, and after a hole 100–101 main>work
//	thread 2  0–1 ms with no stack
func mergeProfile() (*Profile, [][]Run) {
	p := &Profile{Interval: ms, Funcs: []Func{
		{Name: "main.main"}, {Name: "main.work"}, {Name: "runtime.futex"}, {Name: "main.rec"}, {Name: "main.leaf"}, {Name: "main.unused"},
	}, Threads: make([]Thread, 3)}
	root := p.Intern(NoStack, 0)
	work, futex := p.Intern(root, 1), p.Intern(root, 2)
	rec := p.Intern(p.Intern(root, 3), 3)
	leaf := p.Intern(rec, 4)
	run := func(start, end uint64, s StackID) Run {
		return Run{Start: start * ms, End: end * ms, Stack: s, Count: 1}
	}
	return p, [][]Run{
		{run(0, 2, work), run(2, 3, root), run(3, 4, futex), run(4, 5, rec), run(5, 6, leaf)},
		{run(0, 2, futex), run(100, 101, work)},
		{run(0, 1, NoStack)},
	}
}

// byName is a selection's time by the name of the stack's last function, in
// tenths of a millisecond, with "(none)" for the time with no stack and
// "(all)" for the total.
func byName(p *Profile, w *Weights) map[string]uint64 {
	const tenth = ms / 10
	out := map[string]uint64{"(all)": w.Total / tenth}
	if w.NoStack > 0 {
		out["(none)"] = w.NoStack / tenth
	}
	for s, self := range w.Self {
		if self > 0 {
			name := strings.Join(pathNames(p, StackID(s)), ">")
			out[name] += self / tenth
		}
	}
	return out
}

func pathNames(p *Profile, s StackID) []string {
	var names []string
	for _, f := range p.Path(s) {
		names = append(names, strings.TrimPrefix(strings.TrimPrefix(p.Funcs[f].Name, "main."), "runtime."))
	}
	return names
}

// Time is what the runs cover of the range, on the threads that are in: a
// run over the edge of the range is cut there, and a hole counts for
// nothing.
func TestWeighCountsWhatTheRunsCoverOfASelection(t *testing.T) {
	p, runs := mergeProfile()
	for _, tc := range []struct {
		name string
		sel  Selection
		want map[string]uint64
	}{
		{"everything", Everything(),
			map[string]uint64{"(all)": 100, "(none)": 10, "main": 10, "main>work": 30, "main>futex": 30, "main>rec>rec": 10, "main>rec>rec>leaf": 10}},
		{"a range that cuts two runs, on one thread", Selection{Start: ms / 2, End: 2*ms + ms/2, Threads: []bool{true, false, false}},
			map[string]uint64{"(all)": 20, "main>work": 15, "main": 5}},
		{"a hole", Selection{Start: 2 * ms, End: 100 * ms, Threads: []bool{false, true, false}}, map[string]uint64{"(all)": 0}},
		{"two threads of three", Selection{End: math.MaxUint64, Threads: []bool{false, true, true}},
			map[string]uint64{"(all)": 40, "(none)": 10, "main>futex": 20, "main>work": 10}},
		{"threads the profile does not have", Selection{End: math.MaxUint64, Threads: []bool{true}},
			map[string]uint64{"(all)": 60, "main": 10, "main>work": 20, "main>futex": 10, "main>rec>rec": 10, "main>rec>rec>leaf": 10}},
		{"a range of nothing", Selection{Start: 3 * ms, End: 3 * ms}, map[string]uint64{"(all)": 0}},
		{"a range the wrong way round", Selection{Start: 5 * ms, End: ms}, map[string]uint64{"(all)": 0}},
	} {
		if got := byName(p, Weigh(p, runs, tc.sel, Filter{})); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s:\n got %v\nwant %v", tc.name, got, tc.want)
		}
	}
	// A range of one nanosecond is one nanosecond of each thread that was
	// sampled then.
	if w := Weigh(p, runs, Selection{Start: ms / 2, End: ms/2 + 1}, Filter{}); w.Total != 3 || w.NoStack != 1 {
		t.Errorf("one nanosecond of three threads is %d ns, %d of it with no stack; want 3 and 1", w.Total, w.NoStack)
	}
	if !Everything().Has(7) || (Selection{Threads: []bool{false, true}}).Has(0) || !(Selection{Threads: []bool{false, true}}).Has(1) || (Selection{Threads: []bool{true}}).Has(1) {
		t.Error("Has: every thread is in a selection with no set of them, and otherwise those the set says")
	}
}

// Hiding waiting leaves out the time that ends in a waiting function, and a
// focus keeps only the time with a match on the stack.
func TestWeighLeavesOutWaitingAndKeepsAFocus(t *testing.T) {
	p, runs := mergeProfile()
	g := NewGrouping(p, runs, 12)
	rec := NewMatch(p, "REC")
	for _, tc := range []struct {
		name string
		f    Filter
		want map[string]uint64
	}{
		{"without waiting", Filter{HideWaiting: g},
			map[string]uint64{"(all)": 70, "(none)": 10, "main": 10, "main>work": 30, "main>rec>rec": 10, "main>rec>rec>leaf": 10}},
		{"only rec", Filter{Focus: rec}, map[string]uint64{"(all)": 20, "main>rec>rec": 10, "main>rec>rec>leaf": 10}},
		{"only main, without waiting", Filter{HideWaiting: g, Focus: NewMatch(p, "main.main")},
			map[string]uint64{"(all)": 60, "main": 10, "main>work": 30, "main>rec>rec": 10, "main>rec>rec>leaf": 10}},
		{"only what nothing is called", Filter{Focus: NewMatch(p, "no such function")}, map[string]uint64{"(all)": 0}},
	} {
		if got := byName(p, Weigh(p, runs, Everything(), tc.f)); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s:\n got %v\nwant %v", tc.name, got, tc.want)
		}
	}
	all := Weigh(p, runs, Everything(), Filter{})
	if got := all.Matched(rec); got != 2*ms {
		t.Errorf("of everything, %d ns has rec on the stack, want 2 ms", got)
	}
	if got := all.Matched(nil); got != all.Total {
		t.Errorf("with no search %d ns matches, want all %d", got, all.Total)
	}
}

// dump is a tree as lines, a node each, indented by its depth: the
// function, its own time and its total, in milliseconds.
func dump(p *Profile, t *Tree) []string {
	var out []string
	var walk func(n NodeID, indent int)
	walk = func(n NodeID, indent int) {
		node := t.Nodes[n]
		name := "(all)"
		if node.Func != NoFunc {
			name = p.Funcs[node.Func].Name
		}
		out = append(out, fmt.Sprintf("%s%s %d %d", strings.Repeat("  ", indent), name, node.Self/ms, node.Total/ms))
		for _, c := range node.Children {
			walk(c, indent+1)
		}
	}
	walk(0, 0)
	return out
}

func sameLines(t *testing.T, what string, got []string, want string) {
	t.Helper()
	if w := strings.Split(strings.Trim(want, "\n"), "\n"); !reflect.DeepEqual(got, w) {
		t.Errorf("%s:\n%s\nwant:\n%s", what, strings.Join(got, "\n"), strings.Join(w, "\n"))
	}
}

func TestTheMergedTreeAndItsInverse(t *testing.T) {
	p, runs := mergeProfile()
	w := Weigh(p, runs, Everything(), Filter{})
	// Callers above callees, the heaviest child first and of equals the
	// first by name. The time with no stack is the root's own.
	sameLines(t, "merged", dump(p, Merged(p, w)), `
(all) 1 10
  main.main 1 9
    main.work 3 3
    runtime.futex 3 3
    main.rec 0 2
      main.rec 1 2
        main.leaf 1 1
`)
	// Inverted, the function a stack ends in is first and its callers are
	// below it: a node's own time is the time whose stack began there.
	sameLines(t, "inverted", dump(p, Inverted(p, w)), `
(all) 1 10
  main.work 0 3
    main.main 3 3
  runtime.futex 0 3
    main.main 3 3
  main.leaf 0 1
    main.rec 0 1
      main.rec 0 1
        main.main 1 1
  main.main 1 1
  main.rec 0 1
    main.rec 0 1
      main.main 1 1
`)
	if got := Merged(p, w).Total(); got != 10*ms {
		t.Errorf("the merged tree's total is %d ns, want 10 ms", got)
	}
	// A selection with nothing in it is a root and no more.
	empty := Weigh(p, runs, Selection{}, Filter{})
	sameLines(t, "merged, of nothing", dump(p, Merged(p, empty)), "(all) 0 0")
	sameLines(t, "inverted, of nothing", dump(p, Inverted(p, empty)), "(all) 0 0")
}

// A function's total is the time it is anywhere on the stack: a stretch in
// which it is there twice, calling itself, counts once.
func TestFunctionsCountARecursiveFunctionOnce(t *testing.T) {
	p, runs := mergeProfile()
	got := Functions(p, Weigh(p, runs, Everything(), Filter{}))
	want := []FuncWeight{
		{Func: 0, Self: 1 * ms, Total: 9 * ms}, // main.main
		{Func: 1, Self: 3 * ms, Total: 3 * ms}, // main.work
		{Func: 2, Self: 3 * ms, Total: 3 * ms}, // runtime.futex
		{Func: 3, Self: 1 * ms, Total: 2 * ms}, // main.rec: on two stacks, twice on each
		{Func: 4, Self: 1 * ms, Total: 1 * ms}, // main.leaf
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("functions %+v\nwant      %+v", got, want)
	}
	if got := Functions(p, Weigh(p, runs, Selection{}, Filter{})); len(got) != 0 {
		t.Errorf("the functions of nothing are %+v", got)
	}
}

func TestCallersAndCallees(t *testing.T) {
	p, runs := mergeProfile()
	w := Weigh(p, runs, Everything(), Filter{})
	// What a function calls, from the outermost of its frames on a stack.
	sameLines(t, "callees of rec", dump(p, Callees(p, w, 3)), `
main.rec 0 2
  main.rec 1 2
    main.leaf 1 1
`)
	// What calls it, from that same frame up: its caller first. A node's
	// own time is the time whose stack began there.
	sameLines(t, "callers of rec", dump(p, Callers(p, w, 3)), `
main.rec 0 2
  main.main 2 2
`)
	sameLines(t, "callers of leaf", dump(p, Callers(p, w, 4)), `
main.leaf 0 1
  main.rec 0 1
    main.rec 0 1
      main.main 1 1
`)
	sameLines(t, "callees of main", dump(p, Callees(p, w, 0)), `
main.main 1 9
  main.work 3 3
  runtime.futex 3 3
  main.rec 0 2
    main.rec 1 2
      main.leaf 1 1
`)
	sameLines(t, "callers of main", dump(p, Callers(p, w, 0)), "main.main 9 9")
	sameLines(t, "callees of work", dump(p, Callees(p, w, 1)), "main.work 3 3")
	// A function with no time, and one the profile does not have.
	sameLines(t, "callees of unused", dump(p, Callees(p, w, 5)), "main.unused 0 0")
	sameLines(t, "callers of unused", dump(p, Callers(p, w, 5)), "main.unused 0 0")
	for _, f := range []FuncID{NoFunc, 99} {
		if tr := Callees(p, w, f); len(tr.Nodes) != 1 || tr.Total() != 0 {
			t.Errorf("the callees of function %d are %+v", f, tr.Nodes)
		}
		if tr := Callers(p, w, f); len(tr.Nodes) != 1 || tr.Total() != 0 {
			t.Errorf("the callers of function %d are %+v", f, tr.Nodes)
		}
	}
}

// A tree's boxes are its nodes laid out for a flame graph: a child inside
// its parent, the heaviest first, as wide as its total. A root that is no
// function has no box.
func TestATreesBoxes(t *testing.T) {
	p, runs := mergeProfile()
	w := Weigh(p, runs, Everything(), Filter{})
	tr := Merged(p, w)
	boxes, nodes := tr.Boxes()
	want := []namedBox{
		{"main.main", 0, 0, 9 * ms},
		{"main.work", 1, 0, 3 * ms}, {"runtime.futex", 1, 3 * ms, 6 * ms}, {"main.rec", 1, 6 * ms, 8 * ms},
		{"main.rec", 2, 6 * ms, 8 * ms},
		{"main.leaf", 3, 6 * ms, 7 * ms},
	}
	if got := named(p, boxes); !reflect.DeepEqual(got, want) {
		t.Errorf("boxes %v\nwant  %v", got, want)
	}
	for i, n := range nodes {
		if node := tr.Nodes[n]; node.Func != boxes[i].Func || node.Total != boxes[i].End-boxes[i].Start || node.Depth != boxes[i].Depth {
			t.Errorf("box %d, %+v, is said to be of the node %+v", i, boxes[i], node)
		}
	}
	// A root that is a function has the first row.
	boxes, _ = Callees(p, w, 3).Boxes()
	want = []namedBox{{"main.rec", 0, 0, 2 * ms}, {"main.rec", 1, 0, 2 * ms}, {"main.leaf", 2, 0, ms}}
	if got := named(p, boxes); !reflect.DeepEqual(got, want) {
		t.Errorf("the boxes of rec's callees %v\nwant %v", got, want)
	}
	if boxes, nodes := Merged(p, Weigh(p, runs, Selection{}, Filter{})).Boxes(); len(boxes) != 0 || len(nodes) != 0 {
		t.Errorf("a tree of nothing has the boxes %v", boxes)
	}
}

// What must hold of any selection of any profile, on the fixtures.
func TestMergeProperties(t *testing.T) {
	for _, name := range []string{"small.json", "chronon-slice.json"} {
		p, runs := load(t, name)
		checkMergeProperties(t, p, runs, Everything(), "print")
		x0, x1 := extent(runs)
		third := (x1 - x0) / 3
		checkMergeProperties(t, p, runs, Selection{Start: x0 + third, End: x1 - third}, "runtime")
		checkMergeProperties(t, p, runs, Selection{Start: x0 + third/2, End: x0 + third, Threads: []bool{true, false, true}}, "main")
		checkOneThread(t, p, runs)
	}
}

// The same of the whole capture the slice was cut from, where it is on disk
// (it is not committed), with how long each step takes.
func TestMergePropertiesOfTheLocalCapture(t *testing.T) {
	if _, err := os.Stat("../../testdata/local/out.gecko"); err != nil {
		t.Skip("no testdata/local/out.gecko")
	}
	started := time.Now()
	p, runs := load(t, "local/out.gecko")
	covered := 0
	for _, thread := range runs {
		covered += len(thread)
	}
	t.Logf("read and covered in %v: %d threads, %d runs, %d functions, %d stacks", time.Since(started), len(p.Threads), covered, len(p.Funcs), len(p.Stacks))
	step := func(what string, f func()) {
		best := time.Duration(math.MaxInt64)
		for range 5 {
			started := time.Now()
			f()
			best = min(best, time.Since(started))
		}
		t.Logf("%-28s %v", what, best)
	}
	var w *Weights
	var top []FuncWeight
	step("weigh all of it", func() { w = Weigh(p, runs, Everything(), Filter{}) })
	step("the merged tree", func() { Merged(p, w) })
	step("its boxes", func() { Merged(p, w).Boxes() })
	step("the inverted tree", func() { Inverted(p, w) })
	step("the function table", func() { top = Functions(p, w) })
	step("callers of the heaviest", func() { Callers(p, w, top[0].Func) })
	step("callees of the heaviest", func() { Callees(p, w, top[0].Func) })
	step("all of it, from the runs", func() {
		w := Weigh(p, runs, Everything(), Filter{})
		Merged(p, w).Boxes()
		Functions(p, w)
	})
	t.Logf("%d nodes merged, %d inverted, %d functions with time, the heaviest %s", len(Merged(p, w).Nodes), len(Inverted(p, w).Nodes), len(top), p.Funcs[top[0].Func].Name)
	checkMergeProperties(t, p, runs, Everything(), "printer")
	x0, x1 := extent(runs)
	checkMergeProperties(t, p, runs, Selection{Start: x0 + (x1-x0)/2, End: x0 + (x1-x0)/2 + (x1-x0)/10}, "runtime")
	checkOneThread(t, p, runs)
}

// extent is the time from the first run's start to the last's end.
func extent(runs [][]Run) (x0, x1 uint64) {
	x0 = math.MaxUint64
	for _, thread := range runs {
		if n := len(thread); n > 0 {
			x0, x1 = min(x0, thread[0].Start), max(x1, thread[n-1].End)
		}
	}
	return min(x0, x1), x1
}

// checkOneThread checks that a thread's merged tree over all time is its
// busy time and its waiting, and without waiting its busy time alone.
func checkOneThread(t *testing.T, p *Profile, runs [][]Run) {
	t.Helper()
	g := NewGrouping(p, runs, 12)
	for i, thread := range runs {
		waiting := uint64(0)
		for _, r := range thread {
			if g.OfStack(p, r.Stack) == g.Waiting {
				waiting += r.End - r.Start
			}
		}
		one := Everything()
		one.Threads = make([]bool, len(runs))
		one.Threads[i] = true
		busy := Busy(thread, p, g)
		if got := Merged(p, Weigh(p, runs, one, Filter{})).Total(); got != busy+waiting {
			t.Errorf("thread %d: its merged tree's total is %d ns, and its busy time and its waiting %d + %d", i, got, busy, waiting)
		}
		if got := Merged(p, Weigh(p, runs, one, Filter{HideWaiting: g})).Total(); got != busy {
			t.Errorf("thread %d: without waiting its merged tree's total is %d ns, and its busy time %d", i, got, busy)
		}
	}
}

// checkMergeProperties checks what must hold of a selection of a profile,
// with no filter, without waiting, under a focus on query, and under both:
// the weights are the time the runs cover of it, and the merged tree, its
// inverse, the function table and the callers and callees of its functions
// all account for exactly that time.
func checkMergeProperties(t *testing.T, p *Profile, runs [][]Run, sel Selection, query string) {
	t.Helper()
	g := NewGrouping(p, runs, 12)
	m := NewMatch(p, query)
	filters := []Filter{{}, {HideWaiting: g}}
	if m != nil {
		filters = append(filters, Filter{Focus: m}, Filter{HideWaiting: g, Focus: m})
	}
	for fi, f := range filters {
		what := fmt.Sprintf("selection %d to %d of %v, filter %d", sel.Start, sel.End, sel.Threads, fi)
		w := Weigh(p, runs, sel, f)

		// The weights, against the runs.
		self, none := make([]uint64, len(p.Stacks)), uint64(0)
		for ti, thread := range runs {
			if !sel.Has(ti) {
				continue
			}
			for _, r := range thread {
				start, end := max(r.Start, sel.Start), min(r.End, sel.End)
				if start >= end || (f.HideWaiting != nil && g.OfStack(p, r.Stack) == g.Waiting) || (f.Focus != nil && !f.Focus.Stack(r.Stack)) {
					continue
				}
				if r.Stack == NoStack {
					none += end - start
				} else {
					self[r.Stack] += end - start
				}
			}
		}
		total := none
		for _, v := range self {
			total += v
		}
		if !slices.Equal(w.Self, self) || w.NoStack != none || w.Total != total {
			t.Fatalf("%s: the weights are %d ns in all and %d with no stack, and the runs cover %d and %d", what, w.Total, w.NoStack, total, none)
		}
		// What matches a search of all of it is what a focus on it keeps.
		if f.Focus == nil && m != nil {
			focused := f
			focused.Focus = m
			if got, want := w.Matched(m), Weigh(p, runs, sel, focused).Total; got != want {
				t.Fatalf("%s: %d ns matches %q, and a focus on it keeps %d", what, got, query, want)
			}
		}

		// The two trees.
		merged, inverted := Merged(p, w), Inverted(p, w)
		checkTree(t, p, merged, what+", merged", total, none)
		checkTree(t, p, inverted, what+", inverted", total, none)
		for n, node := range merged.Nodes[1:] {
			if parent := merged.Nodes[node.Parent]; node.Depth != parent.Depth+1 {
				t.Fatalf("%s: merged node %d is at depth %d under one at %d", what, n+1, node.Depth, parent.Depth)
			}
		}
		// Every stack that has time is a node of the merged tree, with the
		// stack's functions from the root down.
		paths := map[string]uint64{}
		for n, node := range merged.Nodes {
			if node.Self > 0 && n > 0 {
				paths[fmt.Sprint(treePath(merged, NodeID(n)))] += node.Self
			}
		}
		leaves := map[string]uint64{}
		for s, v := range self {
			if v > 0 {
				leaves[fmt.Sprint(p.Path(StackID(s)))] += v
				// And inverted, a node with the same functions from the leaf up.
				n := NodeID(0)
				for a := StackID(s); a != NoStack; a = p.Stacks[a].Parent {
					next := NoNode
					for _, c := range inverted.Nodes[n].Children {
						if inverted.Nodes[c].Func == p.Stacks[a].Func {
							next = c
						}
					}
					if next == NoNode {
						t.Fatalf("%s: the inverted tree has no node for the stack %v", what, p.Path(StackID(s)))
					}
					n = next
				}
				if inverted.Nodes[n].Self < v {
					t.Fatalf("%s: the inverted node of the stack %v has %d ns of its own, and the stack %d", what, p.Path(StackID(s)), inverted.Nodes[n].Self, v)
				}
			}
		}
		if !reflect.DeepEqual(paths, leaves) {
			t.Fatalf("%s: the merged tree's own times by path are not the stacks'", what)
		}

		// Its boxes.
		boxes, nodes := merged.Boxes()
		if len(boxes) != len(merged.Nodes)-1 || len(nodes) != len(boxes) {
			t.Fatalf("%s: %d boxes of %d nodes for a tree of %d nodes and a root", what, len(boxes), len(nodes), len(merged.Nodes)-1)
		}
		top := uint64(0)
		for i, b := range boxes {
			node := merged.Nodes[nodes[i]]
			if b.End <= b.Start || b.End-b.Start != node.Total || b.Depth != node.Depth || b.Func != node.Func {
				t.Fatalf("%s: box %+v of the node %+v", what, b, node)
			}
			if i > 0 {
				if prev := boxes[i-1]; prev.Depth > b.Depth || (prev.Depth == b.Depth && prev.End > b.Start) {
					t.Fatalf("%s: box %+v follows %+v: out of order or overlapping", what, b, prev)
				}
			}
			if b.Depth == 0 {
				top += b.End - b.Start
				continue
			}
			if parent, ok := BoxAt(boxes, b.Depth-1, b.Start); !ok || parent.End < b.End || parent.Func != merged.Nodes[node.Parent].Func {
				t.Fatalf("%s: box %+v does not lie within its parent's (%+v, %v)", what, b, parent, ok)
			}
		}
		if top != total-none {
			t.Fatalf("%s: the first row of boxes is %d ns wide, and the time with a stack %d", what, top, total-none)
		}

		// The function table, against each stack's distinct functions.
		wantSelf, wantTotal := make([]uint64, len(p.Funcs)), make([]uint64, len(p.Funcs))
		for s, v := range self {
			if v == 0 {
				continue
			}
			path := p.Path(StackID(s))
			wantSelf[path[len(path)-1]] += v
			seen := map[FuncID]bool{}
			for _, fn := range path {
				if !seen[fn] {
					seen[fn] = true
					wantTotal[fn] += v
				}
			}
		}
		table := Functions(p, w)
		selfSum := uint64(0)
		for i, row := range table {
			selfSum += row.Self
			if row.Total == 0 || row.Self != wantSelf[row.Func] || row.Total != wantTotal[row.Func] || row.Total > total-none {
				t.Fatalf("%s: function %q has %d ns of its own and %d in all; want %d and %d, of %d", what, p.Funcs[row.Func].Name, row.Self, row.Total, wantSelf[row.Func], wantTotal[row.Func], total-none)
			}
			wantTotal[row.Func] = 0
			if i > 0 && table[i-1].Total < row.Total {
				t.Fatalf("%s: the function table is not heaviest first at row %d", what, i)
			}
		}
		for fn, v := range wantTotal {
			if v != 0 {
				t.Fatalf("%s: function %q has %d ns and no row", what, p.Funcs[fn].Name, v)
			}
		}
		if selfSum != total-none {
			t.Fatalf("%s: the functions' own times are %d ns in all, and the time with a stack %d", what, selfSum, total-none)
		}

		// Callers and callees of the heaviest functions and of the last.
		for i, row := range table {
			if i >= 4 && i != len(table)-1 {
				continue
			}
			name := p.Funcs[row.Func].Name
			callees, callers := Callees(p, w, row.Func), Callers(p, w, row.Func)
			checkTree(t, p, callees, what+", callees of "+name, row.Total, callees.Nodes[0].Self)
			checkTree(t, p, callers, what+", callers of "+name, row.Total, callers.Nodes[0].Self)
			for _, tr := range []*Tree{callees, callers} {
				if tr.Nodes[0].Func != row.Func || tr.Nodes[0].Depth != 0 {
					t.Fatalf("%s: the root of %q's callers or callees is %+v", what, name, tr.Nodes[0])
				}
			}
			// No caller is the function itself: the frame is its outermost.
			for _, node := range callers.Nodes[1:] {
				if node.Func == row.Func {
					t.Fatalf("%s: %q is among its own callers", what, name)
				}
			}
			if b, _ := callees.Boxes(); len(b) != len(callees.Nodes) || b[0].End-b[0].Start != row.Total {
				t.Fatalf("%s: the callees of %q have %d boxes for %d nodes, the first %+v", what, name, len(b), len(callees.Nodes), b[0])
			}
		}
	}

	// A range in two parts, and the threads in two sets, add up.
	if sel.End > sel.Start {
		whole := Weigh(p, runs, sel, Filter{})
		first, second := sel, sel
		first.End = sel.Start + (sel.End-sel.Start)/2
		second.Start = first.End
		a, b := Weigh(p, runs, first, Filter{}), Weigh(p, runs, second, Filter{})
		odd, even := sel, sel
		odd.Threads, even.Threads = make([]bool, len(runs)), make([]bool, len(runs))
		for i := range runs {
			odd.Threads[i], even.Threads[i] = sel.Has(i) && i%2 == 1, sel.Has(i) && i%2 == 0
		}
		c, d := Weigh(p, runs, odd, Filter{}), Weigh(p, runs, even, Filter{})
		if a.Total+b.Total != whole.Total || c.Total+d.Total != whole.Total || a.NoStack+b.NoStack != whole.NoStack {
			t.Fatalf("a selection of %d ns is %d + %d ns by halves of its range and %d + %d by its threads", whole.Total, a.Total, b.Total, c.Total, d.Total)
		}
		for s := range whole.Self {
			if a.Self[s]+b.Self[s] != whole.Self[s] || c.Self[s]+d.Self[s] != whole.Self[s] {
				t.Fatalf("stack %d has %d ns of a selection, %d + %d by halves of its range and %d + %d by its threads", s, whole.Self[s], a.Self[s], b.Self[s], c.Self[s], d.Self[s])
			}
		}
	}
}

// treePath is the functions from a tree's root down to a node, without a
// root that is no function.
func treePath(t *Tree, n NodeID) []FuncID {
	var path []FuncID
	for ; n != NoNode; n = t.Nodes[n].Parent {
		if t.Nodes[n].Func != NoFunc {
			path = append(path, t.Nodes[n].Func)
		}
	}
	slices.Reverse(path)
	return path
}

// checkTree checks a tree of any kind: its root's total is total and the
// root's own time own; the nodes' own times add up to the total; a node's
// total is its own time and its children's totals; and its children have
// time, are of different functions, and are heaviest first, and of equals
// first by name.
func checkTree(t *testing.T, p *Profile, tr *Tree, what string, total, own uint64) {
	t.Helper()
	if len(tr.Nodes) == 0 || tr.Nodes[0].Parent != NoNode || tr.Total() != total || tr.Nodes[0].Total != total || tr.Nodes[0].Self != own {
		t.Fatalf("%s: the root is %+v, want a total of %d and %d of its own", what, tr.Nodes[:min(len(tr.Nodes), 1)], total, own)
	}
	selfSum, reached := uint64(0), 1
	for n, node := range tr.Nodes {
		selfSum += node.Self
		sum := node.Self
		funcs := map[FuncID]bool{}
		for i, c := range node.Children {
			child := tr.Nodes[c]
			sum += child.Total
			reached++
			if child.Parent != NodeID(n) || child.Total == 0 || funcs[child.Func] || child.Func < 0 || int(child.Func) >= len(p.Funcs) || child.Depth != node.Depth+1 {
				t.Fatalf("%s: node %d, %+v, has the child %+v", what, n, node, child)
			}
			funcs[child.Func] = true
			if i > 0 {
				prev := tr.Nodes[node.Children[i-1]]
				if prev.Total < child.Total || (prev.Total == child.Total && p.Funcs[prev.Func].Name > p.Funcs[child.Func].Name) {
					t.Fatalf("%s: the children of node %d are not heaviest first, and by name: %+v before %+v", what, n, prev, child)
				}
			}
		}
		if sum != node.Total {
			t.Fatalf("%s: node %d has a total of %d ns, and %d of its own and its children's", what, n, node.Total, sum)
		}
	}
	if selfSum != total || reached != len(tr.Nodes) {
		t.Fatalf("%s: the nodes' own times are %d ns of a total of %d, and %d of %d nodes are some node's child", what, selfSum, total, reached-1, len(tr.Nodes)-1)
	}
}
