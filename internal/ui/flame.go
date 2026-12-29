// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

package ui

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"nimbleterminal.dev/flamingo/internal/profile"
	"nimbleterminal.dev/flamingo/internal/view"
)

// minLabel is the fewest cells a box has for its name to be written in it:
// the padding and three letters.
const minLabel = 4

// ShortName returns a function's name as it is written in a box: for a Go
// name, without the path to its package, so go/printer.(*printer).expr is
// printer.(*printer).expr. Anything else is as it is.
func ShortName(full string) string {
	pkg := full
	if i := strings.IndexAny(pkg, "(["); i >= 0 {
		pkg = pkg[:i]
	}
	if !strings.Contains(pkg, ".") {
		return full
	}
	return full[strings.LastIndex(pkg, "/")+1:]
}

// openThread shows the flame chart of the thread on a row of the overview,
// on the window the overview has, from the root.
func (m *Model) openThread(row int) {
	if m.screen != overviewScreen || row < 0 || row >= len(m.order) {
		return
	}
	m.sel = row
	m.back = append(m.back, m.place)
	m.thread = m.order[row]
	m.boxes = profile.Boxes(m.p, m.runs[m.thread])
	m.contents++
	m.content = m.contents
	m.boxHits, m.boxHitsMade = nil, false
	m.top = 0
	m.screen = flameScreen
	// The root that is on screen is selected, or the thread's first.
	m.selBox, m.selX = -1, m.win.X0
	if i := m.boxNear(0, m.win.X0); i >= 0 {
		m.selBox = i
	} else if len(m.boxes) > 0 {
		m.selBox = 0
	}
	if m.selBox >= 0 {
		b := m.boxes[m.selBox]
		m.selX = min(max(m.selX, b.Start), b.End-1)
	}
	m.request++
}

// goBack returns to the screen this one was opened from, as it was left. A
// flame chart and the overview share the window of time: the overview comes
// back on the window the flame chart has. On the overview, which was opened
// from nothing, Esc clears a search.
func (m *Model) goBack() {
	n := len(m.back)
	if n == 0 {
		// On the overview Esc takes away the range, and then the search.
		switch {
		case m.ranged:
			m.ranged = false
		case m.match != nil:
			m.apply("")
		}
		return
	}
	from := m.place
	m.place, m.back = m.back[n-1], m.back[:n-1]
	if from.screen == flameScreen && m.screen == overviewScreen {
		m.win = from.win
	}
	m.boxHits, m.boxHitsMade = nil, false
	m.texts = nil
	m.request++
	// A merged screen made before waiting was hidden or shown is made
	// again, and the table keeps the order it was last given.
	if m.of != nil && m.made != m.of.made {
		m.build()
	}
}

// flameLabels is the depth beside every fifth row of the picture, from the
// row top, and beside the selected box's row, with which row that is, or -1.
func (m *Model) flameLabels(top int) (labels []string, selected int) {
	labels, selected = make([]string, m.geometry.Cells.Y), -1
	if m.selBox >= 0 {
		selected = int(m.boxes[m.selBox].Depth) - top
	}
	// A function's callers and callees are numbered from the function.
	zero := 0
	if m.screen == sandwichScreen {
		zero = int(m.mid)
	}
	for r := range labels {
		if depth := top + r; ((depth-zero)%5 == 0 || r == selected) && depth < profile.Deepest(m.boxes) {
			labels[r] = strconv.Itoa(depth - zero)
		}
	}
	return labels, selected
}

// describeFlame says what box is at a depth in the time [x0, x1), which one
// cell of the picture shows: the first there.
func (m *Model) describeFlame(depth int, x0, x1 uint64) (string, profile.GroupID) {
	i, ok := boxIn(m.boxes, int32(depth), x0, x1)
	if !ok {
		return "", noGroup
	}
	return m.describeBox(i)
}

// describeBox says what a box is. On a flame chart: its function and where
// that is defined, how long the box lasts, and its depth. With it is the
// function's group.
func (m *Model) describeBox(i int) (string, profile.GroupID) {
	if m.screen != flameScreen {
		return m.describeMerged(i)
	}
	b := m.boxes[i]
	f := m.p.Funcs[b.Func]
	where := f.File
	if f.File != "" && f.Line > 0 {
		where += ":" + strconv.Itoa(f.Line)
	}
	if where != "" {
		where += "  "
	}
	return fmt.Sprintf("%s  %s%s  depth %d", f.Name, where, view.Clock(b.End-b.Start), b.Depth), m.grouping.Of[b.Func]
}

// boxIn returns the first box at depth that covers any of [x0, x1), as its
// index in boxes.
func boxIn(boxes []profile.Box, depth int32, x0, x1 uint64) (int, bool) {
	i := firstBox(boxes, depth, x0)
	if i < len(boxes) && boxes[i].Depth == depth && boxes[i].Start < x1 {
		return i, true
	}
	return 0, false
}

