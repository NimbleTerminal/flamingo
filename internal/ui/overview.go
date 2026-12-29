// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

package ui

import (
	"fmt"
	"sort"
	"strconv"

	"nimbleterminal.dev/flamingo/internal/profile"
	"nimbleterminal.dev/flamingo/internal/view"
)

// overviewLabels is the name and id of the thread on each row of the
// picture, from the row top: the name cut so that the id, which tells
// threads of one name apart, always shows. A terminal too narrow for names
// has the selection's mark beside the selected row, and nothing else.
func (m *Model) overviewLabels(top int) []string {
	width := max(m.gutter-1, 0)
	labels := make([]string, 0, m.geometry.Cells.Y)
	for row := top; row < len(m.order) && len(labels) < m.geometry.Cells.Y; row++ {
		if m.width < minGutterTerminal {
			mark := ""
			if row == m.sel {
				mark = view.SelectedMark
			}
			labels = append(labels, mark)
			continue
		}
		th := m.p.Threads[m.order[row]]
		tid := strconv.FormatInt(th.TID, 10)
		labels = append(labels, clip(clip(th.Name, width-len(tid)-1)+" "+tid, width))
	}
	return labels
}

// describeOverview says what the thread on a row was doing in the time
// [x0, x1), which one cell of the picture shows: the first of its runs
// there, and that run's group. It says nothing where the thread was not
// sampled.
func (m *Model) describeOverview(row int, x0, x1 uint64) (string, profile.GroupID) {
	if row < 0 || row >= len(m.order) {
		return "", noGroup
	}
	thread := m.order[row]
	r, ok := runIn(m.runs[thread], x0, x1)
	if !ok {
		return "", noGroup
	}
	group := m.grouping.OfRun(m.p, r)
	if m.hideWaiting && group == m.grouping.Waiting {
		return "", noGroup // it is not drawn
	}
	th := m.p.Threads[thread]
	at := max(x0, r.Start)
	what := "(no stack)"
	if r.Stack != profile.NoStack {
		node := m.p.Stacks[r.Stack]
		frames := "frames"
		if node.Depth == 0 {
			frames = "frame"
		}
		what = fmt.Sprintf("%s  %d %s", m.p.Funcs[node.Func].Name, node.Depth+1, frames)
	}
	// What the profile measured of the thread then, where it did.
	if m.p.CPUMeasured {
		if r.Off {
			what += "  off CPU"
		} else {
			what += "  on CPU"
		}
	}
	for _, state := range []struct {
		name      string
		stretches []profile.Stretch
	}{{"has GIL", th.HasGIL}, {"waiting for GIL", th.WaitingForGIL}, {"GC collecting", th.Collecting}} {
		if profile.In(state.stretches, at) {
			what += ", " + state.name
		}
	}
	return fmt.Sprintf("thread %s %d  %s  %s", th.Name, th.TID, view.Clock(at-m.whole.FileX0), what), group
}

// runIn returns the first run that covers any of [x0, x1).
func runIn(runs []profile.Run, x0, x1 uint64) (profile.Run, bool) {
	if r, ok := profile.RunAt(runs, x0); ok {
		return r, true
	}
	i := sort.Search(len(runs), func(i int) bool { return runs[i].Start >= x0 })
	if i < len(runs) && runs[i].Start < x1 {
		return runs[i], true
	}
	return profile.Run{}, false
}

// hit is a match of the search on the overview: a stretch of a row, a
// thread, in which a matching function is on the stack.
type hit struct {
	start, end uint64
	row        int
}

// overviewHits is the overview's matches, in time order, and of those that
// start together by row. Runs that touch are one match, whatever their
// groups.
func (m *Model) overviewHits() []hit {
	if m.hitsMade {
		return m.hits
	}
	m.hits, m.hitsMade = nil, true
	if m.match == nil {
		return nil
	}
	// From the runs, not the bars: a bar is also dimmed for being outside
	// the module, and is still a match.
	for row, thread := range m.order {
		first := len(m.hits)
		for _, r := range m.runs[thread] {
			if !m.match.Stack(r.Stack) {
				continue
			}
			if n := len(m.hits); n > first && m.hits[n-1].end == r.Start {
				m.hits[n-1].end = r.End
				continue
			}
			m.hits = append(m.hits, hit{start: r.Start, end: r.End, row: row})
		}
	}
	sort.SliceStable(m.hits, func(i, j int) bool { return m.hits[i].start < m.hits[j].start })
	return m.hits
}

// nextHit goes to the next match of the overview, or with a direction below
// zero the one before: from the match last gone to while any of it is on
// screen, and otherwise from where the window starts. Past the last is the
// first. Its thread is selected, and the window shows it.
func (m *Model) nextHit(direction int) {
	hits := m.overviewHits()
	n := len(hits)
	if n == 0 {
		return
	}
	i := m.hit
	if i >= 0 && i < n && hits[i].start < m.win.X0+m.win.Span && hits[i].end > m.win.X0 {
		i += direction
	} else {
		i = sort.Search(n, func(k int) bool { return hits[k].start >= m.win.X0 })
		if direction < 0 {
			i--
		}
	}
	m.hit = (i%n + n) % n
	m.sel, m.keyed = hits[m.hit].row, true
	m.show(m.win.Reveal(hits[m.hit].start, hits[m.hit].end))
}
