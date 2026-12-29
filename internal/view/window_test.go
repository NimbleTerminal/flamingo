// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT
//
// Adapted from the example viewer of ntspanmap (nimbleterminal.dev/ntspanmap,
// MIT, the same owner).

package view

import (
	"image"
	"math"
	"math/rand/v2"
	"testing"

	"nimbleterminal.dev/ntspanmap"
	"nimbleterminal.dev/ntspanmap/colorref"
)

// A profile from 1 s to 9 s.
func testWhole() Window { return Whole(1e9, 9e9) }

func TestWholeShowsAllOfIt(t *testing.T) {
	w := testWhole()
	if w.X0 != 1e9 || w.Span != 8e9 || w.FileX0 != 1e9 || w.FileX1 != 9e9 {
		t.Fatalf("Whole = %+v, want x 1e9 for 8e9", w)
	}
}

func TestZoomInHalvesTheWindowAboutItsMiddle(t *testing.T) {
	w := testWhole().Zoom(true)
	if w.Span != 4e9 || w.X0 != 3e9 {
		t.Fatalf("zoomed in: from %d for %d, want from 3e9 for 4e9", w.X0, w.Span)
	}
}

func TestZoomOutStopsAtTheWhole(t *testing.T) {
	whole := testWhole()
	if w := whole.Zoom(true).Zoom(false).Zoom(false); w != whole {
		t.Fatalf("in, out, out = %+v, want the whole %+v", w, whole)
	}
}

// Zooming in goes on down to one unit of x: there is nothing between two
// positions to show.
func TestZoomInGoesDownToOneUnitOfX(t *testing.T) {
	w := testWhole()
	for range 100 {
		w = w.Zoom(true)
	}
	if w.Span != 1 {
		t.Fatalf("span %d after zooming in 100 times, want 1", w.Span)
	}
	if w.X0 < w.FileX0 || w.X0+w.Span > w.FileX1 {
		t.Fatalf("the window [%d, %d) left the file [%d, %d)", w.X0, w.X0+w.Span, w.FileX0, w.FileX1)
	}
}

func TestPanMovesAQuarterWindowAndStopsAtTheEnds(t *testing.T) {
	w := testWhole().Zoom(true) // 3e9 for 4e9, of 1e9 to 9e9
	if got := w.Pan(1); got.X0 != 4e9 {
		t.Fatalf("pan right: from %d, want 4e9", got.X0)
	}
	right := w
	for range 10 {
		right = right.Pan(1)
	}
	if right.X0+right.Span != 9e9 {
		t.Fatalf("panned right 10 times: ends at %d, want the end 9e9", right.X0+right.Span)
	}
	left := w
	for range 10 {
		left = left.Pan(-1)
	}
	if left.X0 != 1e9 {
		t.Fatalf("panned left 10 times: starts at %d, want the start 1e9", left.X0)
	}
}

// X is unsigned 64-bit: a window in the top half of that range pans and
// zooms like any other.
func TestPanAndZoomWorkOnXAbove2To63(t *testing.T) {
	const base = uint64(1) << 63
	w := Whole(base+1e9, base+9e9).Zoom(true)
	if w.X0 != base+3e9 || w.Span != 4e9 {
		t.Fatalf("zoomed in: from 2^63+%d for %d, want 2^63+3e9 for 4e9", w.X0-base, w.Span)
	}
	if got := w.Pan(1); got.X0 != base+4e9 {
		t.Fatalf("pan right: from 2^63+%d, want 2^63+4e9", got.X0-base)
	}
	for range 10 {
		w = w.Pan(-1)
	}
	if w.X0 != base+1e9 {
		t.Fatalf("panned left 10 times: from 2^63+%d, want the start 2^63+1e9", w.X0-base)
	}
}

func TestZoomOutOfALongWindowDoesNotWrap(t *testing.T) {
	whole := Whole(0, math.MaxUint64-1)
	w := whole.Zoom(true)
	if w.Span != whole.Span/2 {
		t.Fatalf("zoomed in to %d, want half of %d", w.Span, whole.Span)
	}
	if got := w.Zoom(false); got != whole {
		t.Fatalf("zoomed back out to %+v, want the whole %+v", got, whole)
	}
}

