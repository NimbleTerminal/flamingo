// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

package profile

import "strings"

// Match is a search by function name: a piece of text, taken as it is and
// not as a pattern, that a name matches when it contains it, whatever the
// case of either.
type Match struct {
	Query  string // as typed, without the spaces around it
	Funcs  []bool // for each FuncID: its name contains Query
	Stacks []bool // for each StackID: some function on the stack matches
	Count  int    // how many functions match
}

// NewMatch returns the search for query, or nil, no search, for a query
// that is empty or all spaces.
func NewMatch(p *Profile, query string) *Match {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil
	}
	m := &Match{Query: query, Funcs: make([]bool, len(p.Funcs)), Stacks: make([]bool, len(p.Stacks))}
	lower := strings.ToLower(query)
	for f, fn := range p.Funcs {
		if strings.Contains(strings.ToLower(fn.Name), lower) {
			m.Funcs[f] = true
			m.Count++
		}
	}
	// A parent comes before its children, so one pass settles every stack.
	for s, n := range p.Stacks {
		m.Stacks[s] = m.Funcs[n.Func] || (n.Parent != NoStack && m.Stacks[n.Parent])
	}
	return m
}

// Stack reports whether a stack matches. With no search, a nil m, every
// stack does, one with no frames too. Under a search NoStack never does.
func (m *Match) Stack(s StackID) bool {
	if m == nil {
		return true
	}
	return s != NoStack && m.Stacks[s]
}

// Share returns how much of the time that threads' runs cover has a match
// on the stack, from 0 to 1, and 0 when they cover nothing.
func (m *Match) Share(runs [][]Run) float64 {
	var matched, covered float64
	for _, thread := range runs {
		for _, r := range thread {
			length := float64(r.End - r.Start)
			covered += length
			if m.Stack(r.Stack) {
				matched += length
			}
		}
	}
	if covered == 0 {
		return 0
	}
	return matched / covered
}

// Func reports whether a function's own name matches. With no search, a nil
// m, every function does.
func (m *Match) Func(f FuncID) bool {
	return m == nil || m.Funcs[f]
}
