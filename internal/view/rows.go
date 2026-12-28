// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

package view

import (
	"errors"
	"image"

	"nimbleterminal.dev/ntspanmap"
)

// ErrTooSmall is what Rows returns for a terminal with no room for a picture.
var ErrTooSmall = errors.New("the terminal is too small")

// MinCols is the narrowest picture, in terminal cells, that Rows draws.
const MinCols = 8

// Rows returns the view of w with one row for each terminal row of a picture
// of cells terminal cells and pixels pixels: the y values topY, topY−1, and
// so on down, the top terminal row showing topY. Its columns are at most a
// pixel each.
//
// The engine stretches a view's rows over the picture's pixel rows, so a row
// of the view is exactly a terminal row when the picture has a whole number of
// pixel rows for each terminal row. A terminal's picture has, unless its size
// was capped; Snap makes any size so.
func Rows(w Window, topY int64, cells, pixels image.Point) (ntspanmap.View, error) {
	if cells.X < MinCols || cells.Y < 1 || pixels.X < cells.X || pixels.Y < cells.Y {
		return ntspanmap.View{}, ErrTooSmall
	}
	return ntspanmap.Fit(w.X0, w.X0+w.Span, topY-int64(cells.Y)+1, topY, pixels.X, cells.Y)
}

// Snap returns pixels with its height cut down to a whole number of pixel
// rows for each of the cells.Y terminal rows, and at least one each.
func Snap(cells, pixels image.Point) image.Point {
	if cells.Y < 1 {
		return pixels
	}
	pixels.Y = max(pixels.Y/cells.Y, 1) * cells.Y
	return pixels
}
