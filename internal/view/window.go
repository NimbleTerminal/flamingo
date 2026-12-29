// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT
//
// Adapted from the example viewer of ntspanmap (nimbleterminal.dev/ntspanmap,
// MIT, the same owner).

// Package view is the part of the program that knows the picture: the window
// of time on screen, the GPU scene that draws it, and where text goes over it.
package view

import (
	"image"
	"math"
	"math/bits"
	"sort"

	"nimbleterminal.dev/ntspanmap"
	"nimbleterminal.dev/ntspanmap/colorref"
)

// Window is the stretch of time on screen: the x of [X0, X0+Span). It also
// remembers the profile's extent in x, which panning and zooming stay inside.
// Rows are scrolled separately (Rows), so it has no y.
//
// X is unsigned 64-bit, anywhere in its range, so nothing here casts an x to
// a signed number or takes a unit of x to be small.
type Window struct {
	X0, Span uint64

	FileX0, FileX1 uint64
}

// Whole returns the window that shows all of [x0, x1).
func Whole(x0, x1 uint64) Window {
	return Window{X0: x0, Span: x1 - x0, FileX0: x0, FileX1: x1}
}

// Zoom halves the x shown, down to one unit of it, or doubles it, up to the
// whole profile, about the window's middle.
func (w Window) Zoom(in bool) Window {
	whole := w.FileX1 - w.FileX0
	switch {
	case in:
		return w.showing(max(w.Span/2, 1))
	case w.Span > whole/2:
		return w.showing(whole)
	}
	return w.showing(w.Span * 2)
}

// ZoomBy zooms by a part of a doubling, about the window's middle: in by
// octaves shows 2^-octaves of what the window showed, and out as much more,
// in whole units of x, down to one and up to the whole profile. It is what a
// wheel or a trackpad zooms by, where a key zooms by a whole doubling. A
// step always moves a window that can move, however small the step is, and
// no step, octaves of 0 or less, moves nothing.
func (w Window) ZoomBy(in bool, octaves float64) Window {
	if !(octaves > 0) {
		return w
	}
	whole := w.FileX1 - w.FileX0
	// The share of the window that zooming in keeps, in 2⁻³² of it.
	const one = 1 << 32
	keep := uint64(math.Round(math.Exp2(-octaves) * one))
	if in {
		hi, lo := bits.Mul64(w.Span, keep)
		span, _ := bits.Div64(hi, lo, one) // keep <= one, so it is at most the span
		return w.showing(max(min(span, w.Span-1), 1))
	}
	span := whole
	if hi, lo := bits.Mul64(w.Span, one); keep > hi { // or the quotient is past any profile
		span, _ = bits.Div64(hi, lo, keep)
	}
	return w.showing(min(max(span, w.Span+1), whole))
}

// showing returns the window with span units of x, about the middle it had,
// or from the profile's start if that would be before it.
func (w Window) showing(span uint64) Window {
	mid := w.X0 + w.Span/2
	w.Span = span
	start := w.FileX0
	if half := w.Span / 2; mid-w.FileX0 > half {
		start = mid - half
	}
	return w.startingAt(start)
}

// Pan moves the window a quarter of its width, and at least one unit, right
// for a positive direction and left for a negative one.
func (w Window) Pan(direction int) Window {
	step := max(w.Span/4, 1)
	switch {
	case direction > 0 && w.FileX1-w.X0 > step:
		return w.startingAt(w.X0 + step)
	case direction > 0:
		return w.startingAt(w.FileX1)
	case w.X0-w.FileX0 > step:
		return w.startingAt(w.X0 - step)
	}
	return w.startingAt(w.FileX0)
}

// Dragged returns the window moved by cells of the cols cells its picture is
// wide, as a pointer that holds the picture moves it: to the right shows
// what is earlier, to the left what is later, by that share of the window's
// own width, and no further than the profile. It is exact at any x: the share
// is a 128-bit product, and nothing is added that could pass the end of x.
func (w Window) Dragged(cells, cols int) Window {
	if cols <= 0 || cells == 0 {
		return w
	}
	across := uint64(cells)
	if cells < 0 {
		across = uint64(-cells)
	}
	// span·across/cols, or more than any profile is long.
	shift := uint64(math.MaxUint64)
	if hi, lo := bits.Mul64(w.Span, across); hi < uint64(cols) {
		shift, _ = bits.Div64(hi, lo, uint64(cols))
	}
	if cells > 0 {
		return w.startingAt(w.X0 - min(shift, w.X0-w.FileX0))
	}
	return w.startingAt(w.X0 + min(shift, w.FileX1-w.Span-w.X0))
}