// firstBox is the index of the first box at depth that ends after x, or of
// the first box of a later depth.
func firstBox(boxes []profile.Box, depth int32, x uint64) int {
	return sort.Search(len(boxes), func(i int) bool {
		return boxes[i].Depth > depth || (boxes[i].Depth == depth && boxes[i].End > x)
	})
}

// names returns the names to write over the flame chart on screen: for each
// box in the rows and the time it shows that is wide enough, its short name
// in its group's colours. Only what is on screen is looked at, so a deep or
// long thread costs what one screen of it does.
func (m *Model) names() []view.Text {
	on := m.on
	if on == nil || !m.boxed() || on.screen != m.screen || on.content != m.content {
		return nil
	}
	cells, v := on.geometry.Cells, on.view
	viewEnd := v.X0 + uint64(v.W)*v.CellWidth
	// A box shorter than this cannot hold minLabel whole cells.
	shortest := (viewEnd - v.X0) / uint64(max(cells.X, 1)) * (minLabel - 1)
	var rects []view.Rect
	for depth := on.top; depth < on.top+cells.Y; depth++ {
		for i := firstBox(m.boxes, int32(depth), v.X0); i < len(m.boxes); i++ {
			b := m.boxes[i]
			if int(b.Depth) != depth || b.Start >= viewEnd {
				break
			}
			if b.End-b.Start >= shortest {
				rects = append(rects, view.Rect{X0: b.Start, X1: b.End, Y: -int64(depth), ID: i})
			}
		}
	}
	text := func(l view.Label) view.Text {
		b := m.boxes[l.ID]
		group, dimmed, paint := m.boxGroup(l.ID), !m.lit(b.Func), m.shownPaint()
		return view.Text{Label: l, S: ShortName(m.p.Funcs[b.Func].Name), Fg: paint.Fg(group, dimmed), Bg: paint.Bg(group, dimmed), Selected: l.ID == m.selBox}
	}
	labels := view.Labels(rects, v, cells, on.pixels, minLabel)
	texts := make([]view.Text, 0, len(labels)+1)
	marked := false
	for _, l := range labels {
		texts = append(texts, text(l))
		marked = marked || l.ID == m.selBox
	}
	// The selected box is marked however narrow it is: in the cells it has
	// to itself, or with none, in the one its start is in.
	if l, ok := m.selectedLabel(); ok && !marked {
		texts = append(texts, text(l))
	}
	return texts
}

// selectedLabel is the cells of the picture on screen that the selected box
// is marked in, when it is in that picture: every cell that shows nothing
// else, or, for a box with no such cell, the one that shows where it starts,
// or where the picture does if the box started before it.
func (m *Model) selectedLabel() (view.Label, bool) {
	on := m.on
	if m.selBox < 0 || on == nil {
		return view.Label{}, false
	}
	b, cells, v := m.boxes[m.selBox], on.geometry.Cells, on.view
	row := int(b.Depth) - on.top
	if row < 0 || row >= cells.Y {
		return view.Label{}, false
	}
	rect := view.Rect{X0: b.Start, X1: b.End, Y: -int64(b.Depth), ID: m.selBox}
	if labels := view.Labels([]view.Rect{rect}, v, cells, on.pixels, 1); len(labels) == 1 {
		return labels[0], true
	}
	if b.End <= v.X0 {
		return view.Label{}, false
	}
	col, ok := view.Col(v, max(b.Start, v.X0), cells, on.pixels)
	return view.Label{Row: row, Col: col, Width: 1, ID: m.selBox}, ok
}

// boxNear returns the box at depth that holds the time x, or, where none
// does, the nearest to x of the boxes at that depth that are in the window
// of time, the earlier of two as near. It is an index into the boxes, or -1.
func (m *Model) boxNear(depth int32, x uint64) int {
	after := firstBox(m.boxes, depth, x) // the first that ends after x
	if after < len(m.boxes) && m.boxes[after].Depth == depth && m.boxes[after].Start <= x {
		return after
	}
	end := m.win.X0 + m.win.Span
	shown := func(i int) bool {
		return i >= 0 && i < len(m.boxes) && m.boxes[i].Depth == depth && m.boxes[i].Start < end && m.boxes[i].End > m.win.X0
	}
	before := after - 1
	switch {
	case shown(before) && shown(after):
		if x-m.boxes[before].End < m.boxes[after].Start-x {
			return before
		}
		return after
	case shown(before):
		return before
	case shown(after):
		return after
	}
	return -1
}

