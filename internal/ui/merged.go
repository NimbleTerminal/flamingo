// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

package ui

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"nimbleterminal.dev/flamingo/internal/profile"
	"nimbleterminal.dev/flamingo/internal/view"
)

// The merged screens add a selection's time up, where the overview and a
// flame chart lay it out along time: a flame graph of the stacks merged by
// function, a table of the functions, and one function's callers and
// callees. None of them has time across, and each says so: its title names
// what is added up, of which threads and of what range.
const (
	graphScreen    screen = iota + flameScreen + 1 // the selection's merged flame graph
	tableScreen                                    // its functions, as a table
	sandwichScreen                                 // one function's callers and callees
)

// merged is what the merged screens are of: a selection and its time, by
// stack. The screens opened from one another share it.
type merged struct {
	sel     profile.Selection
	threads string // which threads, for the title
	span    string // and what range
	w       *profile.Weights
	// made counts the times w was made: a screen made from an earlier one
	// is made again when it is come back to.
	made int
	// other is, of two profiles compared, the other side's weights.
	other *profile.Weights
	// matched is how much of the time has a match of the search on its
	// stack, worked out when first asked for under that search.
	matched    uint64
	matchedFor *profile.Match
}

// noSelf is the own time of a box that has none to speak of: a caller's.
const noSelf = math.MaxUint64

// The table's orders.
const (
	bySelf = iota
	byTotal
	byName
	sortOrders
	// byChange is the order of two profiles compared: the largest change
	// of own share first, whichever way it went.
	byChange = sortOrders
)

// boxed reports whether the screen is a picture of boxes: a flame chart,
// the merged flame graph, or a function's callers and callees.
func (m *Model) boxed() bool {
	return m.screen == flameScreen || m.screen == graphScreen || m.screen == sandwichScreen
}

// full is all of what the screen has across: the profile's time, or on a
// merged picture the selection's.
func (m *Model) full() view.Window {
	if m.timed() {
		return m.whole
	}
	return m.extent
}

// weigh adds the selection's time up again, as waiting is hidden or shown
// now.
func (m *Model) weigh() { m.weighInto(m.of) }

// weighInto adds up what a merged screen would be of.
func (m *Model) weighInto(of *merged) {
	f := profile.Filter{}
	if m.hideWaiting {
		f.HideWaiting = m.grouping
	}
	if m.p.Timed() {
		of.w = profile.Weigh(m.p, m.runs, of.sel, f)
	} else {
		// A profile with no times is weighed already, by its file.
		of.w = m.p.Measures[m.measure].Weights().Filtered(m.p, f)
		if m.diff {
			of.other = m.p.Measures[1-m.measure].Weights().Filtered(m.p, f)
		}
	}
	of.made++
	of.matchedFor = nil
}

// merge returns what a merged screen opened from the screen in view is of:
// the one this screen is of, if it is a merged screen itself, and otherwise
// the selection there is, added up.
func (m *Model) merge() *merged {
	if m.of != nil {
		return m.of
	}
	of := &merged{sel: m.selection()}
	switch {
	case m.screen == flameScreen:
		th := m.p.Threads[m.thread]
		of.threads = fmt.Sprintf("thread %s %d", th.Name, th.TID)
	case m.marked > 0:
		of.threads = fmt.Sprintf("%d of %d threads", m.marked, len(m.order))
	default:
		of.threads = fmt.Sprintf("%d threads", len(m.order))
	}
	of.span = "all " + view.Clock(m.whole.Span)
	if m.ranged {
		of.span = view.Clock(m.rangeStart-m.whole.FileX0) + " to " + view.Clock(m.rangeEnd-m.whole.FileX0)
	}
	return of
}

// open shows a merged screen. From a screen of time, or to a function's
// callers and callees, the screen in view is the one Esc comes back to;
// between the graph and the table, Esc goes back to where the first was
// opened from.
func (m *Model) open(s screen, fn profile.FuncID) {
	of := m.merge()
	if m.of == nil || s == sandwichScreen {
		m.back = append(m.back, m.place)
	}
	m.place = place{screen: s, of: of, fn: fn, selBox: -1, sortBy: m.sortBy}
	if of.w == nil {
		m.weigh()
	}
	m.build()
}

