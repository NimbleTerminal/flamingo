// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

package view

import (
	"image"
	"sort"

	"nimbleterminal.dev/ntspanmap"
)

// Rect is a box of a picture: the x of [X0, X1) at the y value Y. ID is the
// caller's, and comes back in the box's Label.
type Rect struct {
	X0, X1 uint64
	Y      int64
	ID     int
}

// Label is the run of terminal cells that a box's name may be written in:
// Width cells from column Col of row Row, counted from the picture's top
// left.
type Label struct {
	Row, Col, Width int
	ID              int
}

// Labels returns, for each box that has one, the run of terminal cells that
// lie wholly inside it: cells that show nothing but the box, so text written
// there covers no neighbour. A box has a label where that run is at least
// minWidth cells. The labels are in the order of the boxes.
//
// v must be a view from Rows for a picture of cells terminal cells and pixels
// pixels; for any other view there are no labels.
func Labels(rects []Rect, v ntspanmap.View, cells, pixels image.Point, minWidth int) []Label {
	if v.H != cells.Y || v.RowHeight != 1 || cells.X < 1 || cells.Y < 1 {
		return nil
	}
	topY := v.Y0 + int64(v.H) - 1
	viewEnd := v.X0 + uint64(v.W)*v.CellWidth
	var labels []Label
	for _, r := range rects {
		if r.Y > topY || r.Y < v.Y0 || r.X1 <= r.X0 || r.X1 <= v.X0 || r.X0 >= viewEnd {
			continue
		}
		// A cell's x only grows with its column, so the first cell that
		// starts inside the box and the first that ends outside it are
		// each found by halving.
		first := sort.Search(cells.X, func(c int) bool {
			x0, _, _, _ := CellRect(v, c, 0, cells, pixels)
			return x0 >= r.X0
		})
		end := sort.Search(cells.X, func(c int) bool {
			_, x1, _, _ := CellRect(v, c, 0, cells, pixels)
			return x1 > r.X1
		})
		if width := end - first; width >= minWidth && width > 0 {
			labels = append(labels, Label{Row: int(topY - r.Y), Col: first, Width: width, ID: r.ID})
		}
	}
	return labels
}