// The whole test window over y 0 to 19 in 80 × 10 terminal cells: a cell is
// 100 ms wide and two y values tall, with y upward.
func TestCellRectIsTheXAndYATerminalCellCovers(t *testing.T) {
	w := testWhole()
	v, err := ntspanmap.Fit(w.X0, w.X0+w.Span, 0, 19, 800, 200)
	if err != nil {
		t.Fatal(err)
	}
	t0, t1, y0, y1 := CellRect(v, 0, 9, image.Pt(80, 10), image.Pt(800, 200))
	if t0 != 1e9 || t1 != 1e9+100e6 || y0 != 0 || y1 != 1 {
		t.Fatalf("bottom left cell = x %d to %d, y %d to %d; want 1e9 to 1.1e9 and y 0 to 1", t0, t1, y0, y1)
	}
	t0, t1, y0, y1 = CellRect(v, 79, 0, image.Pt(80, 10), image.Pt(800, 200))
	if t0 != 9e9-100e6 || t1 != 9e9 || y0 != 18 || y1 != 19 {
		t.Fatalf("top right cell = x %d to %d, y %d to %d; want 8.9e9 to 9e9 and y 18 to 19", t0, t1, y0, y1)
	}
}

// What is under a terminal cell is what the picture shows in it: the grid
// cells the renderer draws into the cell's pixels, whole. With 33 columns in
// 100 pixels across 10 terminal cells, the fourth terminal cell is pixels 30
// to 39, which the renderer fills from columns 9 to 12.
func TestCellRectIsTheColumnsTheRendererDrawsInTheCell(t *testing.T) {
	v := ntspanmap.View{X0: 0, CellWidth: 1, W: 33, Y0: 0, RowHeight: 1, H: 1}
	x0, x1, _, _ := CellRect(v, 3, 0, image.Pt(10, 1), image.Pt(100, 10))
	if x0 != 9 || x1 != 13 {
		t.Fatalf("the fourth cell covers x [%d, %d), want [9, 13): columns 9 to 12", x0, x1)
	}
}

// For any view, picture and terminal size: the rectangle of a terminal cell
// holds every grid cell that the renderer's mapping (colorref.Cell) draws
// into a pixel of the terminal cell, and no other.
func TestCellRectHoldsExactlyTheGridCellsDrawnInTheTerminalCell(t *testing.T) {
	rng := rand.New(rand.NewPCG(31, 37))
	for range 3000 {
		v := ntspanmap.View{
			X0: rng.Uint64N(1000), CellWidth: 1 + rng.Uint64N(9), W: 1 + rng.IntN(60),
			Y0: rng.Int64N(200) - 100, RowHeight: 1 + rng.Int64N(5), H: 1 + rng.IntN(30),
		}
		cells := image.Pt(1+rng.IntN(40), 1+rng.IntN(20))
		// A picture has at least a pixel for each terminal cell.
		pixels := image.Pt(cells.X*(1+rng.IntN(4))+rng.IntN(cells.X), cells.Y*(1+rng.IntN(4))+rng.IntN(cells.Y))
		whole := image.Rectangle{Max: pixels}
		cx, cy := rng.IntN(cells.X), rng.IntN(cells.Y)

		minCol, maxCol, minRow, maxRow := v.W, -1, v.H, -1
		for py := 0; py < pixels.Y; py++ {
			if (py+1)*cells.Y <= cy*pixels.Y || py*cells.Y >= (cy+1)*pixels.Y {
				continue
			}
			for px := 0; px < pixels.X; px++ {
				if (px+1)*cells.X <= cx*pixels.X || px*cells.X >= (cx+1)*pixels.X {
					continue
				}
				col, row := colorref.Cell(px, py, whole, v.W, v.H)
				minCol, maxCol = min(minCol, col), max(maxCol, col)
				minRow, maxRow = min(minRow, row), max(maxRow, row)
			}
		}
		x0, x1, y0, y1 := CellRect(v, cx, cy, cells, pixels)
		wantX0, wantX1 := v.X0+uint64(minCol)*v.CellWidth, v.X0+uint64(maxCol+1)*v.CellWidth
		wantY0, wantY1 := v.Y0+int64(minRow)*v.RowHeight, v.Y0+int64(maxRow+1)*v.RowHeight-1
		if x0 != wantX0 || x1 != wantX1 || y0 != wantY0 || y1 != wantY1 {
			t.Fatalf("view %+v, %v pixels in %v cells, cell (%d, %d): x [%d, %d) y %d to %d, want x [%d, %d) y %d to %d",
				v, pixels, cells, cx, cy, x0, x1, y0, y1, wantX0, wantX1, wantY0, wantY1)
		}
	}
}

