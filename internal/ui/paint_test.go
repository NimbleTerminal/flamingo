// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

package ui

import (
	"image/color"
	"math"
	"os"
	"reflect"
	"testing"

	"nimbleterminal.dev/flamingo/internal/ffprofile"
	"nimbleterminal.dev/flamingo/internal/profile"
	"nimbleterminal.dev/ntspanmap"
)

const ms = uint64(1_000_000)

// fine is a view of the small profile's 41 ms and rows rows in columns of a
// microsecond: every bar and box of it starts and ends on a column's edge,
// so its spans are the bars and boxes themselves.
func fine(rows int) ntspanmap.View {
	return ntspanmap.View{X0: 0, CellWidth: 1000, W: 41_000, Y0: -int64(rows - 1), RowHeight: 1, H: rows}
}

// loaded is a profile with what the pictures are made from.
type loaded struct {
	p    *profile.Profile
	runs [][]profile.Run
	g    *profile.Grouping
}

func load(t *testing.T, name string) loaded {
	t.Helper()
	f, err := os.Open("../../testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	p, err := ffprofile.Read(f)
	if err != nil {
		t.Fatal(err)
	}
	l := loaded{p: p, runs: make([][]profile.Run, len(p.Threads))}
	for i, th := range p.Threads {
		l.runs[i] = profile.Cover(th.Entries, p.Interval)
	}
	l.g = profile.NewGrouping(p, l.runs, MaxColoured)
	return l
}

// luminance is the relative luminance of an sRGB colour (WCAG).
func luminance(c color.Color) float64 {
	r, g, b, _ := c.RGBA()
	lin := func(v uint32) float64 {
		s := float64(v) / 0xffff
		if s <= 0.04045 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(r) + 0.7152*lin(g) + 0.0722*lin(b)
}

func contrast(a, b color.Color) float64 {
	la, lb := luminance(a), luminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

func TestPaintLayersAndTwins(t *testing.T) {
	p := NewPaint(14)
	if len(p.Layers) != 28 || len(p.Colors) != 28 {
		t.Fatalf("%d layers and %d colours, want 28 of each", len(p.Layers), len(p.Colors))
	}
	if p.Layers[3].Group != 3 || p.Layers[14+3].Group != 17 {
		t.Errorf("layer 3 is group %d and its twin group %d, want 3 and 17", p.Layers[3].Group, p.Layers[17].Group)
	}
	if p.Layer(3, false) != 3 || p.Layer(3, true) != 17 {
		t.Errorf("group 3 is on layers %d and, dimmed, %d; want 3 and 17", p.Layer(3, false), p.Layer(3, true))
	}
	for a := range 14 {
		for b := range a {
			if p.Colors[a] == p.Colors[b] {
				t.Errorf("groups %d and %d have one colour, %v", b, a, p.Colors[a])
			}
		}
		// A twin is its group's colour, most of the way to the background.
		full, dim := p.Colors[a], p.Colors[14+a]
		if luminance(color.RGBA{dim[0], dim[1], dim[2], 255}) >= luminance(color.RGBA{full[0], full[1], full[2], 255})/2 {
			t.Errorf("group %d: the dimmed colour %v is not much darker than %v", a, dim, full)
		}
	}
	for g := range profile.GroupID(14) {
		for _, dimmed := range []bool{false, true} {
			if c := contrast(p.Fg(g, dimmed), p.Bg(g, dimmed)); c < 4.5 {
				t.Errorf("group %d dimmed %v: text contrast %.2f, want at least 4.5", g, dimmed, c)
			}
			bg := p.Colors[p.Layer(g, dimmed)]
			if p.Bg(g, dimmed) != (color.RGBA{bg[0], bg[1], bg[2], 255}) {
				t.Errorf("group %d dimmed %v: the text's background is not the box's colour", g, dimmed)
			}
		}
	}
	// A dimmed name is quieter than a lit one.
	if luminance(p.Fg(2, true)) >= luminance(color.White) {
		t.Errorf("the text of a dimmed box is as bright as white")
	}
}

func TestPaintStyleHidesWaitingAndItsTwin(t *testing.T) {
	p := NewPaint(14)
	st := p.Style(true)
	if st.Mode != ntspanmap.ModeOverlay || len(st.Colors) != 28 {
		t.Fatalf("style %+v, want overlay with 28 colours", st)
	}
	for layer, visible := range st.Visible {
		if want := layer != 0 && layer != 14; visible != want {
			t.Errorf("with waiting hidden, layer %d visible %v, want %v", layer, visible, want)
		}
	}
	if len(st.Visible) != 28 {
		t.Errorf("%d visibilities, want 28", len(st.Visible))
	}
	for layer, visible := range p.Style(false).Visible {
		if !visible {
			t.Errorf("with waiting shown, layer %d is hidden", layer)
		}
	}
}

// More groups than the palette has colours still paint: the colours repeat.
func TestPaintOfManyGroups(t *testing.T) {
	p := NewPaint(40)
	if len(p.Layers) != 80 || len(p.Colors) != 80 || p.Layer(39, true) != 79 {
		t.Errorf("%d layers, %d colours, twin of 39 on %d", len(p.Layers), len(p.Colors), p.Layer(39, true))
	}
	if p := NewPaint(2); len(p.Layers) != 4 {
		t.Errorf("two groups have %d layers, want 4", len(p.Layers))
	}
}

func TestOverviewSpansFollowTheOrder(t *testing.T) {
	l := load(t, "small.json")
	paint := NewPaint(len(l.g.Names))
	G := uint16(len(l.g.Names))
	bars := make([][]profile.Bar, len(l.runs))
	m := profile.NewMatch(l.p, "work")
	for i := range l.runs {
		bars[i] = profile.Bars(l.p, l.runs[i], l.g, m)
	}
	main := uint16(l.g.Of[l.p.Stacks[l.p.Threads[0].Entries[0].Stack].Func])
	got := OverviewSpans(bars, []int{1, 0}, l.g.Waiting, paint, fine(2), false)
	want := []ntspanmap.Span{
		// Thread 1 on row 0: it waits, and under the search is dimmed.
		{Start: 2 * ms, End: 8 * ms, Y: 0, Size: 1, Layer: G + 0},
		{Start: 40 * ms, End: 41 * ms, Y: 0, Size: 1, Layer: G + 0},
		// Thread 0 on row 1: lit where work is on the stack.
		{Start: 0, End: 2 * ms, Y: -1, Size: 1, Layer: main},
		{Start: 2 * ms, End: 3 * ms, Y: -1, Size: 1, Layer: G + main},
		{Start: 3 * ms, End: 5 * ms, Y: -1, Size: 1, Layer: main},
	}
	if len(got) != len(want) {
		t.Fatalf("%d spans %+v, want %d", len(got), got, len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("span %d is %+v, want %+v", i, got[i], want[i])
		}
	}
	// A thread that is not in the order is not drawn.
	if got := OverviewSpans(bars, []int{0}, l.g.Waiting, paint, fine(2), false); len(got) != 3 || got[0].Y != 0 {
		t.Errorf("with thread 0 alone: %+v", got)
	}
	// Only the rows of the view are made, and only its time.
	second := ntspanmap.View{X0: 4 * ms, CellWidth: 1000, W: 3000, Y0: -1, RowHeight: 1, H: 1}
	if got, want := OverviewSpans(bars, []int{1, 0}, l.g.Waiting, paint, second, false), []ntspanmap.Span{{Start: 4 * ms, End: 5 * ms, Y: -1, Size: 1, Layer: main}}; !reflect.DeepEqual(got, want) {
		t.Errorf("row 1 from 4 ms to 7 ms: %+v, want %+v", got, want)
	}
	// With waiting hidden its bars are not made.
	for _, s := range OverviewSpans(bars, []int{1, 0}, l.g.Waiting, paint, fine(2), true) {
		if s.Y == 0 {
			t.Errorf("with waiting hidden the waiting thread has the span %+v", s)
		}
	}
}

func TestFlameSpansDimWhatDoesNotMatch(t *testing.T) {
	l := load(t, "small.json")
	paint := NewPaint(len(l.g.Names))
	G := uint16(len(l.g.Names))
	boxes := profile.Boxes(l.p, l.runs[0])
	main := uint16(l.g.Of[boxes[0].Func])
	got := FlameSpans(boxes, l.g, profile.NewMatch(l.p, "work").Func, paint, fine(2))
	want := []ntspanmap.Span{
		{Start: 0, End: 5 * ms, Y: 0, Size: 1, Layer: G + main}, // main.main does not match
		{Start: 0, End: 2 * ms, Y: -1, Size: 1, Layer: main},
		{Start: 3 * ms, End: 5 * ms, Y: -1, Size: 1, Layer: main},
	}
	if len(got) != len(want) {
		t.Fatalf("%d spans %+v, want %d", len(got), got, len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("span %d is %+v, want %+v", i, got[i], want[i])
		}
	}
	for _, s := range FlameSpans(boxes, l.g, (*profile.Match)(nil).Func, paint, fine(2)) {
		if s.Layer >= G {
			t.Errorf("with no search the span %+v is on a twin layer", s)
		}
	}
	// Only the depths of the view are made.
	deeper := fine(1)
	deeper.Y0 = -1
	if got := FlameSpans(boxes, l.g, (*profile.Match)(nil).Func, paint, deeper); len(got) != 2 || got[0].Y != -1 {
		t.Errorf("depth 1 alone: %+v, want the two boxes of main.work", got)
	}
}
