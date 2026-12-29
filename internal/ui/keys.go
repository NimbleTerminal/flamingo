// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

package ui

import (
	"fmt"
	"image/color"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"nimbleterminal.dev/flamingo/internal/profile"
	"nimbleterminal.dev/flamingo/internal/view"
)

// A wheel zooms by time, not by events. A trackpad reports a swipe as dozens
// of wheel events in a fraction of a second, and how many depends on the
// terminal, so an event is worth the time since the one before it: scrolling
// zooms wheelRate doublings a second however it is reported. An event with a
// pause before it is a notch of a mouse wheel, or the start of a swipe, and
// is a step of its own.
const (
	wheelPause = 150 * time.Millisecond
	wheelNotch = 1.0 / 3 // of a doubling
	wheelRate  = 1.5     // doublings a second
)

func (m *Model) handleKey(press tea.KeyPressMsg) tea.Cmd {
	m.dragging, m.marking = false, false // a key may move the window a drag began with
	switch press.String() {
	case "+", "=":
		if m.timed() {
			m.show(m.win.Zoom(true))
		}
	case "-", "_":
		if m.timed() {
			m.show(m.win.Zoom(false))
		}
	case "left", "h":
		m.sideways(-1)
	case "right", "l":
		m.sideways(1)
	case "0":
		m.zooms = nil
		m.show(m.full())
	case "up", "k":
		m.move(-1)
	case "down", "j":
		m.move(1)
	case "pgup":
		m.move(-m.pictureRows())
	case "pgdown":
		m.move(m.pictureRows())
	case ",", "<":
		if m.boxed() {
			m.selectBeside(-1)
		}
	case ".", ">":
		if m.boxed() {
			m.selectBeside(1)
		}
	case "n":
		m.next(1)
	case "N":
		m.next(-1)
	case "?":
		m.help = true
	case "[":
		if m.timed() {
			m.markEdge(true)
		}
	case "]":
		if m.timed() {
			m.markEdge(false)
		}
	case " ", "space":
		if m.screen == overviewScreen {
			m.toggleMark()
		}
	case "a":
		if m.screen == overviewScreen {
			m.clearMarks()
		}
	case "w":
		m.hideWaiting = !m.hideWaiting
		switch {
		case m.screen == overviewScreen:
			m.request++
		case !m.timed():
			m.remerge()
		} // a flame chart keeps its waiting boxes
	case "enter":
		m.enter()
	case "esc", "backspace":
		m.escape()
	case "/":
		m.startSearch()
	case "g":
		m.wholeLegend = !m.wholeLegend
	case "f":
		if m.screen != graphScreen && m.screen != sandwichScreen {
			m.open(graphScreen, profile.NoFunc)
		}
	case "t":
		if m.screen != tableScreen && m.screen != sandwichScreen {
			m.open(tableScreen, profile.NoFunc)
		}
	case "c":
		if f, ok := m.selectedFunc(); ok && (m.screen != sandwichScreen || f != m.fn) {
			m.open(sandwichScreen, f)
		}
	case "m":
		if m.inModule != nil {
			m.moduleOff = !m.moduleOff
			m.rebar()
			m.texts = m.names()
			m.request++
		}
	case "e":
		m.export()
	case "v":
		if n := len(m.p.Measures); n > 1 {
			m.measure = (m.measure + 1) % n
			m.remerge()
		}
	case "i":
		// Inverted, a box is of many stacks, and has no one stack of
		// the other side to be compared with.
		if m.screen == graphScreen && !m.diff {
			m.inverted = !m.inverted
			m.build()
		}
	case "s":
		if m.screen == tableScreen {
			orders := sortOrders
			if m.diff {
				orders++ // and by change
			}
			m.sortBy = (m.sortBy + 1) % orders
			m.sortRows()
		}
	}
	return nil
}

// sideways is the left and right arrows: on a screen of time they move the
// time, and on a merged picture, which has none, they select the box
// before or after.
func (m *Model) sideways(direction int) {
	switch {
	case m.timed():
		m.show(m.win.Pan(direction))
	case m.boxed():
		m.selectBeside(direction)
	}
}