// ZoomBy zooms by a part of a doubling, about the middle, in whole units of
// x: in always shows less while there is more than one unit, out always
// shows more until it is the whole, and neither leaves it.
func TestZoomByAPartOfADoubling(t *testing.T) {
	whole := testWhole() // 8e9 units from 1e9
	half := whole.ZoomBy(true, 1)
	if half != whole.Zoom(true) {
		t.Fatalf("ZoomBy(in, 1) = %+v, want what Zoom(in) gives, %+v", half, whole.Zoom(true))
	}
	third := whole.ZoomBy(true, 1.0/3)
	if got := float64(third.Span) / float64(whole.Span); math.Abs(got-math.Exp2(-1.0/3)) > 1e-6 {
		t.Fatalf("a third of a doubling in shows %.6f of the whole, want %.6f", got, math.Exp2(-1.0/3))
	}
	if mid, was := third.X0+third.Span/2, whole.X0+whole.Span/2; mid < was-1 || mid > was+1 {
		t.Fatalf("ZoomBy moved the middle from %d to %d", was, mid)
	}
	if out := third.ZoomBy(false, 1.0/3); out.Span < whole.Span-8 || out.Span > whole.Span {
		t.Fatalf("a third in and a third out shows %d of %d", out.Span, whole.Span)
	}
	w := whole
	for range 20_000 {
		next := w.ZoomBy(true, 1e-9)
		if next.Span >= w.Span && w.Span > 1 {
			t.Fatalf("zooming in a little from %d showed %d", w.Span, next.Span)
		}
		w = next
		if w.X0 < w.FileX0 || w.X0+w.Span > w.FileX1 {
			t.Fatalf("the window [%d, %d) left the file", w.X0, w.X0+w.Span)
		}
	}
	w = Window{X0: 5e9, Span: 1, FileX0: 1e9, FileX1: 9e9}
	for range 200 {
		next := w.ZoomBy(false, 0.25)
		if next.Span <= w.Span && w.Span < whole.Span {
			t.Fatalf("zooming out from %d showed %d", w.Span, next.Span)
		}
		w = next
	}
	if w != whole {
		t.Fatalf("zoomed all the way out to %+v, want the whole %+v", w, whole)
	}
	if got := whole.ZoomBy(false, 3); got != whole {
		t.Fatalf("zooming out of the whole gave %+v", got)
	}
	if got := whole.ZoomBy(true, 0); got != whole {
		t.Fatalf("zooming by nothing gave %+v", got)
	}
}

// Dragged moves a window by a share of its own width, the cells the pointer
// moved of the cells the picture is wide: right is earlier, left is later,
// and the ends hold it. It is exact at any x.
func TestDraggedMovesTheWindowByAShareOfItself(t *testing.T) {
	w := Window{X0: 4_000, Span: 1_000, FileX0: 0, FileX1: 10_000}
	for _, tc := range []struct {
		cells, cols int
		want        uint64
	}{
		{0, 100, 4_000},
		{10, 100, 3_900},  // a tenth to the right: a tenth earlier
		{-10, 100, 4_100}, // and to the left: later
		{1, 3, 3_667},     // a third of 1000 is 333 and a third, rounded down
		{-1, 3, 4_333},
		{500, 100, 0},      // five widths: the start
		{-900, 100, 9_000}, // nine widths: the end
	} {
		if got := w.Dragged(tc.cells, tc.cols); got.X0 != tc.want || got.Span != w.Span {
			t.Errorf("dragged %d of %d cells: from %d for %d, want from %d for %d", tc.cells, tc.cols, got.X0, got.Span, tc.want, w.Span)
		}
	}
	if got := w.Dragged(10, 0); got != w {
		t.Errorf("dragged across a picture of no cells: %+v", got)
	}
	const top = math.MaxUint64
	high := Window{X0: top - 3_000, Span: 1_000, FileX0: top - 10_000, FileX1: top}
	if got := high.Dragged(-250, 100); got.X0 != top-1_000 {
		t.Errorf("dragged left at the top of x: from top-%d, want top-1000", top-got.X0)
	}
	if got := high.Dragged(-1_000_000, 1); got.X0 != top-1_000 {
		t.Errorf("dragged a million widths left at the top of x: from top-%d, want top-1000", top-got.X0)
	}
	if got := high.Dragged(40, 100); got.X0 != top-3_400 {
		t.Errorf("dragged right at the top of x: from top-%d, want top-3400", top-got.X0)
	}
}

