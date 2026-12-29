// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

package profile

import (
	"reflect"
	"testing"
)

func TestGroupName(t *testing.T) {
	for _, tc := range []struct {
		f    Func
		want string
	}{
		{Func{Name: "go/printer.(*printer).expr"}, "go/printer"},
		{Func{Name: "runtime.futex", File: "proc.go"}, "runtime"},
		{Func{Name: "main.main"}, "main"},
		{Func{Name: "main.main.func1"}, "main"},
		{Func{Name: "github.com/a/b.F"}, "github.com/a/b"},
		{Func{Name: "gopkg.in/yaml.v3.(*Decoder).Decode"}, "gopkg.in/yaml"}, // the first dot after the last slash
		{Func{Name: "a.b[...].c"}, "a"},
		{Func{Name: "slices.SortFunc[go/ast.Node]"}, "slices"}, // a slash inside the type arguments is not the package's
		// Not Go: the file's base name, or other.
		{Func{Name: "memcpy", File: "/usr/lib/libc.so.6"}, "libc.so.6"},
		{Func{Name: "[unknown]"}, "other"},
		{Func{Name: "0x7f3a12"}, "other"},
		{Func{Name: "start_thread", File: ""}, "other"},
		{Func{Name: ""}, "other"},
		{Func{Name: ".hidden", File: "x.c"}, "x.c"},
		{Func{Name: "std::sort(int*, int*)", File: "sort.cc"}, "sort.cc"},
	} {
		if got := GroupName(tc.f); got != tc.want {
			t.Errorf("GroupName(%+v) = %q, want %q", tc.f, got, tc.want)
		}
	}
}

func TestIsWaitingIsExact(t *testing.T) {
	for name, want := range map[string]bool{
		"runtime.futex": true, "runtime.epollwait": true, "epoll_wait": true,
		"runtime.futexwakeup": false, "main.futex": false, "": false, "Runtime.futex": false, "runtime.futex ": false,
	} {
		if got := IsWaiting(name); got != want {
			t.Errorf("IsWaiting(%q) = %v, want %v", name, got, want)
		}
	}
}

// A profile of four functions in three packages and no file, with a thread
// of runs given as (leaf function, milliseconds) pairs.
func groupingProfile(leaves ...int) (*Profile, [][]Run) {
	p := &Profile{Interval: ms, Funcs: []Func{
		{Name: "main.main"}, {Name: "go/printer.expr"}, {Name: "runtime.futex"}, {Name: "strings.Index"}, {Name: "[unknown]"},
	}}
	var runs []Run
	at := uint64(0)
	for i := 0; i < len(leaves); i += 2 {
		s := NoStack
		if leaves[i] >= 0 {
			s = p.Intern(p.Intern(NoStack, 0), FuncID(leaves[i]))
		}
		end := at + uint64(leaves[i+1])*ms
		runs = append(runs, Run{Start: at, End: end, Stack: s, Count: 1})
		at = end
	}
	return p, [][]Run{runs}
}

func TestGroupingGivesTheGroupsWithTheMostLeafTimeTheirOwnID(t *testing.T) {
	// printer 5 ms, futex 100 ms, strings 7 ms, unknown 50 ms, no stack 30 ms.
	p, runs := groupingProfile(1, 5, 2, 100, 3, 7, 4, 50, -1, 30)
	g := NewGrouping(p, runs, 12)
	if g.Waiting != 0 || g.Other != 1 || g.Names[0] != "waiting (by name)" || g.Names[1] != "other" {
		t.Fatalf("groups %v with waiting %d and other %d", g.Names, g.Waiting, g.Other)
	}
	// Coloured groups by time: strings, go/printer. Not waiting, not other.
	if len(g.Names) != 4 || g.Names[2] != "strings" || g.Names[3] != "go/printer" {
		t.Fatalf("groups %v, want waiting, other, strings, go/printer", g.Names)
	}
	want := []GroupID{1, 3, 0, 2, 1} // main is never a leaf, so it has no colour of its own
	for f, id := range want {
		if g.Of[f] != id {
			t.Errorf("function %q is in group %d, want %d", p.Funcs[f].Name, g.Of[f], id)
		}
	}
	if got := g.OfStack(p, runs[0][0].Stack); got != 3 {
		t.Errorf("a stack ending in go/printer is in group %d, want 3", got)
	}
	if got := g.OfStack(p, NoStack); got != g.Other {
		t.Errorf("no stack is in group %d, want other", got)
	}
	// With room for one colour, the rest share other.
	g = NewGrouping(p, runs, 1)
	if len(g.Names) != 3 || g.Names[2] != "strings" || g.Of[1] != g.Other {
		t.Errorf("with one colour: groups %v and go/printer in %d", g.Names, g.Of[1])
	}
	if g = NewGrouping(p, runs, 0); len(g.Names) != 2 || g.Of[3] != g.Other || g.Of[2] != g.Waiting {
		t.Errorf("with no colours: groups %v", g.Names)
	}
}

