// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

package ui

import (
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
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
		m.scroll(-1)
	case "down", "j":
		m.scroll(1)
	case "pgup":
		m.scroll(-max(m.geometry.Cells.Y, 1))
	case "pgdown":
		m.scroll(max(m.geometry.Cells.Y, 1))
	case "w":
		m.hideWaiting = !m.hideWaiting
		if m.screen == overviewScreen { // a flame chart keeps its waiting boxes
			m.request++
		}
	case "enter":
		m.openThread(m.rowUnderMouse())
	case "esc", "backspace":
		m.back()
	case "/":
		m.startSearch()
	case "g":
		m.wholeLegend = !m.wholeLegend
	}
	return nil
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
		{"+/- zoom", 4}, {"←/→ pan", 5}, {"↑/↓ scroll", 6}, {"0 all", 7},
		{"w waiting", 3}, {"/ search", 1}, {"g groups", 2}, {"enter open", 2}, {"q quit", 0},
	}
	if m.screen == flameScreen {
		items[4], items[7] = item{}, item{"esc threads", 2}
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
// click, which on a thread's row of the overview opens the thread.
func (m *Model) release() {
	clicked := m.dragging && !m.dragMoved
	m.dragging = false
	if clicked && m.screen == overviewScreen && m.on != nil && m.on.screen == overviewScreen {
		m.openThread(m.on.top + m.dragRow)
	}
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