// Reveal moves a window, its length kept, only when it shows none of a
// stretch: then the stretch is in its middle, or for a stretch longer than
// the window, starts where the window does.
func TestRevealMovesTheWindowOnlyWhenTheStretchIsOffScreen(t *testing.T) {
	w := testWhole().Zoom(true).Zoom(true) // 4e9 for 2e9, of 1e9 to 9e9
	if w.X0 != 4e9 || w.Span != 2e9 {
		t.Fatalf("the window is %+v", w)
	}
	for _, tc := range []struct {
		name   string
		x0, x1 uint64
		want   uint64 // the window's start
	}{
		{"inside", 45e8, 46e8, 4e9},
		{"over the left edge", 3e9, 41e8, 4e9},
		{"over the right edge", 59e8, 8e9, 4e9},
		{"around the window", 2e9, 8e9, 4e9},
		{"later, and short", 7e9, 72e8, 61e8}, // its middle, 7.1e9, in the window's
		{"earlier, and short", 2e9, 22e8, 11e8},
		{"later, and long", 6e9, 9e9, 6e9},
		{"earlier, and long", 1e9, 4e9, 1e9},
		{"ending where the window starts", 3e9, 4e9, 25e8},
		{"at the profile's start", 1e9, 1e9 + 2, 1e9},
		{"at the profile's end", 9e9 - 2, 9e9, 7e9},
		{"nothing, taken as its start", 8e9, 8e9, 7e9},
	} {
		got := w.Reveal(tc.x0, tc.x1)
		if got.X0 != tc.want || got.Span != w.Span || got.FileX0 != w.FileX0 || got.FileX1 != w.FileX1 {
			t.Errorf("%s: Reveal(%d, %d) = %+v, want it to start at %d with the same length", tc.name, tc.x0, tc.x1, got, tc.want)
		}
	}
}

// Col is the terminal cell that shows an x, the one CellRect gives that x.
func TestColIsTheCellThatShowsAnX(t *testing.T) {
	for _, size := range []struct{ cells, pixels image.Point }{
		{image.Pt(80, 10), image.Pt(80, 20)},     // glyphs: a pixel to a cell
		{image.Pt(131, 36), image.Pt(1310, 720)}, // a picture
		{image.Pt(37, 5), image.Pt(301, 95)},     // pixels that do not divide
	} {
		w := Whole(1_000, 1_000_000)
		v, err := Rows(w, 0, size.cells, size.pixels)
		if err != nil {
			t.Fatal(err)
		}
		end := v.X0 + uint64(v.W)*v.CellWidth
		for _, x := range []uint64{v.X0, v.X0 + 1, v.X0 + v.CellWidth, 500_000, end - 1} {
			col, ok := Col(v, x, size.cells, size.pixels)
			if !ok {
				t.Errorf("%v: no cell shows x %d of the view [%d, %d)", size, x, v.X0, end)
				continue
			}
			if x0, x1, _, _ := CellRect(v, col, 0, size.cells, size.pixels); x < x0 || x >= x1 {
				t.Errorf("%v: Col(%d) = %d, which shows [%d, %d)", size, x, col, x0, x1)
			}
		}
		for _, x := range []uint64{0, v.X0 - 1, end, end + 5, math.MaxUint64} {
			if col, ok := Col(v, x, size.cells, size.pixels); ok {
				t.Errorf("%v: Col(%d) = %d for an x outside the view [%d, %d)", size, x, col, v.X0, end)
			}
		}
	}
}
