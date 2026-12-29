// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

package ui

import (
	"fmt"
	"math"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/rivo/uniseg"
	"nimbleterminal.dev/ntconsole"

	"nimbleterminal.dev/flamingo/internal/profile"
	"nimbleterminal.dev/flamingo/internal/view"
)

// newInput is the line a search is typed on, in place of the keys. It is
// ntconsole's editor and not a Bubbles text input: that one brings in a
// clipboard module that does not build for a browser.
func newInput() *ntconsole.Editor {
	in := ntconsole.NewEditor()
	in.Prompt = "/"
	in.Placeholder = "part of a function's name, then enter (esc to cancel)"
	in.CharLimit = 256
	return in
}

// startSearch opens the search line, empty.
func (m *Model) startSearch() {
	m.searching = true
	m.input.Reset()
}

// searchInput is a key or a paste while the search line is open: Enter
// applies what is typed, Esc closes the line and keeps the search there was,
// and everything else is the line's.
func (m *Model) searchInput(k ntconsole.Key) {
	switch ev := m.input.Update(k); ev.Kind {
	case ntconsole.EventSubmit:
		m.searching = false
		m.apply(ev.Text)
	case ntconsole.EventCancel:
		m.searching = false
	}
}

var (
	cursorStyle = lipgloss.NewStyle().Reverse(true)
	promptStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("7"))
)

// searchLine draws the search line in width cells: the prompt, what is typed
// with the cursor on it in reverse, or before anything is typed a hint. Of a
// line longer than that, the part about the cursor shows.
func (m *Model) searchLine(width int) string {
	line, at := m.input.Line()
	var prompt, text string
	muted := false
	for _, span := range line {
		switch span.Role {
		case ntconsole.RolePrompt:
			prompt += span.Text
		case ntconsole.RoleMuted:
			text, muted = text+span.Text, true
		default:
			text += span.Text
		}
	}
	at = min(max(at-len(prompt), 0), len(text))
	before, under, after := text[:at], " ", ""
	if at < len(text) {
		under, _, _, _ = uniseg.FirstGraphemeClusterInString(text[at:], -1)
		after = text[at+len(under):]
	}
	// The cursor's cell always shows: what is before it gives way first,
	// from its left, and then what is after it.
	room := max(width-ansi.StringWidth(prompt)-ansi.StringWidth(under), 0)
	if w := ansi.StringWidth(before); w > room {
		before = ansi.TruncateLeft(before, w-room+1, "…")
	}
	after = ansi.Truncate(after, max(room-ansi.StringWidth(before), 0), "…")
	rest := lipgloss.NewStyle()
	if muted {
		rest = dimStyle
	}
	return promptStyle.Render(prompt) + rest.Render(before) + cursorStyle.Render(under) + rest.Render(after)
}

// apply makes query the search, or with an empty one clears it: both
// pictures dim what does not match, so the bars are made again, and the
// next picture has new spans.
func (m *Model) apply(query string) {
	m.match = profile.NewMatch(m.p, query)
	m.hits, m.hitsMade, m.hit = nil, false, -1
	m.boxHits, m.boxHitsMade = nil, false
	m.searchShare = 0
	if m.match != nil {
		m.searchShare = m.match.Share(m.runs)
	}
	m.texts = m.names()
	m.rebar()
	m.request++
}

// searchStatus says what the search is and how much it found: the functions
// whose names match, and the share of the sampled time, over all threads,
// that has one of them on the stack.
func (m *Model) searchStatus() string {
	switch {
	case m.match == nil:
		return ""
	case m.match.Count == 0:
		return fmt.Sprintf("/%s/  0 functions", m.match.Query)
	}
	// On a merged screen the share is of what the screen adds up.
	share, of := m.searchShare, "sampled time"
	switch {
	case !m.p.Timed():
		share, of = m.matchedShare(), "the file"
	case !m.timed():
		share, of = m.matchedShare(), "the selection"
	}
	if m.match.Count == 1 {
		return fmt.Sprintf("/%s/%s  1 function  %s of %s", m.match.Query, m.hitStatus(), percent(share), of)
	}
	return fmt.Sprintf("/%s/%s  %d functions  %s of %s", m.match.Query, m.hitStatus(), m.match.Count, percent(share), of)
}

// hitStatus says which match n or N last went to, of how many: on the
// overview with when it starts, and on a flame chart while the selected box
// is one. It comes straight after the search, where a narrow title still
// has it.
func (m *Model) hitStatus() string {
	if m.screen == tableScreen {
		return ""
	}
	if m.boxed() {
		hits := m.flameHits()
		if i, on := m.hitFrom(hits); on {
			return fmt.Sprintf("  match %d of %d", i+1, len(hits))
		}
		return ""
	}
	if hits := m.overviewHits(); m.hit >= 0 && m.hit < len(hits) {
		return fmt.Sprintf("  match %d of %d at %s", m.hit+1, len(hits), view.Clock(hits[m.hit].start-m.whole.FileX0))
	}
	return ""
}

// percent writes a share of 0 to 1: whole percents, and below one percent
// that it is, not 0%.
func percent(share float64) string {
	switch p := share * 100; {
	case p > 0 && p < 1:
		return "<1%"
	case p > 99 && p < 100:
		return ">99%"
	default:
		return fmt.Sprintf("%d%%", int(math.Round(p)))
	}
}