// build makes the screen's content from the selection's time: the boxes of
// a picture, or the table's rows. The selection starts again at the first.
func (m *Model) build() {
	w := m.of.w
	m.made = m.of.made
	m.contents++
	m.content = m.contents
	m.boxes, m.boxSelf, m.zooms, m.funcs, m.top, m.selBox, m.selX = nil, nil, nil, nil, 0, -1, 0
	m.bins, m.changes, m.was, m.others = nil, nil, nil, nil
	m.boxHits, m.boxHitsMade = nil, false
	m.extent = view.Whole(0, max(w.Total, 1))
	m.win = m.extent
	switch m.screen {
	case graphScreen:
		tree := profile.Merged(m.p, w)
		if m.inverted {
			tree = profile.Inverted(m.p, w)
		}
		var nodes []profile.NodeID
		m.boxes, nodes = tree.Boxes()
		m.boxSelf = make([]uint64, len(nodes))
		for i, n := range nodes {
			m.boxSelf[i] = tree.Nodes[n].Self
			if m.inverted {
				m.boxSelf[i] = noSelf // its own time is not the function's
			}
		}
		if m.diff && !m.inverted {
			m.binBoxes(tree, nodes)
		}
		if len(m.boxes) > 0 {
			m.selBox = 0
		}
	case sandwichScreen:
		m.buildSandwich(w)
	case tableScreen:
		m.funcs = profile.Functions(m.p, w)
		if m.diff {
			m.compareRows()
		}
		m.sortRows()
		m.row = 0 // the first, in the order asked for
	}
	m.texts = nil
	m.request++
}

// buildSandwich lays a function's callers out above it and its callees
// below it, as one picture of boxes: the function is one box across the
// row mid, what called it is on the rows above, each caller over what it
// called, and what it called is on the rows below.
func (m *Model) buildSandwich(w *profile.Weights) {
	callers, callees := profile.Callers(m.p, w, m.fn), profile.Callees(m.p, w, m.fn)
	above, _ := callers.Boxes()
	below, nodes := callees.Boxes()
	m.mid = int32(max(profile.Deepest(above)-1, 0))
	for _, b := range above {
		if b.Depth > 0 { // the function itself is the callees' root
			b.Depth = m.mid - b.Depth
			m.boxes, m.boxSelf = append(m.boxes, b), append(m.boxSelf, noSelf)
		}
	}
	for i, b := range below {
		b.Depth += m.mid
		m.boxes, m.boxSelf = append(m.boxes, b), append(m.boxSelf, callees.Nodes[nodes[i]].Self)
	}
	// A row's boxes are in order already: only the rows are not.
	order := make([]int, len(m.boxes))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(i, j int) bool { return m.boxes[order[i]].Depth < m.boxes[order[j]].Depth })
	boxes, self := make([]profile.Box, len(order)), make([]uint64, len(order))
	for i, o := range order {
		boxes[i], self[i] = m.boxes[o], m.boxSelf[o]
	}
	m.boxes, m.boxSelf = boxes, self
	m.extent = view.Whole(0, max(callees.Total(), 1))
	m.win = m.extent
	if i := firstBox(m.boxes, m.mid, 0); i < len(m.boxes) && m.boxes[i].Depth == m.mid {
		m.selBox = i
	}
}

// remerge adds the selection up again and makes the screen again: after
// waiting is hidden or shown.
func (m *Model) remerge() {
	m.weigh()
	m.build()
}

