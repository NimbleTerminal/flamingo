package ui

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"flamingo/internal/profile"
	"flamingo/internal/view"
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
	m.thread = m.order[row]
	m.boxes = profile.Boxes(m.p, m.runs[m.thread])
	m.savedTop, m.top = m.top, 0
	m.screen = flameScreen
	m.respan()
}

// back returns from a flame chart to the overview, on the window the flame
// chart has, at the rows the overview was at.
func (m *Model) back() {
	if m.screen != flameScreen {
		// Esc on the overview clears a search.
		if m.match != nil {
			m.apply("")
		}
		return
	}
	m.screen, m.top = overviewScreen, m.savedTop
	m.respan()
}

// respan makes the spans of the screen there is, for the scene to take with
// its next picture.
func (m *Model) respan() {
	if m.screen == flameScreen {
		m.spans = FlameSpans(m.boxes, m.grouping, m.match, m.paint)
	} else {
		m.spans = OverviewSpans(m.bars, m.order, m.paint)
	}
	m.gen++
	m.request++
}

// rowUnderMouse is the row of the overview that Enter opens: the one the
// mouse is over, or the top one if it is over none.
func (m *Model) rowUnderMouse() int {
	if _, cellY, ok := m.under(); ok && m.on.screen == overviewScreen && m.on.top+cellY < len(m.order) {
		return m.on.top + cellY
	}
	return m.top
}

// flameLabels is the depth beside every fifth row of the picture, from the
// row top.
func (m *Model) flameLabels(top int) []string {
	labels := make([]string, m.geometry.Cells.Y)
	for r := range labels {
		if depth := top + r; depth%5 == 0 && depth < profile.Deepest(m.boxes) {
			labels[r] = strconv.Itoa(depth)
		}
	}
	return labels
}

// describeFlame says what box is at a depth in the time [x0, x1), which one
// cell of the picture shows: the first there.
func (m *Model) describeFlame(depth int, x0, x1 uint64) string {
	b, ok := boxIn(m.boxes, int32(depth), x0, x1)
	if !ok {
		return ""
	}
	f := m.p.Funcs[b.Func]
	where := f.File
	if f.File != "" && f.Line > 0 {
		where += ":" + strconv.Itoa(f.Line)
	}
	if where != "" {
		where += "  "
	}
	return fmt.Sprintf("%s  %s%s  depth %d", f.Name, where, view.Clock(b.End-b.Start), b.Depth)
}

// boxIn returns the first box at depth that covers any of [x0, x1).
func boxIn(boxes []profile.Box, depth int32, x0, x1 uint64) (profile.Box, bool) {
	if b, ok := profile.BoxAt(boxes, depth, x0); ok {
		return b, true
	}
	i := firstBox(boxes, depth, x0)
	if i < len(boxes) && boxes[i].Depth == depth && boxes[i].Start < x1 {
		return boxes[i], true
	}
	return profile.Box{}, false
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
	if on == nil || on.screen != flameScreen || m.screen != flameScreen || on.thread != m.thread {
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
	labels := view.Labels(rects, v, cells, on.pixels, minLabel)
	texts := make([]view.Text, len(labels))
	for i, l := range labels {
		b := m.boxes[l.ID]
		group, dimmed := m.grouping.Of[b.Func], !m.match.Func(b.Func)
		texts[i] = view.Text{Label: l, S: ShortName(m.p.Funcs[b.Func].Name), Fg: m.paint.Fg(group, dimmed), Bg: m.paint.Bg(group, dimmed)}
	}
	return texts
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