// selectBox makes box i the selection, looked at from the time x, or as
// near it as the box is. The window of time moves if it shows none of the
// box, and the rows scroll if they do not show its depth.
func (m *Model) selectBox(i int, x uint64) {
	b := m.boxes[i]
	m.selBox, m.selX, m.keyed = i, min(max(x, b.Start), b.End-1), true
	switch {
	case m.timed():
		m.show(m.win.Reveal(b.Start, b.End))
	case b.Start >= m.win.X0+m.win.Span || b.End <= m.win.X0:
		// A merged picture shows a box or all of it: all of it, then.
		m.zooms = nil
		m.show(m.extent)
	}
	m.rowsFollow(int(b.Depth))
	m.texts = m.names()
}

// selectDeeper moves the selection by depths, one at a time: up to the
// caller, and down to the callee at the time the selection is looked at
// from, or to the nearest box of the next depth on screen. It stops where
// there is none. The selection is brought on screen first, so the boxes
// near it are the ones on screen.
func (m *Model) selectDeeper(depths int) {
	if m.selBox < 0 {
		return
	}
	// A key that cannot move the selection still brings it on screen.
	m.selectBox(m.selBox, m.selX)
	step := int32(1)
	if depths < 0 {
		step, depths = -1, -depths
	}
	for ; depths > 0; depths-- {
		depth := m.boxes[m.selBox].Depth + step
		i := -1
		if depth >= 0 {
			i = m.boxNear(depth, m.selX)
		}
		if i < 0 {
			return
		}
		m.selectBox(i, m.selX)
	}
}

// selectBeside moves the selection to the box before it at its depth, or
// with a direction above zero the one after, whatever called it.
func (m *Model) selectBeside(direction int) {
	if m.selBox < 0 {
		return
	}
	i := m.selBox - 1
	if direction > 0 {
		i = m.selBox + 1
	}
	// On a merged picture, zoomed into a box, the boxes beside are those
	// on screen.
	shown := func(b profile.Box) bool {
		return m.timed() || (b.Start < m.win.X0+m.win.Span && b.End > m.win.X0)
	}
	if i >= 0 && i < len(m.boxes) && m.boxes[i].Depth == m.boxes[m.selBox].Depth && shown(m.boxes[i]) {
		m.selectBox(i, m.boxes[i].Start)
		return
	}
	// With none there, the key still brings the selection on screen.
	m.selectBox(m.selBox, m.selX)
}

// flameHits is the open thread's boxes whose functions match the search, in
// time order, and of those that start together the shallowest first.
func (m *Model) flameHits() []int {
	if m.boxHitsMade {
		return m.boxHits
	}
	m.boxHits, m.boxHitsMade = nil, true
	if m.match == nil {
		return nil
	}
	for i, b := range m.boxes {
		if m.match.Func(b.Func) {
			m.boxHits = append(m.boxHits, i)
		}
	}
	// The boxes are by depth and then by start, so equal starts stay by depth.
	sort.SliceStable(m.boxHits, func(a, b int) bool { return m.boxes[m.boxHits[a]].Start < m.boxes[m.boxHits[b]].Start })
	return m.boxHits
}

// hitFrom returns where the selected box is among hits, the open thread's
// matches: its place, and whether it is one of them. For a box that is not,
// and for no selection, the place is that of the first match after it, or
// after the window's start.
func (m *Model) hitFrom(hits []int) (int, bool) {
	from := profile.Box{Start: m.win.X0}
	if m.selBox >= 0 {
		from = m.boxes[m.selBox]
	}
	i := sort.Search(len(hits), func(k int) bool {
		h := m.boxes[hits[k]]
		return h.Start > from.Start || (h.Start == from.Start && h.Depth >= from.Depth)
	})
	return i, m.selBox >= 0 && i < len(hits) && hits[i] == m.selBox
}

// nextBoxHit selects the next box that matches the search, or with a
// direction below zero the one before. Past the last is the first.
func (m *Model) nextBoxHit(direction int) {
	hits := m.flameHits()
	n := len(hits)
	if n == 0 {
		return
	}
	i, on := m.hitFrom(hits)
	switch {
	case on:
		i += direction
	case direction < 0:
		i--
	}
	i = (i%n + n) % n
	m.selectBox(hits[i], m.boxes[hits[i]].Start)
}

// depthsOnScreen is how many depths the open thread has in the window of
// time: one more than its deepest box there. A box lies within its parent,
// so the depths that have a box in the window are 0 up to some depth, and
// the first that has none is found by halving.
func (m *Model) depthsOnScreen() int {
	end := m.win.X0 + m.win.Span
	return sort.Search(profile.Deepest(m.boxes), func(depth int) bool {
		i := firstBox(m.boxes, int32(depth), m.win.X0)
		return i == len(m.boxes) || int(m.boxes[i].Depth) != depth || m.boxes[i].Start >= end
	})
}