// sortRows puts the table's rows in the order asked for, keeping the
// selected function selected.
func (m *Model) sortRows() {
	selected := profile.NoFunc
	if m.row < len(m.funcs) {
		selected = m.funcs[m.row].Func
	}
	name := func(i int) string { return m.p.Funcs[m.funcs[i].Func].Name }
	less := func(i, j int) bool {
		a, b := m.funcs[i], m.funcs[j]
		if m.diff && m.sortBy == byChange {
			x, y := math.Abs(m.change(a.Self, m.others[i].Self)), math.Abs(m.change(b.Self, m.others[j].Self))
			if x != y {
				return x > y
			}
			if x, y = math.Abs(m.change(a.Total, m.others[i].Total)), math.Abs(m.change(b.Total, m.others[j].Total)); x != y {
				return x > y
			}
			return name(i) < name(j)
		}
		switch {
		case m.sortBy == byName && name(i) != name(j):
			return name(i) < name(j)
		case m.sortBy == bySelf && a.Self != b.Self:
			return a.Self > b.Self
		case a.Total != b.Total:
			return a.Total > b.Total
		case a.Self != b.Self:
			return a.Self > b.Self
		}
		return name(i) < name(j)
	}
	if m.diff {
		m.sortCompared(less)
	} else {
		sort.SliceStable(m.funcs, less)
	}
	for i, r := range m.funcs {
		if r.Func == selected {
			m.row = i
		}
	}
}

// selectedFunc is the function that is selected on the screen in view: a
// box's, or a row's.
func (m *Model) selectedFunc() (profile.FuncID, bool) {
	switch {
	case m.boxed() && m.selBox >= 0:
		return m.boxes[m.selBox].Func, true
	case m.screen == tableScreen && m.row < len(m.funcs):
		return m.funcs[m.row].Func, true
	}
	return profile.NoFunc, false
}

// zoomIn shows the selected box of the merged graph across the whole
// picture, and remembers what was shown, to come back to.
func (m *Model) zoomIn() {
	if m.selBox < 0 {
		return
	}
	b := m.boxes[m.selBox]
	into := view.Window{X0: b.Start, Span: b.End - b.Start, FileX0: m.extent.FileX0, FileX1: m.extent.FileX1}
	if into != m.win {
		m.zooms = append(m.zooms, m.win)
		m.show(into)
	}
}

// escape goes back one step: out of the last zoom of the merged graph, and
// otherwise to the screen this one was opened from.
func (m *Model) escape() {
	if n := len(m.zooms); m.screen == graphScreen && n > 0 {
		m.show(m.zooms[n-1])
		m.zooms = m.zooms[:n-1]
		return
	}
	m.goBack()
}

// share is a part of the selection's time, as a share of all of it.
func (m *Model) share(part uint64) string {
	if total := m.of.w.Total; total > 0 {
		return percent(float64(part) / float64(total))
	}
	return percent(0)
}

// matchedShare is how much of the selection's time has a match of the
// search on its stack.
func (m *Model) matchedShare() float64 {
	of := m.of
	if of.matchedFor != m.match {
		of.matched, of.matchedFor = of.w.Matched(m.match), m.match
	}
	if of.w.Total == 0 {
		return 0
	}
	return float64(of.matched) / float64(of.w.Total)
}

// mergedSubject is the part of a merged screen's title that says what it is
// a picture of: which of the merged screens, of which threads, of what
// range, how much time that is, and whether waiting is left out of it.
func (m *Model) mergedSubject() string {
	what := "merged flame graph"
	switch {
	case m.screen == graphScreen && m.inverted:
		what = "merged flame graph, inverted"
	case m.screen == tableScreen:
		what = "functions"
	case m.screen == sandwichScreen:
		what = "callers and callees"
	}
	s := fmt.Sprintf("%s  %s  %s  %s sampled", what, m.of.threads, m.of.span, view.Clock(m.of.w.Total))
	if m.diff {
		s = m.comparedSubject(what)
	} else if !m.p.Timed() {
		// What the file weighs its samples by, in the file's words, and
		// how much of it there is.
		measure := m.p.Measures[m.measure]
		s = fmt.Sprintf("%s  %s (%s)  %s", what, measure.Name, measure.Unit, m.amount(m.of.w.Total))
	}
	if m.hideWaiting {
		s += " without " + m.grouping.WaitingLabel()
	}
	// The function comes last: a narrow title is cut from its end, and the
	// function is also the row numbered 0.
	if m.screen == sandwichScreen {
		s += "  of " + ShortName(m.funcName(m.fn))
	}
	return s
}

// funcName is a function's name, or nothing for one the profile has not.
func (m *Model) funcName(f profile.FuncID) string {
	if f < 0 || int(f) >= len(m.p.Funcs) {
		return ""
	}
	return m.p.Funcs[f].Name
}

