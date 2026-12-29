// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

package ui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"nimbleterminal.dev/flamingo/internal/profile"
	"nimbleterminal.dev/flamingo/internal/view"
)

// The merged views are of a selection: a range of time and a set of
// threads. Both are chosen on the screens that have time across. The range
// is marked at the edges of the screen, or by a drag with the right button
// or with Alt held, since a plain drag moves the time. The threads are
// marked one at a time on the overview.

// rangeStyle is the colour of the range's ruler and of a marked thread's
// mark.
var rangeStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("14"))

// The ruler's line over the range, and the mark beside a marked thread.
const (
	rulerMark  = "━"
	threadMark = "•"
)

// setRange makes [start, end) the range, cut to the profile. A range that
// is all of the profile, or nothing, is no range.
func (m *Model) setRange(start, end uint64) {
	start, end = max(start, m.whole.FileX0), min(end, m.whole.FileX1)
	m.ranged = start < end && (start != m.whole.FileX0 || end != m.whole.FileX1)
	m.rangeStart, m.rangeEnd = start, end
}

// markEdge puts an end of the range at an edge of the screen: its start at
// the left edge, or its end at the right. The other end stays where it is,
// or with no range yet is the profile's; if that would leave nothing
// between them, it is the profile's again.
func (m *Model) markEdge(start bool) {
	from, to := m.whole.FileX0, m.whole.FileX1
	if m.ranged {
		from, to = m.rangeStart, m.rangeEnd
	}
	if start {
		if from = m.win.X0; from >= to {
			to = m.whole.FileX1
		}
	} else {
		if to = m.win.X0 + m.win.Span; to <= from {
			from = m.whole.FileX0
		}
	}
	m.setRange(from, to)
}

// cellTime is the time that a cell of the picture on screen shows, when the
// picture is of the screen in view and that has time across.
func (m *Model) cellTime(cellX, cellY int) (x0, x1 uint64, ok bool) {
	if m.on == nil || !m.timed() || m.on.screen != m.screen || m.on.pixels.X <= 0 || m.on.pixels.Y <= 0 {
		return 0, 0, false
	}
	cells := m.on.geometry.Cells
	if cellX < 0 || cellX >= cells.X || cellY < 0 || cellY >= cells.Y {
		return 0, 0, false
	}
	x0, x1, _, _ = view.CellRect(m.on.view, cellX, cellY, cells, m.on.pixels)
	return x0, x1, true
}

// markFromCell begins a drag that marks a range, at a cell of the picture.
func (m *Model) markFromCell(cellX, cellY int) {
	m.dragging = false
	x0, x1, ok := m.cellTime(cellX, cellY)
	m.marking, m.markFrom, m.markedMove = ok, [2]uint64{x0, x1}, false
}

// markTo carries a drag that marks a range to another cell: the range is
// from the cell the drag began in to the one the pointer is in, both
// included. A move with no button down ends a drag whose release the
// terminal did not report, and a press with no move marks nothing.
func (m *Model) markTo(cellX int, button tea.MouseButton) {
	if button != tea.MouseRight && button != tea.MouseLeft {
		m.marking = false
		return
	}
	cells := m.geometry.Cells
	x0, x1, ok := m.cellTime(min(max(cellX, 0), cells.X-1), 0)
	if !ok || (!m.markedMove && x0 == m.markFrom[0]) {
		return
	}
	m.markedMove = true
	m.setRange(min(x0, m.markFrom[0]), max(x1, m.markFrom[1]))
}

// rangeText says what the range is, from the profile's start, and how long.
func (m *Model) rangeText() string {
	return view.Clock(m.rangeStart-m.whole.FileX0) + " to " + view.Clock(m.rangeEnd-m.whole.FileX0) + " (" + view.Clock(m.rangeEnd-m.rangeStart) + ")"
}

// ruler is the line above the picture that shows where the range is: a
// line over the cells of the picture on screen that show any of it.
func (m *Model) ruler() string {
	line := strings.Repeat(" ", m.gutter)
	if m.on == nil || m.on.screen != m.screen || m.on.geometry.Cells != m.geometry.Cells {
		return line
	}
	cells, v := m.on.geometry.Cells, m.on.view
	end := v.X0 + uint64(max(v.W, 0))*v.CellWidth
	if m.rangeEnd <= v.X0 || m.rangeStart >= end {
		return line
	}
	first, ok1 := view.Col(v, max(m.rangeStart, v.X0), cells, m.on.pixels)
	last, ok2 := view.Col(v, min(m.rangeEnd, end)-1, cells, m.on.pixels)
	if !ok1 || !ok2 || last < first {
		return line
	}
	return line + strings.Repeat(" ", first) + rangeStyle.Render(strings.Repeat(rulerMark, last-first+1))
}

// toggleMark marks the selected thread for the merged views, or takes its
// mark away.
func (m *Model) toggleMark() {
	thread := m.order[m.sel]
	if m.marks[thread] = !m.marks[thread]; m.marks[thread] {
		m.marked++
	} else {
		m.marked--
	}
	m.keyed = true
}

// clearMarks takes every thread's mark away: the merged views are of every
// thread again.
func (m *Model) clearMarks() {
	clear(m.marks)
	m.marked = 0
}

// markCell is the cell between the gutter and a row of the picture: the
// mark of a marked thread on the overview, and otherwise a space.
func (m *Model) markCell(row int) string {
	if at := m.shownTop() + row; m.screen == overviewScreen && at < len(m.order) && m.marks[m.order[at]] {
		return rangeStyle.Render(threadMark)
	}
	return " "
}

// selection is what a merged view opened from the screen in view is of: the
// range that is marked, or all of the profile's time; and the open thread
// of a flame chart, or on the overview the threads that are marked, or with
// none marked every thread.
func (m *Model) selection() profile.Selection {
	s := profile.Selection{Start: m.whole.FileX0, End: m.whole.FileX1}
	if m.ranged {
		s.Start, s.End = m.rangeStart, m.rangeEnd
	}
	switch {
	case m.screen == flameScreen:
		s.Threads = make([]bool, len(m.p.Threads))
		s.Threads[m.thread] = true
	case m.marked > 0:
		s.Threads = append([]bool(nil), m.marks...)
	}
	return s
}
