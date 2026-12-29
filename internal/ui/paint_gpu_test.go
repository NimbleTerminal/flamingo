// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

//go:build webgpu

package ui

import (
	"context"
	"image"
	"image/color"
	"testing"

	"nimbleterminal.dev/ntspanmap"

	"nimbleterminal.dev/flamingo/internal/profile"
	"nimbleterminal.dev/flamingo/internal/view"
)

// near reports whether a pixel is a colour, within 8 in each channel.
func near(got color.NRGBA, want [4]uint8) bool {
	d := func(a, b uint8) int { return max(int(a)-int(b), int(b)-int(a)) }
	return d(got.R, want[0]) <= 8 && d(got.G, want[1]) <= 8 && d(got.B, want[2]) <= 8
}

// The two pictures of the small profile, drawn by the engine: a group's
// colour where a bar or a box is, its dimmed colour where a search does not
// match, and the background where there is nothing.
func TestTheTwoPicturesOfSmall(t *testing.T) {
	l := load(t, "small.json")
	paint := NewPaint(len(l.g.Names))
	ctx := context.Background()
	cells, pixels := image.Pt(50, 2), image.Pt(400, 32)
	sc, err := view.NewScene(ctx, pixels)
	if err != nil {
		t.Fatalf("no scene: %v", err)
	}
	defer sc.Close()
	win := view.Whole(0, 41*ms)
	v, err := view.Rows(win, 0, cells, pixels)
	if err != nil {
		t.Fatal(err)
	}
	// The middle pixel of terminal row row at time x.
	at := func(img *image.NRGBA, row int, x uint64) color.NRGBA {
		t.Helper()
		col := (x - v.X0) / v.CellWidth
		px := (int(col)*pixels.X + pixels.X/2) / v.W
		return img.NRGBAAt(px, row*16+8)
	}
	background := [4]uint8{backgroundColor[0], backgroundColor[1], backgroundColor[2], 255}
	main := l.g.Of[l.p.Stacks[l.p.Threads[0].Entries[0].Stack].Func]

	// The overview, thread 0 on row 0 and thread 1 on row 1.
	bars := make([][]profile.Bar, len(l.runs))
	for i := range l.runs {
		bars[i] = profile.Bars(l.p, l.runs[i], l.g, nil)
	}
	draw := func(spans []ntspanmap.Span, st ntspanmap.Style) *image.NRGBA {
		t.Helper()
		if err := sc.SetSpans(spans, paint.Layers); err != nil {
			t.Fatal(err)
		}
		img, err := sc.Render(ctx, pixels, v, st)
		if err != nil {
			t.Fatal(err)
		}
		return img
	}
	img := draw(OverviewSpans(bars, []int{0, 1}, l.g.Waiting, paint, v, false), paint.Style(false))
	if got := at(img, 0, 2500_000); !near(got, paint.Colors[main]) {
		t.Errorf("overview, thread 0 at 2.5 ms: %v, want the colour of main %v", got, paint.Colors[main])
	}
	if got := at(img, 0, 20*ms); !near(got, background) {
		t.Errorf("overview, thread 0 at 20 ms: %v, want the background", got)
	}
	if got := at(img, 1, 5*ms); !near(got, paint.Colors[l.g.Waiting]) {
		t.Errorf("overview, thread 1 at 5 ms: %v, want the colour of waiting %v", got, paint.Colors[l.g.Waiting])
	}
	if got := at(img, 1, 20*ms); !near(got, background) {
		t.Errorf("overview, thread 1 at 20 ms: %v, want the background: it is a hole", got)
	}
	// With waiting hidden its bars are gone and the rest is as it was.
	img = draw(OverviewSpans(bars, []int{0, 1}, l.g.Waiting, paint, v, true), paint.Style(true))
	if got := at(img, 1, 5*ms); !near(got, background) {
		t.Errorf("overview with waiting hidden, thread 1 at 5 ms: %v, want the background", got)
	}
	if got := at(img, 0, 2500_000); !near(got, paint.Colors[main]) {
		t.Errorf("overview with waiting hidden, thread 0 at 2.5 ms: %v, want the colour of main", got)
	}

	// Thread 0's flame chart under the search "work".
	m := profile.NewMatch(l.p, "work")
	img = draw(FlameSpans(profile.Boxes(l.p, l.runs[0]), l.g, m.Func, paint, v), paint.Style(false))
	dim := paint.Colors[paint.Layer(main, true)]
	if got := at(img, 0, 2500_000); !near(got, dim) {
		t.Errorf("flame, depth 0 at 2.5 ms: %v, want main dimmed %v", got, dim)
	}
	if got := at(img, 1, 1*ms); !near(got, paint.Colors[main]) {
		t.Errorf("flame, depth 1 at 1 ms: %v, want main lit %v", got, paint.Colors[main])
	}
	if got := at(img, 1, 2500_000); !near(got, background) {
		t.Errorf("flame, depth 1 at 2.5 ms: %v, want the background", got)
	}
}

// Zoomed out, a column of the picture is longer than many bars. The engine
// adds the colours of the groups in a cell, so the bars as they are would
// draw such a column in a colour that is no group's; the spans made for the
// view draw it in one group's.
func TestAColumnOfSeveralGroupsIsDrawnInOnesColour(t *testing.T) {
	paint := NewPaint(14)
	ctx := context.Background()
	cells, pixels := image.Pt(10, 1), image.Pt(10, 2)
	sc, err := view.NewScene(ctx, pixels)
	if err != nil {
		t.Fatalf("no scene: %v", err)
	}
	defer sc.Close()
	// A thread that is in group 2 and group 3 by turns, a millisecond
	// each, for 100 ms: a column of the picture is 10 ms.
	var bars []profile.Bar
	var exact []ntspanmap.Span
	for i := range uint64(100) {
		g := profile.GroupID(2 + i%2)
		bars = append(bars, profile.Bar{Start: i * ms, End: (i + 1) * ms, Group: g, Matched: true})
		exact = append(exact, ntspanmap.Span{Start: i * ms, End: (i + 1) * ms, Y: 0, Size: 1, Layer: paint.Layer(g, false)})
	}
	v, err := view.Rows(view.Whole(0, 100*ms), 0, cells, pixels)
	if err != nil {
		t.Fatal(err)
	}
	draw := func(spans []ntspanmap.Span) color.NRGBA {
		t.Helper()
		if err := sc.SetSpans(spans, paint.Layers); err != nil {
			t.Fatal(err)
		}
		img, err := sc.Render(ctx, pixels, v, paint.Style(false))
		if err != nil {
			t.Fatal(err)
		}
		return img.NRGBAAt(5, 1)
	}
	// What the fix is for: the bars as they are make a colour of neither.
	if got := draw(exact); near(got, paint.Colors[2]) || near(got, paint.Colors[3]) {
		t.Fatalf("the bars as they are drew %v, one group's colour: the engine no longer adds colours, and this test should be thought about again", got)
	}
	got := draw(OverviewSpans([][]profile.Bar{bars}, []int{0}, 0, paint, v, false))
	if !near(got, paint.Colors[2]) {
		t.Errorf("the spans made for the view drew %v, want the colour of the group with the most time, and of equals the first, %v", got, paint.Colors[2])
	}
}
