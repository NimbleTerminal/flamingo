// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

package ui

import (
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
	m.dragging = false // a key may move the window a drag began with
	switch press.String() {
	case "+", "=":
		m.show(m.win.Zoom(true))
	case "-", "_":
		m.show(m.win.Zoom(false))
	case "left", "h":
		m.show(m.win.Pan(-1))
	case "right", "l":
		m.show(m.win.Pan(1))
	case "0":
		m.show(m.whole)
	case "up", "k":
		m.move(-1)
	case "down", "j":
		m.move(1)
	case "pgup":
		m.move(-max(m.geometry.Cells.Y, 1))
	case "pgdown":
		m.move(max(m.geometry.Cells.Y, 1))
	case ",", "<":
		if m.screen == flameScreen {
			m.selectBeside(-1)
		}
	case ".", ">":
		if m.screen == flameScreen {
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
		if m.screen == overviewScreen { // a flame chart keeps its waiting boxes
			m.request++
		}
	case "enter":
		m.openThread(m.sel)
	case "esc", "backspace":
		m.goBack()
	case "/":
		m.startSearch()
	case "g":
		m.wholeLegend = !m.wholeLegend
	}
	return nil
}

// move moves the selection by rows: on the overview to another thread, and
// on a flame chart to another depth. The rows follow it.
func (m *Model) move(rows int) {
	if m.screen == flameScreen {
		m.selectDeeper(rows)
		return
	}
	m.sel, m.keyed = min(max(m.sel+rows, 0), len(m.order)-1), true
}

// next goes to the next match of the search, or with a direction below zero
// the one before. With no search it does nothing.
func (m *Model) next(direction int) {
	switch {
	case m.match == nil:
	case m.screen == flameScreen:
		m.nextBoxHit(direction)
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
	items := []item{
		{"+/- zoom", 4}, {"←/→ pan", 5}, {"↑/↓ select", 6}, {"0 all", 7},
		{"w waiting", 3}, {"/ search", 1}, {}, {"g groups", 2}, {"enter open", 2}, {"? keys", 1}, {"q quit", 0},
	}
	if m.screen == flameScreen {
		items[2], items[4], items[8] = item{"↑/↓ ,/. select", 6}, item{}, item{"esc threads", 2}
	}
	if m.match != nil {
		items[6] = item{"n/N match", 3}
	}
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
// and on a box of a flame chart it selects the box.
func (m *Model) release() {
	clicked := m.dragging && !m.dragMoved
	m.dragging = false
	if !clicked || m.on == nil || m.on.screen != m.screen {
		return
	}
	if m.screen == overviewScreen {
		m.openThread(m.on.top + m.dragRow)
		return
	}
	cells := m.on.geometry.Cells
	if m.on.thread != m.thread || m.dragFrom >= cells.X || m.dragRow >= cells.Y || m.on.pixels.X <= 0 || m.on.pixels.Y <= 0 {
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
	if m.screen == flameScreen {
		return []string{
			"keys: one thread's flame chart",
			"↑ ↓  k j         select the caller, or the callee",
			", .              select the box before, or after, at this depth",
			"PgUp PgDn        select a screen of depths up, or down",
			"click            select a box",
			"+ -, wheel       zoom in and out in time",
			"← →  h l, drag   move earlier and later",
			"0                the whole profile",
			"/                search by function name",
			"n N              the next and the previous match",
			"g                every group's colour",
			"esc              back to the threads",
			"q                quit",
		}
	}
	return []string{
		"keys: every thread over time",
		"↑ ↓  k j         select a thread",
		"PgUp PgDn        select a screen up, or down",
		"enter            open its flame chart",
		"click            a row: open it; a name: select it",
		"+ -, wheel       zoom in and out in time",
		"← →  h l, drag   move earlier and later",
		"0                the whole profile",
		"w                hide or show " + profile.WaitingName,
		"/                search by function name",
		"n N              the next and the previous match",
		"g                every group's colour",
		"esc              clear the search",
		"q                quit",
	}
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
		m.show(m.dragWin.Dragged(cellX-m.dragFrom, m.geometry.Cells.X))
	}
}

// wheel zooms in or out for one wheel event.
func (m *Model) wheel(in bool) {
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
