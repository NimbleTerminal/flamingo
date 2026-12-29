// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT
//
// FuzzWindow is adapted from the example viewer of ntspanmap
// (nimbleterminal.dev/ntspanmap, MIT, the same owner).

package view

import (
	"errors"
	"image"
	"math"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"nimbleterminal.dev/ntspanmap"
)

// fuzzOctaves is how far a zoom step of a fuzz target goes: from nothing to
// three doublings in 64ths, and then the numbers a wheel never sends, each
// of which ZoomBy must still take.
func fuzzOctaves(n uint8) float64 {
	if n < 200 {
		return float64(n) / 64
	}
	return []float64{1e-300, 1e-12, 31.5, 64, 1000, math.Inf(1), math.Inf(-1), math.NaN(), -1}[int(n-200)%9]
}

// fuzzStretch is a stretch of a profile for a fuzz target to reveal: it
// starts by/255 of the way through, and is from nothing to longer than any
// window.
func fuzzStretch(fileX0, fileLen uint64, by uint8) (x0, x1 uint64) {
	x0 = fileX0 + (fileLen-1)/255*uint64(by)
	length := []uint64{0, 1, fileLen / 16, fileLen}[by%4]
	if x1 = x0 + length; x1 < x0 {
		x1 = math.MaxUint64
	}
	return x0, x1
}

