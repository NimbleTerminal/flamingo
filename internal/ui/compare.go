// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

package ui

import (
	"errors"
	"fmt"
	"math"
	"sort"

	"nimbleterminal.dev/flamingo/internal/profile"
	"nimbleterminal.dev/flamingo/internal/units"
)

// Two profiles are compared as one that has no times, with a measure for
// each side (profile.Compare). They are compared by share and not by
// weight: two captures are rarely the same length, so a function's share of
// its own side's total is what can be set beside the other's. A change is
// the share after less the share before, in points, whichever side is on
// screen.
//
// The merged graph is of one side, and a box's colour is the change of its
// share, in a few steps that are each in the legend: so a cell is still in
// a colour the legend has. Zoomed out, a column takes the colour of the
// largest change in it.

// ErrNothingToCompare is what NewCompared returns for two profiles of which
// neither has a sample.
var ErrNothingToCompare = errors.New("neither profile has a sample")

// NewCompared returns the program for two profiles, compared: before and
// after, whose files are called by those names. Of each it is all that is
// added up: every thread and all the time of a profile that has times, and
// of one that has none the sample type its file would show first.
func NewCompared(before, after *profile.Profile, beforeName, afterName string) (*Model, error) {
	side := func(p *profile.Profile, name string) profile.Side {
		if !p.Timed() {
			m := p.Measures[min(max(p.Shown, 0), len(p.Measures)-1)]
			return profile.Side{P: p, W: m.Weights(), Name: name, Unit: m.Unit}
		}
		runs := make([][]profile.Run, len(p.Threads))
		for i, th := range p.Threads {
			runs[i] = profile.Cover(th.Entries, p.Interval)
		}
		return profile.Side{P: p, W: profile.Weigh(p, runs, profile.Everything(), profile.Filter{}), Name: name, Unit: "nanoseconds"}
	}
	b, a := side(before, beforeName), side(after, afterName)
	if b.W.Total == 0 && a.W.Total == 0 {
		return nil, ErrNothingToCompare
	}
	return newModel(profile.Compare(b, a), "two profiles", true)
}

// The steps of a change, in points of share, and the colour of each: blue
// for less, grey for about the same, warm for more, and one more for a
// function the other side has not at all.
var diffBins = [...]struct {
	label string
	color [3]uint8
}{
	{"−5 or more", [3]uint8{0x2b, 0x6c, 0xd4}},
	{"−5 to −1", [3]uint8{0x6f, 0xa3, 0xe8}},
	{"−1 to −0.2", [3]uint8{0xb4, 0xcf, 0xf2}},
	{"about the same", [3]uint8{0x6a, 0x70, 0x78}},
	{"+0.2 to +1", [3]uint8{0xf6, 0xc9, 0x9a}},
	{"+1 to +5", [3]uint8{0xf2, 0x8e, 0x2b}},
	{"+5 or more", [3]uint8{0xd6, 0x3a, 0x2f}},
	{"a function the other side has not", [3]uint8{0xe0, 0x5f, 0xc0}},
}

// The steps that are not of a size of change.
const (
	binSame = 3
	binOnly = 7
)

// binOf is the step of a change of share, as a share, or the one for a
// function that only this side has.
func binOf(change float64, only bool) uint8 {
	switch points := change * 100; {
	case only:
		return binOnly
	case points <= -5:
		return 0
	case points <= -1:
		return 1
	case points <= -0.2:
		return 2
	case points < 0.2:
		return binSame
	case points < 1:
		return 4
	case points < 5:
		return 5
	}
	return 6
}

// binRank is how far a step is from no change: what decides which of the
// boxes in one column the column is drawn as.
func binRank(bin uint8) uint8 {
	if bin == binOnly {
		return 4
	}
	return uint8(math.Abs(float64(bin) - binSame))
}

func diffPaint() Paint {
	colors := make([][3]uint8, len(diffBins))
	for i, b := range diffBins {
		colors[i] = b.color
	}
	return paintOf(colors)
}

// byChangeColoured reports whether the picture in view is coloured by
// change: the merged graph of two profiles compared.
func (m *Model) byChangeColoured() bool { return m.diff && m.screen == graphScreen }

// shownPaint is the paint of the picture in view.
func (m *Model) shownPaint() Paint {
	if m.byChangeColoured() {
		return m.changePaint
	}
	return m.paint
}

// boxGroup is what a box of the picture in view is coloured as: its
// function's group, or on a graph coloured by change the step of its
// change.
func (m *Model) boxGroup(i int) profile.GroupID {
	if m.byChangeColoured() && i < len(m.bins) {
		return profile.GroupID(m.bins[i])
	}
	return m.grouping.Of[m.boxes[i].Func]
}

