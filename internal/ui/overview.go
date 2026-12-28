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
// threads of one name apart, always shows.
func (m *Model) overviewLabels(top int) []string {
	width := max(m.gutter-1, 0)
	labels := make([]string, 0, m.geometry.Cells.Y)
	for row := top; row < len(m.order) && len(labels) < m.geometry.Cells.Y; row++ {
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
	group := m.grouping.OfStack(m.p, r.Stack)
	if m.hideWaiting && group == m.grouping.Waiting {
		return "", noGroup // it is not drawn
	}
	th := m.p.Threads[thread]
	what := "(no stack)"
	if r.Stack != profile.NoStack {
		node := m.p.Stacks[r.Stack]
		frames := "frames"
		if node.Depth == 0 {
			frames = "frame"
		}
		what = fmt.Sprintf("%s  %d %s", m.p.Funcs[node.Func].Name, node.Depth+1, frames)
	}
	return fmt.Sprintf("thread %s %d  %s  %s", th.Name, th.TID, view.Clock(max(x0, r.Start)-m.whole.FileX0), what), group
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
