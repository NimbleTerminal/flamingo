// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

package profile

// Side is one of two profiles to compare: the profile, what was added up of
// it, and what that is called and is in.
type Side struct {
	P          *Profile
	W          *Weights
	Name, Unit string
}

// Compare makes one profile of two, so that a stack of one can be set beside
// the same stack of the other: an untimed profile with two measures, the
// first before's weights and the second after's, over the functions and the
// stacks of both.
//
// A function of one is the function of the other that has its name and its
// file, and a stack of one is the stack of the other that has the same
// functions from its root. Neither side's weights are changed by it: each
// measure adds up to its side's total. The two may be in different units,
// which each measure keeps; what can be compared between them is shares.
func Compare(before, after Side) *Profile {
	out := &Profile{Interval: 1, Measures: make([]Measure, 2), Shown: 1}
	type key struct{ name, file string }
	funcs := map[key]FuncID{}
	for i, side := range []Side{before, after} {
		m := &out.Measures[i]
		m.Name, m.Unit, m.NoStack = side.Name, side.Unit, side.W.NoStack
		// A side's stacks have their parents before them, so each is
		// placed once its parent is.
		placed := make([]StackID, len(side.P.Stacks))
		for s, n := range side.P.Stacks {
			fn := side.P.Funcs[n.Func]
			f, ok := funcs[key{fn.Name, fn.File}]
			if !ok {
				f = FuncID(len(out.Funcs))
				out.Funcs = append(out.Funcs, fn)
				funcs[key{fn.Name, fn.File}] = f
			}
			parent := NoStack
			if n.Parent != NoStack {
				parent = placed[n.Parent]
			}
			placed[s] = out.Intern(parent, f)
		}
		self := make([]uint64, len(out.Stacks))
		for s, v := range side.W.Self {
			self[placed[s]] += v
		}
		m.Self = self
	}
	// The first side's weights were made before the second's stacks were.
	for i := range out.Measures {
		m := &out.Measures[i]
		m.Self = append(m.Self, make([]uint64, len(out.Stacks)-len(m.Self))...)
	}
	return out
}
