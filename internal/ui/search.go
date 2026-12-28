package ui

import (
	"fmt"
	"math"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"flamingo/internal/profile"
)

// newInput is the line a search is typed on, in place of the keys.
func newInput() textinput.Model {
	in := textinput.New()
	in.Prompt = "/"
	in.Placeholder = "part of a function's name, then enter (esc to cancel)"
	return in
}

// startSearch opens the search line, empty.
func (m *Model) startSearch() tea.Cmd {
	m.searching = true
	m.input.Reset()
	m.input.SetWidth(max(m.width-2, 1))
	return m.input.Focus()
}

// searchKey is a key while the search line is open: Enter applies what is
// typed, Esc closes the line and keeps the search there was, and every other
// key is the line's.
func (m *Model) searchKey(press tea.KeyPressMsg) tea.Cmd {
	switch press.String() {
	case "enter":
		m.searching = false
		m.input.Blur()
		m.apply(m.input.Value())
		return nil
	case "esc":
		m.searching = false
		m.input.Blur()
		return nil
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(press)
	return cmd
}

// apply makes query the search, or with an empty one clears it: both
// pictures dim what does not match, so the bars are made again, and the
// next picture has new spans.
func (m *Model) apply(query string) {
	m.match = profile.NewMatch(m.p, query)
	m.share = 0
	if m.match != nil {
		m.share = m.match.Share(m.runs)
	}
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
	case m.match.Count == 1:
		return fmt.Sprintf("/%s/  1 function  %s of sampled time", m.match.Query, percent(m.share))
	}
	return fmt.Sprintf("/%s/  %d functions  %s of sampled time", m.match.Query, m.match.Count, percent(m.share))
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