// enter is Enter: it opens the selected thread, zooms the merged graph into
// the selected box, makes the table's selected function the search, and
// shows the callers and callees of the selected one of a function's.
func (m *Model) enter() {
	switch m.screen {
	case overviewScreen:
		m.openThread(m.sel)
	case graphScreen:
		m.zoomIn()
	case tableScreen:
		if f, ok := m.selectedFunc(); ok {
			m.apply(m.p.Funcs[f].Name)
		}
	case sandwichScreen:
		if f, ok := m.selectedFunc(); ok && f != m.fn {
			m.open(sandwichScreen, f)
		}
	}
}

// move moves the selection by rows: on the overview to another thread, on a
// picture of boxes to another depth, and on the table to another function.
// The rows follow it.
func (m *Model) move(rows int) {
	switch {
	case m.boxed():
		m.selectDeeper(rows)
	case m.screen == tableScreen:
		m.row, m.keyed = min(max(m.row+rows, 0), max(len(m.funcs)-1, 0)), true
	default:
		m.sel, m.keyed = min(max(m.sel+rows, 0), len(m.order)-1), true
	}
}

// next goes to the next match of the search, or with a direction below zero
// the one before. With no search it does nothing.
func (m *Model) next(direction int) {
	switch {
	case m.match == nil:
	case m.boxed():
		m.nextBoxHit(direction)
	case m.screen == tableScreen:
		// The next row that matches, around from the last to the first.
		for i, n := 1, len(m.funcs); i <= n; i++ {
			if row := ((m.row+direction*i)%n + n) % n; m.match.Func(m.funcs[row].Func) {
				m.row, m.keyed = row, true
				return
			}
		}
	default:
		m.nextHit(direction)
	}
}

// clickName selects the thread whose name a click of the left button is on:
// the cells left of the overview's picture.
func (m *Model) clickName(x, cellY int, button tea.MouseButton) {
	if m.screen != overviewScreen || button != tea.MouseLeft || x < 0 || x >= m.gutter || cellY < 0 || cellY >= m.geometry.Cells.Y {
		return
	}
	if row := m.shownTop() + cellY; row < len(m.order) {
		m.sel, m.keyed = row, true
	}
}

// helpLine is the keys, in at most width cells: where they do not all fit,
// the ones that matter least are left out, never half of one.
func (m *Model) helpLine(width int) string {
	// Each key with how soon it goes: the highest first.
	type item struct {
		text string
		drop int
	}
	match := item{}
	if m.match != nil {
		match = item{"n/N match", 3}
	}
	var items []item
	switch m.screen {
	case flameScreen:
		items = []item{{"+/- zoom", 4}, {"←/→ pan", 5}, {"↑/↓ ,/. select", 6}, {"0 all", 7}, {"/ search", 1}, match, {"f graph", 3}, {"c callers", 4}, {"g groups", 2}, {"esc threads", 2}}
	case graphScreen:
		items = []item{{"↑/↓ ←/→ select", 5}, {"enter zoom", 3}, {"i invert", 4}, {"w waiting", 4}, {"/ search", 1}, match, {"t table", 3}, {"c callers", 4}, {"g groups", 6}, {"esc back", 2}}
	case tableScreen:
		items = []item{{"↑/↓ select", 5}, {"s sort", 3}, {"enter search", 3}, {"w waiting", 4}, {"/ search", 1}, match, {"f graph", 3}, {"c callers", 3}, {"g groups", 6}, {"esc back", 2}}
	case sandwichScreen:
		items = []item{{"↑/↓ ←/→ select", 5}, {"enter its callers", 3}, {"w waiting", 4}, {"/ search", 1}, match, {"g groups", 6}, {"esc back", 2}}
	default:
		items = []item{{"+/- zoom", 4}, {"←/→ pan", 5}, {"↑/↓ select", 6}, {"0 all", 7}, {"w waiting", 3}, {"/ search", 1}, match, {"[ ] range", 4}, {"f graph", 3}, {"t table", 3}, {"g groups", 2}, {"enter open", 2}}
	}
	switch {
	case m.diff:
		_, other := m.side()
		items = append(items, item{"v " + other, 3})
		for i, it := range items {
			if it.text == "i invert" { // which two profiles compared cannot be
				items[i] = item{}
			}
		}
	case len(m.p.Measures) > 1:
		items = append(items, item{"v type", 3})
	}
	if !m.p.Timed() && len(m.back) == 0 {
		// There is nothing for Esc to go back to.
		for i, it := range items {
			if it.text == "esc back" {
				items[i] = item{}
			}
		}
	}
	items = append(items, item{"? keys", 1}, item{"q quit", 0})
	for cut := 8; ; cut-- {
		var keys []string
		for _, it := range items {
			if it.text != "" && it.drop < cut {
				keys = append(keys, it.text)
			}
		}
		line := strings.Join(keys, "  ")
		if lipgloss.Width(line) <= width || cut <= 1 {
			return line
		}
	}
}