// FuzzWindow moves a window about a profile with any run of the program's
// zooms, pans, drags and reveals, for a profile anywhere on the x axis and of any
// length. After every step the window is at least one unit of x and inside
// the profile; a zoom in shows less and a zoom out more, while there is less
// or more to show; a pan or a drag keeps the length and goes the way it was
// asked. Then the view of the window with a row for each terminal row is one
// the engine takes, holds the window and has those rows, or the terminal is
// too small, or the error wraps ErrBadView; and each terminal row of it
// shows one y value.
//
// A step is two bytes of ops: what to do, and by how much.
func FuzzWindow(f *testing.F) {
	steps := []byte{7, 255, 0, 0, 0, 0, 7, 0, 7, 129, 7, 3, 4, 1, 4, 1, 1, 0, 2, 21, 2, 64, 3, 21, 5, 10, 5, 246, 4, 255, 6, 0, 6, 1, 2, 205, 3, 205, 2, 207, 3, 200, 2, 0,
		1, 0, 0, 0, 2, 200, 2, 201, 3, 201, 3, 200, 2, 1, 3, 1, 5, 1, 5, 255, 4, 1, 4, 0}
	f.Add(uint64(0), uint64(2_024_000_000), int64(0), uint8(131), uint8(36), uint8(10), uint8(19), steps)
	f.Add(uint64(0), uint64(math.MaxUint64), int64(math.MinInt64+400), uint8(200), uint8(60), uint8(1), uint8(2), steps)
	f.Add(uint64(math.MaxUint64-10), uint64(10), int64(-716), uint8(99), uint8(39), uint8(8), uint8(16), steps)
	f.Add(uint64(1<<63), uint64(1), int64(math.MaxInt64), uint8(8), uint8(1), uint8(1), uint8(1), steps)
	f.Add(uint64(0), uint64(7), int64(0), uint8(7), uint8(0), uint8(3), uint8(5), steps)
	f.Fuzz(func(t *testing.T, fileX0, fileLen uint64, topY int64, cellsX, cellsY, cellW, cellH uint8, ops []byte) {
		fileX1 := fileX0 + fileLen
		if fileLen == 0 || fileX1 < fileX0 {
			t.Skip() // no profile has these bounds
		}
		w := Whole(fileX0, fileX1)
		cols := 1 + int(cellsX)
		for i := 0; i+1 < len(ops) && i < 256; i += 2 {
			was, by := w, ops[i+1]
			var did string
			switch ops[i] % 8 {
			case 0:
				did, w = "zoom in", w.Zoom(true)
			case 1:
				did, w = "zoom out", w.Zoom(false)
			case 2:
				did, w = "zoom in by", w.ZoomBy(true, fuzzOctaves(by))
			case 3:
				did, w = "zoom out by", w.ZoomBy(false, fuzzOctaves(by))
			case 4:
				did, w = "pan", w.Pan(int(int8(by)))
			case 5:
				did, w = "drag", w.Dragged(int(int8(by)), cols)
			case 6:
				did, w = "drag far", w.Dragged([]int{math.MinInt, math.MaxInt, -1 << 40, 1 << 40}[by%4], cols)
			case 7:
				x0, x1 := fuzzStretch(fileX0, fileLen, by)
				did, w = "reveal", w.Reveal(x0, x1)
			}
			fail := func(why string) {
				t.Helper()
				t.Fatalf("step %d, %s (%d), took %+v to %+v: %s", i/2, did, by, was, w, why)
			}
			if w.FileX0 != fileX0 || w.FileX1 != fileX1 {
				fail("the profile's extent changed")
			}
			if w.Span < 1 || w.Span > fileLen || w.X0 < fileX0 || w.X0-fileX0 > fileLen-w.Span {
				fail("the window is not a part of the profile")
			}
			moved, zoomed := by != 0, fuzzOctaves(by) > 0
			switch ops[i] % 8 {
			case 0:
				if w.Span != max(was.Span/2, 1) {
					fail("want half the length, or one unit")
				}
			case 1:
				if w.Span != fileLen && w.Span != 2*was.Span {
					fail("want twice the length, or the whole profile")
				}
			case 2:
				if zoomed && was.Span > 1 && w.Span >= was.Span || !zoomed && w != was {
					fail("want less, for a step of more than nothing, and no change for any other")
				}
			case 3:
				if zoomed && was.Span < fileLen && w.Span <= was.Span || !zoomed && w != was {
					fail("want more, for a step of more than nothing, and no change for any other")
				}
			case 4:
				// A pan of 0 is one to the left, as the keys never send.
				if right := int8(by) > 0; w.Span != was.Span || right && w.X0 < was.X0 || !right && w.X0 > was.X0 {
					fail("want the same length, the way it was asked")
				}
				if right := int8(by) > 0; right && w.X0 == was.X0 && w.X0-fileX0 != fileLen-w.Span || !right && w.X0 == was.X0 && w.X0 != fileX0 {
					fail("want a move, short of the profile's end")
				}
			case 5, 6:
				later := ops[i]%8 == 5 && int8(by) < 0 || ops[i]%8 == 6 && by%2 == 0
				switch {
				case ops[i]%8 == 5 && !moved:
					if w != was {
						fail("want no change for a drag of no cells")
					}
				case w.Span != was.Span || later && w.X0 < was.X0 || !later && w.X0 > was.X0:
					fail("want the same length, later for a drag to the left and earlier for one to the right")
				}
			case 7:
				x0, x1 := fuzzStretch(fileX0, fileLen, by)
				shows := func(w Window) bool { return x0 >= w.X0 && x0-w.X0 < w.Span || x0 < w.X0 && x1 > w.X0 }
				if w.Span != was.Span || !shows(w) || shows(was) && w != was {
					fail("want the same length, some of the stretch shown, and no move where some was")
				}
			}
		}

		// A picture of cells terminal cells, each a whole number of pixels.
		cells := image.Pt(int(cellsX), int(cellsY))
		pixels := Snap(cells, image.Pt(cells.X*(1+int(cellW)%24), cells.Y*(1+int(cellH)%40)+int(cellH)%7))
		if cells.Y > 0 && pixels.Y%cells.Y != 0 {
			t.Fatalf("Snap(%v) = %v, whose height is not a whole number of rows", cells, pixels)
		}
		v, err := Rows(w, topY, cells, pixels)
		if err != nil {
			small := cells.X < MinCols || cells.Y < 1
			if small != errors.Is(err, ErrTooSmall) || !small && !errors.Is(err, ntspanmap.ErrBadView) {
				t.Fatalf("rows of %+v from y %d in %v cells, %v pixels: %v", w, topY, cells, pixels, err)
			}
			return
		}
		if err := v.Validate(); err != nil {
			t.Fatalf("rows of %+v in %v cells is %+v: %v", w, cells, v, err)
		}
		viewX1 := v.X0 + uint64(v.W)*v.CellWidth
		if v.W > pixels.X || v.H != cells.Y || v.RowHeight != 1 || v.X0 > w.X0 || viewX1 < w.X0+w.Span || v.Y0+int64(v.H)-1 != topY {
			t.Fatalf("rows of %+v from y %d in %v cells, %v pixels is %+v: it does not hold the window in a row for each terminal row", w, topY, cells, pixels, v)
		}
		for _, cy := range []int{0, cells.Y / 2, cells.Y - 1} {
			cx := int(cellW) % cells.X
			x0, x1, y0, y1 := CellRect(v, cx, cy, cells, pixels)
			if x0 >= x1 || x0 < v.X0 || x1 > viewX1 || y0 != y1 || y0 != topY-int64(cy) {
				t.Fatalf("cell (%d, %d) of %v cells, %v pixels of %+v covers x [%d, %d) and y %d to %d, want the one y %d", cx, cy, cells, pixels, v, x0, x1, y0, y1, topY-int64(cy))
			}
		}
	})
}

