// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

package profile

import (
	"reflect"
	"testing"
)

func TestInternSharesAPrefixAndPathReturnsRootFirst(t *testing.T) {
	p := &Profile{Funcs: []Func{{Name: "main.main"}, {Name: "main.work"}, {Name: "runtime.futex"}}}
	root := p.Intern(NoStack, 0)
	work := p.Intern(root, 1)
	futex := p.Intern(work, 2)
	if again := p.Intern(p.Intern(NoStack, 0), 1); again != work {
		t.Errorf("the same two frames interned twice: %d and %d", work, again)
	}
	if other := p.Intern(NoStack, 1); other == work || other == root {
		t.Errorf("main.work at the root is node %d, the same as one below main.main", other)
	}
	if len(p.Stacks) != 4 {
		t.Errorf("%d nodes, want 4", len(p.Stacks))
	}
	if got := p.Path(futex); !reflect.DeepEqual(got, []FuncID{0, 1, 2}) {
		t.Errorf("Path = %v, want root first: [0 1 2]", got)
	}
	if got := p.Path(NoStack); got != nil {
		t.Errorf("Path of no stack = %v", got)
	}
	for id, n := range p.Stacks {
		if n.Parent >= StackID(id) {
			t.Errorf("node %d has parent %d, which does not come before it", id, n.Parent)
		}
	}
	if d := p.Stacks[futex].Depth; d != 2 {
		t.Errorf("the leaf's depth is %d, want 2", d)
	}
}

func TestAtIsTheAncestorAtADepth(t *testing.T) {
	p := &Profile{Funcs: make([]Func, 3)}
	a := p.Intern(NoStack, 0)
	b := p.Intern(a, 1)
	c := p.Intern(b, 2)
	for _, tc := range []struct {
		s     StackID
		depth int32
		want  StackID
	}{{c, 0, a}, {c, 1, b}, {c, 2, c}, {c, 3, NoStack}, {a, 0, a}, {a, 1, NoStack}, {NoStack, 0, NoStack}, {c, -1, NoStack}} {
		if got := p.At(tc.s, tc.depth); got != tc.want {
			t.Errorf("At(%d, %d) = %d, want %d", tc.s, tc.depth, got, tc.want)
		}
	}
}

// A profile whose nodes were filled in by hand interns against them.
func TestInternFindsNodesItDidNotMake(t *testing.T) {
	p := &Profile{Funcs: make([]Func, 2), Stacks: []StackNode{{Func: 0, Parent: NoStack}, {Func: 1, Parent: 0, Depth: 1}}}
	if got := p.Intern(0, 1); got != 1 {
		t.Errorf("Intern of a node that exists = %d, want 1", got)
	}
}