// grab starts a drag when the left button goes down on a cell of the
// picture: not on the lines above and below it, nor on the names.
func (m *Model) grab(cellX, cellY int, button tea.MouseButton) {
	cells := m.geometry.Cells
	m.dragging = button == tea.MouseLeft && cellX >= 0 && cellX < cells.X && cellY >= 0 && cellY < cells.Y
	m.dragFrom, m.dragWin, m.dragRow, m.dragMoved = cellX, m.win, cellY, false
}

// release ends a drag. A press and a release with no move between them is a
// click: on a thread's row of the overview it selects and opens the thread,
// on a box of a picture of boxes it selects the box, and on a row of the
// table the row.
func (m *Model) release() {
	clicked := m.dragging && !m.dragMoved
	m.dragging = false
	if !clicked {
		return
	}
	if m.screen == tableScreen {
		if row := m.top + m.dragRow - 1; m.dragRow > 0 && row < len(m.funcs) {
			m.row, m.keyed = row, true
		}
		return
	}
	if m.on == nil || m.on.screen != m.screen {
		return
	}
	if m.screen == overviewScreen {
		m.openThread(m.on.top + m.dragRow)
		return
	}
	cells := m.on.geometry.Cells
	if m.on.content != m.content || m.dragFrom >= cells.X || m.dragRow >= cells.Y || m.on.pixels.X <= 0 || m.on.pixels.Y <= 0 {
		return
	}
	x0, x1, _, _ := view.CellRect(m.on.view, m.dragFrom, m.dragRow, cells, m.on.pixels)
	if i, ok := boxIn(m.boxes, int32(m.on.top+m.dragRow), x0, x1); ok {
		m.selectBox(i, x0)
	}
}

// The colours of the list of keys, which is written over the picture.
var (
	helpFg = color.RGBA{0xe6, 0xe9, 0xee, 0xff}
	helpBg = color.RGBA{0x1c, 0x21, 0x2b, 0xff}
)