// Reveal returns the window moved, its length kept, so that it shows some of
// [x0, x1): the window as it is where it shows some already, and otherwise
// with the stretch in its middle, or, for a stretch at least as long as the
// window, starting where the stretch does. A stretch of nothing is taken as
// its start.
func (w Window) Reveal(x0, x1 uint64) Window {
	if x1 <= x0 {
		x1 = x0 + 1
		if x1 < x0 {
			x1 = math.MaxUint64
		}
	}
	if x0 < w.X0+w.Span && x1 > w.X0 {
		return w
	}
	if x1-x0 >= w.Span {
		return w.startingAt(x0)
	}
	mid := x0 + (x1-x0)/2
	if half := w.Span / 2; mid > w.FileX0 && mid-w.FileX0 > half {
		return w.startingAt(mid - half)
	}
	return w.startingAt(w.FileX0)
}

// startingAt moves the window to start at x0, or as near as the profile allows.
// The window is never longer than the profile, so the latest start is no
// earlier than the profile's.
func (w Window) startingAt(x0 uint64) Window {
	w.X0 = min(max(x0, w.FileX0), w.FileX1-w.Span)
	return w
}

// CellRect returns the x of [x0, x1) and the y values y0 to y1, both
// included, that one terminal cell shows of a picture of view v: a picture of
// pixels pixels shown in cells terminal cells, with y upward, so that the
// top row of cells is the highest y.
//
// It is the grid cells that the renderer draws into the terminal cell's
// pixels, whole, and no others, so it is what to look up for the terminal
// cell. A view has its own columns and rows, which are neither the
// picture's pixels nor the terminal's cells, and the renderer gives each
// pixel one of them (colorref.Cell). So the terminal cell's pixels are
// found first, every pixel any part of which is in it, and then the grid
// cells those pixels show. Taking the cell's share of the view's x and y
// instead would be right only where the three sizes divide evenly.
//
// cells must be at least 1 × 1 and pixels at least cells, and the cell must
// be one of cells.
func CellRect(v ntspanmap.View, cellX, cellY int, cells, pixels image.Point) (x0, x1 uint64, y0, y1 int64) {
	// The pixels of the terminal cell: from the one that holds its left or
	// top edge to the one that holds the last of it.
	left, right := cellX*pixels.X/cells.X, ((cellX+1)*pixels.X-1)/cells.X
	top, bottom := cellY*pixels.Y/cells.Y, ((cellY+1)*pixels.Y-1)/cells.Y
	whole := image.Rectangle{Max: pixels}
	// The picture's y is downward and the view's upward: the top pixel
	// shows the highest row.
	colLo, rowHi := colorref.Cell(left, top, whole, v.W, v.H)
	colHi, rowLo := colorref.Cell(right, bottom, whole, v.W, v.H)
	x0 = v.X0 + uint64(colLo)*v.CellWidth
	x1 = v.X0 + uint64(colHi+1)*v.CellWidth
	// Adding an unsigned offset to a signed y is exact in two's complement
	// while the sum fits, which the view's top edge guarantees.
	y0 = int64(uint64(v.Y0) + uint64(rowLo)*uint64(v.RowHeight))
	y1 = int64(uint64(v.Y0) + uint64(rowHi+1)*uint64(v.RowHeight) - 1)
	return x0, x1, y0, y1
}

// Col returns the terminal cell, by its column, that shows x in a picture of
// view v, of pixels pixels shown in cells terminal cells: the first whose
// CellRect holds x. There is none for an x outside the view.
func Col(v ntspanmap.View, x uint64, cells, pixels image.Point) (int, bool) {
	if cells.X < 1 || cells.Y < 1 || pixels.X < 1 || pixels.Y < 1 || v.W < 1 || v.H < 1 || x < v.X0 {
		return 0, false
	}
	// A cell's x only grows with its column.
	col := sort.Search(cells.X, func(c int) bool {
		_, x1, _, _ := CellRect(v, c, 0, cells, pixels)
		return x1 > x
	})
	if col == cells.X {
		return 0, false
	}
	if x0, _, _, _ := CellRect(v, col, 0, cells, pixels); x < x0 {
		return 0, false
	}
	return col, true
}