// FuzzLabels lays names out over any boxes in any view of rows. A label is
// in the picture, on its box's row, at least as wide as was asked, of cells
// that show nothing but the box, and no cell beside it could have joined it.
// Labels come in the order of their boxes.
//
// A box is five bytes of data: where it starts, how long it is, in sixteenths
// of a terminal cell or so, and its row.
func FuzzLabels(f *testing.F) {
	f.Add(uint64(0), uint64(800), uint8(80), uint8(4), uint8(8), uint8(4), []byte{9, 0, 21, 0, 0, 40, 0, 2, 0, 1, 70, 0, 255, 255, 2})
	f.Add(uint64(1<<40), uint64(1_000_003), uint8(131), uint8(37), uint8(7), uint8(1), []byte{0, 0, 255, 255, 0, 3, 7, 1, 0, 36})
	f.Add(uint64(5), uint64(9), uint8(60), uint8(2), uint8(1), uint8(0), []byte{0, 0, 9, 0, 0, 2, 0, 1, 0, 1})
	f.Fuzz(func(t *testing.T, x0, span uint64, cellsX, cellsY, cellW, minWidth uint8, data []byte) {
		if span == 0 || x0+span < x0 {
			t.Skip()
		}
		cells := image.Pt(int(cellsX), int(cellsY))
		pixels := image.Pt(cells.X*(1+int(cellW)%16), cells.Y*2)
		v, err := Rows(Whole(x0, x0+span), 0, cells, pixels)
		if err != nil {
			t.Skip() // FuzzWindow's
		}
		unit := max(span/(16*uint64(cells.X)), 1)
		var rects []Rect
		for i := 0; i+4 < len(data) && len(rects) < 64; i += 5 {
			start := x0 + (uint64(data[i])|uint64(data[i+1])<<8)*unit
			length := (uint64(data[i+2]) | uint64(data[i+3])<<8) * unit
			if start < x0 || start+length < start {
				continue
			}
			rects = append(rects, Rect{X0: start, X1: start + length, Y: -int64(data[i+4] % 48), ID: len(rects)})
		}
		labels := Labels(rects, v, cells, pixels, int(minWidth))
		inside := func(r Rect, col, row int) bool {
			if col < 0 || col >= cells.X {
				return false
			}
			c0, c1, y, _ := CellRect(v, col, row, cells, pixels)
			return y == r.Y && c0 >= r.X0 && c1 <= r.X1
		}
		last := -1
		for _, l := range labels {
			if l.ID <= last || l.ID >= len(rects) {
				t.Fatalf("labels %+v are not in the order of their boxes", labels)
			}
			last = l.ID
			r := rects[l.ID]
			if l.Row < 0 || l.Row >= cells.Y || l.Col < 0 || l.Width < max(int(minWidth), 1) || l.Col+l.Width > cells.X {
				t.Fatalf("label %+v of box %+v is not %d cells or more within %v cells", l, r, minWidth, cells)
			}
			for col := l.Col; col < l.Col+l.Width; col++ {
				if !inside(r, col, l.Row) {
					t.Fatalf("label %+v of box %+v has cell %d, which shows more than the box", l, r, col)
				}
			}
			if inside(r, l.Col-1, l.Row) || inside(r, l.Col+l.Width, l.Row) {
				t.Fatalf("label %+v of box %+v leaves out a cell beside it that shows only the box", l, r)
			}
		}
		// A box with no label has no run of cells that wide.
		labelled := map[int]bool{}
		for _, l := range labels {
			labelled[l.ID] = true
		}
		for _, r := range rects {
			if labelled[r.ID] || r.Y > 0 || r.Y <= -int64(cells.Y) {
				continue
			}
			run := 0
			for col := range cells.X {
				if inside(r, col, int(-r.Y)) {
					run++
				}
			}
			if run >= max(int(minWidth), 1) {
				t.Fatalf("box %+v has %d cells to itself and no label (asked for %d)", r, run, minWidth)
			}
		}
	})
}

// FuzzFitted cuts any text to any width: what comes back is that many cells,
// one line, and starts with the padding, or with the selection's mark.
func FuzzFitted(f *testing.F) {
	for _, s := range []string{"main.work", "", "printer.(*printer).expr", "世界.函数", "a\nb", "tab\there", "\x1b[2Jclear", "e\u0301\u0301", "👩‍👩‍👧‍👦.family"} {
		f.Add(s, uint8(8))
		f.Add(s, uint8(1))
	}
	f.Fuzz(func(t *testing.T, s string, width uint8) {
		if width == 0 {
			t.Skip() // Compose draws no label of no cells
		}
		for _, lead := range []string{" ", SelectedMark} {
			got := fitted(s, int(width), lead)
			if w := ansi.StringWidthWc(got); w != int(width) {
				t.Fatalf("fitted(%q, %d, %q) = %q, which is %d cells", s, width, lead, got, w)
			}
			if !strings.HasPrefix(got, lead) || strings.ContainsAny(got, "\n\r\x1b") {
				t.Fatalf("fitted(%q, %d, %q) = %q, want one line that starts with the padding or the mark", s, width, lead, got)
			}
		}
	})
}