// helpKeys is the keys of the screen in view, each with what it does there.
func (m *Model) helpKeys() []string {
	common := []string{
		"/  n N           search by function name; the next and the previous match",
		"g                every group's colour",
	}
	var keys []string
	switch m.screen {
	case flameScreen:
		keys = append([]string{
			"keys: one thread's flame chart",
			"↑ ↓  k j         select the caller, or the callee (PgUp PgDn: a screen)",
			", .              select the box before, or after, at this depth",
			"click            select a box",
			"+ -, wheel       zoom in and out in time",
			"← →  h l, drag   move earlier and later",
			"0                the whole profile",
			"[ ]              the range starts, or ends, at the screen's edge",
			"right-drag       mark a range (or Alt and drag)",
			"f  t             this thread's merged flame graph, or its functions",
			"c                callers and callees of the selected function",
		}, common...)
		keys = append(keys, "esc              back to the threads")
	case graphScreen:
		keys = append([]string{
			"keys: the selection's merged flame graph",
			"↑ ↓  k j         select the caller, or the heaviest callee",
			"← →  h l  , .    select the box before, or after, at this depth",
			"click            select a box",
			"enter            zoom into the selected box",
			"0                all of it again",
			"i                invert: what stacks end in first, callers below",
			"w                leave out or count " + m.grouping.WaitingLabel(),
			"t                the functions, as a table",
			"c                callers and callees of the selected function",
		}, common...)
		keys = append(keys, "esc              out of the zoom, and then back")
	case tableScreen:
		keys = append([]string{
			"keys: the selection's functions",
			"↑ ↓  k j         select a function (PgUp PgDn: a screen)",
			"s                order by own time, by total, by name",
			"enter            search for the selected function",
			"w                leave out or count " + m.grouping.WaitingLabel(),
			"f                the merged flame graph",
			"c                callers and callees of the selected function",
		}, common...)
		keys = append(keys, "esc              back")
	case sandwichScreen:
		keys = append([]string{
			"keys: a function's callers, above it, and callees, below",
			"↑ ↓  k j         select the box above, or below",
			"← →  h l  , .    select the box before, or after, on this row",
			"click            select a box",
			"enter, c         callers and callees of the selected function",
			"w                leave out or count " + m.grouping.WaitingLabel(),
		}, common...)
		keys = append(keys, "esc              back")
	default:
		keys = append([]string{
			"keys: every thread over time",
			"↑ ↓  k j         select a thread (PgUp PgDn: a screen)",
			"enter            open its flame chart",
			"click            a row: open it; a name: select it",
			"+ -, wheel       zoom in and out in time",
			"← →  h l, drag   move earlier and later",
			"0                the whole profile",
			"w                hide or show " + m.grouping.WaitingLabel(),
			"[ ]              the range starts, or ends, at the screen's edge",
			"right-drag       mark a range (or Alt and drag)",
			"space  a         mark the thread; every thread again",
			"f  t             the range and the marked threads, merged: graph, functions",
		}, common...)
		keys = append(keys, "esc              clear the range, and then the search")
	}
	if m.diff {
		kept := keys[:0]
		for _, k := range keys {
			if !strings.HasPrefix(k, "i  ") {
				kept = append(kept, k)
			}
		}
		keys = kept
	}
	if m.inModule != nil {
		keys = append(keys, "m                dim, or not, what is outside "+m.module)
	}
	if m.save != nil {
		keys = append(keys, "e                write what is added up as folded stacks")
	}
	if n := len(m.p.Measures); n > 1 {
		if m.diff {
			_, other := m.side()
			keys = append(keys, "v                the other side: "+other)
		} else {
			keys = append(keys, fmt.Sprintf("v                the next of the file's %d sample types", n))
		}
	}
	return append(keys, "q                quit")
}

// helpTexts is the list of keys as lines to write over the picture, in its
// middle: as many as it has rows for, each cut to its width.
func (m *Model) helpTexts() []view.Text {
	cells, lines := m.geometry.Cells, m.helpKeys()
	width := 0
	for _, l := range lines {
		width = max(width, ansi.StringWidthWc(l)+2)
	}
	width, lines = min(width, cells.X), lines[:min(len(lines), max(cells.Y, 0))]
	col, row := (cells.X-width)/2, (cells.Y-len(lines))/2
	texts := make([]view.Text, len(lines))
	for i, l := range lines {
		texts[i] = view.Text{Label: view.Label{Row: row + i, Col: col, Width: width}, S: l, Fg: helpFg, Bg: helpBg}
	}
	return texts
}

// drag pans the window as the pointer moves with the button held: by the
// cells it is from where it went down, of the picture's width, so that the
// time that was under the pointer stays under it. A move with the button up
// ends a drag whose release the terminal did not report.
func (m *Model) drag(cellX int, button tea.MouseButton) {
	switch {
	case !m.dragging:
	case button != tea.MouseLeft:
		m.dragging = false
	default:
		m.dragMoved = m.dragMoved || cellX != m.dragFrom
		if m.timed() { // a merged picture has no time to move
			m.show(m.dragWin.Dragged(cellX-m.dragFrom, m.geometry.Cells.X))
		}
	}
}

// wheel zooms in or out for one wheel event.
func (m *Model) wheel(in bool) {
	if !m.timed() {
		return // a merged picture is zoomed into a box, with Enter
	}
	m.dragging = false // the window a drag began with is no longer the one shown
	now := m.now()
	gap := now.Sub(m.wheeled)
	m.wheeled = now
	octaves := wheelNotch
	if gap < wheelPause {
		octaves = wheelRate * max(gap.Seconds(), 0)
	}
	m.show(m.win.ZoomBy(in, octaves))
}