// describeMerged says what a box of a merged picture is: its function and
// where that is defined, its own time where it has any to speak of, and its
// total with the share of the selection that is.
func (m *Model) describeMerged(i int) (string, profile.GroupID) {
	if m.byChangeColoured() && i < len(m.changes) {
		return m.describeCompared(i)
	}
	b := m.boxes[i]
	f := m.p.Funcs[b.Func]
	parts := []string{f.Name}
	if f.File != "" {
		parts = append(parts, f.File)
	}
	total := b.End - b.Start
	if self := m.boxSelf[i]; self != noSelf {
		parts = append(parts, "self "+m.amount(self))
	}
	of := " of the selection"
	if !m.p.Timed() {
		of = " of the file"
	}
	parts = append(parts, "total "+m.amount(total), m.share(total)+of)
	return strings.Join(parts, "  "), m.grouping.Of[b.Func]
}

// The table's columns before the function's name: the mark of the selected
// row, the own time and its share, the total and its share, and the group.
const (
	tableTime  = 10
	tableShare = 5
	tableGroup = 20
	// Of two profiles compared: a change, and a share before and after.
	tableChange = 8
	tableShares = 23
)

// tableLines is the table as the lines of the picture's place: its
// headings, and the rows from the first on screen.
func (m *Model) tableLines(width, height int) []string {
	heading := func(s string, by int) string {
		if m.sortBy == by {
			return s + " ▾"
		}
		return s
	}
	lines := []string{dimStyle.Render(clip(fmt.Sprintf("  %*s %*s %*s %*s  %-*s %s",
		tableTime, heading("self", bySelf), tableShare, "", tableTime, heading("total", byTotal), tableShare, "",
		tableGroup, "group", heading("function", byName)), width))}
	if m.diff {
		lines[0] = dimStyle.Render(clip(fmt.Sprintf("  %*s %*s %*s %*s  %-*s %s",
			tableChange, heading("change", byChange), tableShares, heading("self, before → after", bySelf), tableChange, "change", tableShares, heading("total, before → after", byTotal),
			tableGroup, "group", heading("function", byName)), width))
	}
	if len(m.funcs) == 0 {
		lines = append(lines, dimStyle.Render(clip("  nothing was sampled in this selection", width)))
	}
	for i := m.top; i < len(m.funcs) && len(lines) < height; i++ {
		r := m.funcs[i]
		mark, style := "  ", nameStyle
		if i == m.row {
			mark, style = view.SelectedMark+" ", nameStyle.Bold(true)
		}
		if !m.lit(r.Func) {
			style = dimStyle
		}
		group := m.grouping.Of[r.Func]
		swatch := m.legendSwatch(group)
		numbers := fmt.Sprintf("%s%*s %*s %*s %*s  ", mark, tableTime, m.amount(r.Self), tableShare, m.share(r.Self), tableTime, m.amount(r.Total), tableShare, m.share(r.Total))
		if m.diff {
			// Before and then after, whichever side is on screen.
			o, wt, ot := m.others[i], m.of.w.Total, m.of.other.Total
			before, after := [2]string{percent1(o.Self, ot), percent1(o.Total, ot)}, [2]string{percent1(r.Self, wt), percent1(r.Total, wt)}
			if m.measure == 0 {
				before, after = after, before
			}
			numbers = fmt.Sprintf("%s%*s %*s %*s %*s  ", mark, tableChange, points(m.change(r.Self, o.Self)), tableShares, before[0]+" → "+after[0],
				tableChange, points(m.change(r.Total, o.Total)), tableShares, before[1]+" → "+after[1])
		}
		rest := fmt.Sprintf("%-*s %s", tableGroup-2, clip(m.grouping.Names[group], tableGroup-2), m.p.Funcs[r.Func].Name)
		lines = append(lines, ansi.Truncate(style.Render(numbers)+swatch+" "+style.Render(clip(rest, width-lipgloss.Width(numbers)-2)), width, ""))
	}
	for len(lines) < height {
		lines = append(lines, "")
	}
	return lines[:max(height, 0)]
}

// tableRows is how many of the table's rows the screen has room for.
func (m *Model) tableRows() int { return max(m.geometry.Cells.Y-1, 1) }