func TestRunAtAndBoxAt(t *testing.T) {
	runs := []Run{{Start: 10, End: 20, Stack: 1}, {Start: 20, End: 25, Stack: 2}, {Start: 40, End: 50, Stack: 3}}
	for x, want := range map[uint64]StackID{10: 1, 19: 1, 20: 2, 24: 2, 40: 3, 49: 3} {
		if r, ok := RunAt(runs, x); !ok || r.Stack != want {
			t.Errorf("RunAt(%d) = %v, %v; want the run of stack %d", x, r, ok, want)
		}
	}
	for _, x := range []uint64{0, 9, 25, 39, 50, 1000} {
		if r, ok := RunAt(runs, x); ok {
			t.Errorf("RunAt(%d) = %v, want none", x, r)
		}
	}
	if _, ok := RunAt(nil, 5); ok {
		t.Error("RunAt of no runs found one")
	}
	boxes := []Box{{Start: 0, End: 50, Depth: 0, Func: 7}, {Start: 0, End: 20, Depth: 1, Func: 8}, {Start: 30, End: 50, Depth: 1, Func: 9}, {Start: 35, End: 36, Depth: 3, Func: 10}}
	for _, tc := range []struct {
		depth int32
		x     uint64
		want  FuncID
		ok    bool
	}{{0, 0, 7, true}, {0, 49, 7, true}, {0, 50, 0, false}, {1, 19, 8, true}, {1, 20, 0, false}, {1, 30, 9, true}, {2, 35, 0, false}, {3, 35, 10, true}, {4, 35, 0, false}, {-1, 0, 0, false}} {
		b, ok := BoxAt(boxes, tc.depth, tc.x)
		if ok != tc.ok || (ok && b.Func != tc.want) {
			t.Errorf("BoxAt(depth %d, x %d) = %v, %v; want function %d, %v", tc.depth, tc.x, b, ok, tc.want, tc.ok)
		}
	}
}

// A function is in a module when its package is the module's path or under
// it, and Go's main package is taken to be the module's own.
func TestInModule(t *testing.T) {
	p := &Profile{Funcs: []Func{
		{Name: "github.com/a/b.Run"}, {Name: "github.com/a/b/internal/x.(*T).M"}, {Name: "github.com/a/bc.Run"},
		{Name: "github.com/a.Run"}, {Name: "main.main"}, {Name: "runtime.futex"}, {Name: "memcpy", File: "libc.so.6"}, {Name: ""},
	}}
	want := []bool{true, true, false, false, true, false, false, false}
	for _, module := range []string{"github.com/a/b", "github.com/a/b/", " github.com/a/b "} {
		if got := InModule(p, module); !reflect.DeepEqual(got, want) {
			t.Errorf("InModule(%q) = %v, want %v", module, got, want)
		}
	}
	if got := InModule(p, ""); got != nil {
		t.Errorf("with no module InModule = %v, want nil: no module to be in", got)
	}
}

// BarsWhere is Bars with any rule for what is lit.
func TestBarsWhere(t *testing.T) {
	// printer 5 ms, futex 3 ms, printer 2 ms.
	p, runs := groupingProfile(1, 5, 2, 3, 1, 2)
	g := NewGrouping(p, runs, 12)
	printer := g.Of[1]
	lit := func(s StackID) bool { return s != NoStack && p.Stacks[s].Func == 1 }
	want := []Bar{{0, 5 * ms, printer, true}, {5 * ms, 8 * ms, g.Waiting, false}, {8 * ms, 10 * ms, printer, true}}
	if got := BarsWhere(p, runs[0], g, lit); !reflect.DeepEqual(got, want) {
		t.Errorf("bars %+v\nwant %+v", got, want)
	}
}

// The frame that stands for the frames a profiler could not capture is in a
// group of its own, whatever file it is said to be of.
func TestAStackCutShortIsNoFunction(t *testing.T) {
	for _, f := range []Func{{Name: Truncated}, {Name: Truncated, File: "python.c"}} {
		if got := GroupName(f); got != TruncatedGroup {
			t.Errorf("GroupName(%+v) = %q, want %q", f, got, TruncatedGroup)
		}
	}
	if got := GroupName(Func{Name: "<stack truncated>.x", File: "a.c"}); got == TruncatedGroup {
		t.Errorf("a function with a name like it is in the group %q", got)
	}
}