// side is the name of the side on screen, and of the other.
func (m *Model) side() (shown, other string) {
	if m.measure == 0 {
		return "before", "after"
	}
	return "after", "before"
}

// change is the share after less the share before, of a weight on the side
// on screen and the same thing's weight on the other.
func (m *Model) change(shown, other uint64) float64 {
	share := func(v, total uint64) float64 {
		if total == 0 {
			return 0
		}
		return float64(v) / float64(total)
	}
	d := share(shown, m.of.w.Total) - share(other, m.of.other.Total)
	if m.measure == 0 {
		return -d
	}
	return d
}

// points writes a change of share in points, with its sign.
func points(change float64) string {
	if p := change * 100; math.Abs(p) >= 0.05 {
		return fmt.Sprintf("%+.1f", p)
	}
	return "0.0"
}

// percent1 writes a share to a tenth of a percent.
func percent1(v, total uint64) string {
	if total == 0 {
		return "0.0%"
	}
	return fmt.Sprintf("%.1f%%", float64(v)/float64(total)*100)
}

// binBoxes gives each box of the merged graph the step of its change: of
// its share of its side against the share the same stack has of the other.
// A stack the other side has not is a change from nothing; the step for
// what only this side has is for a function the other side has nowhere.
func (m *Model) binBoxes(tree *profile.Tree, nodes []profile.NodeID) {
	other := m.of.other.Totals(m.p)
	has := make([]bool, len(m.p.Funcs))
	for _, f := range profile.Functions(m.p, m.of.other) {
		has[f.Func] = true
	}
	m.bins, m.changes, m.was = make([]uint8, len(nodes)), make([]float64, len(nodes)), make([]uint64, len(nodes))
	for i, n := range nodes {
		node := tree.Nodes[n]
		if node.Stack != profile.NoStack {
			m.was[i] = other[node.Stack]
		}
		m.changes[i] = m.change(node.Total, m.was[i])
		m.bins[i] = binOf(m.changes[i], !has[node.Func])
	}
}

// compareRows makes the table's rows of two profiles compared: every
// function that either side has, with its weight on the side on screen in
// funcs and on the other in others.
func (m *Model) compareRows() {
	at := map[profile.FuncID]int{}
	m.funcs, m.others = profile.Functions(m.p, m.of.w), nil
	for i, f := range m.funcs {
		at[f.Func] = i
	}
	m.others = make([]profile.FuncWeight, len(m.funcs))
	for _, f := range profile.Functions(m.p, m.of.other) {
		i, ok := at[f.Func]
		if !ok {
			i = len(m.funcs)
			m.funcs, m.others = append(m.funcs, profile.FuncWeight{Func: f.Func}), append(m.others, profile.FuncWeight{})
		}
		m.others[i] = f
	}
	for i := range m.others {
		m.others[i].Func = m.funcs[i].Func
	}
}

// sortCompared puts the rows of two profiles compared in order, with their
// other side's weights beside them.
func (m *Model) sortCompared(less func(i, j int) bool) {
	order := make([]int, len(m.funcs))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool { return less(order[a], order[b]) })
	funcs, others := make([]profile.FuncWeight, len(order)), make([]profile.FuncWeight, len(order))
	for i, o := range order {
		funcs[i], others[i] = m.funcs[o], m.others[o]
	}
	m.funcs, m.others = funcs, others
}

// comparedSubject is the title of a screen of two profiles compared: which
// side it is of and how much that is, the other and how much that is, and
// that they are compared by share.
func (m *Model) comparedSubject(what string) string {
	shown, other := m.side()
	a, b := m.p.Measures[m.measure], m.p.Measures[1-m.measure]
	return fmt.Sprintf("%s of %s  %s: %s  against %s  %s: %s  by share", what, shown, a.Name, m.amount(m.of.w.Total), other, b.Name, units.Amount(b.Unit, m.of.other.Total))
}

// comparedNote is the line that says what a comparison's colours and
// numbers are.
func (m *Model) comparedNote() string {
	_, other := m.side()
	return "two profiles, compared by share of each one's total: a change is the share after less the share before, in points  (v: " + other + ")"
}

// describeCompared says what a box of the graph of two profiles compared
// is: its function, its total and share on the side on screen, the share
// the same stack has on the other, and the change.
func (m *Model) describeCompared(i int) (string, profile.GroupID) {
	b := m.boxes[i]
	f := m.p.Funcs[b.Func]
	shown, other := m.side()
	total := b.End - b.Start
	return fmt.Sprintf("%s  %s %s, %s  %s %s  change %s points", f.Name, shown, m.amount(total), percent1(total, m.of.w.Total),
		other, percent1(m.was[i], m.of.other.Total), points(m.changes[i])), m.boxGroup(i)
}
