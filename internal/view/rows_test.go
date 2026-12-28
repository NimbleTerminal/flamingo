// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

package view

import (
	"errors"
	"image"
	"testing"
)

func TestRowsHasOneRowForEachTerminalRow(t *testing.T) {
	cells, pixels := image.Pt(80, 10), image.Pt(640, 160)
	v, err := Rows(Whole(0, 1_000_000), -3, cells, pixels)
	if err != nil {
		t.Fatal(err)
	}
	if v.H != 10 || v.RowHeight != 1 || v.Y0 != -12 || v.X0 != 0 {
		t.Fatalf("view = %+v, want 10 rows of 1 from y -12 and x from 0", v)
	}
	if end := v.X0 + uint64(v.W)*v.CellWidth; v.W > 640 || end < 1_000_000 {
		t.Fatalf("view = %+v, want at most 640 columns that reach x 1,000,000", v)
	}
	for _, cellY := range []int{0, 9} {
		_, _, y0, y1 := CellRect(v, 5, cellY, cells, pixels)
		if y0 != y1 || y0 != -3-int64(cellY) {
			t.Errorf("terminal row %d shows y %d to %d, want y %d alone", cellY, y0, y1, -3-int64(cellY))
		}
	}
}

// Whatever whole number of pixels a terminal cell is, each terminal row
// shows one y.
func TestRowsOfAnyCellSizeShowOneYInEachTerminalRow(t *testing.T) {
	for _, cell := range []image.Point{{1, 2}, {7, 13}, {8, 16}, {11, 23}} {
		cells := image.Pt(83, 7)
		pixels := image.Pt(cells.X*cell.X, cells.Y*cell.Y)
		v, err := Rows(Whole(0, 1_000_000), 0, cells, pixels)
		if err != nil {
			t.Fatal(err)
		}
		for cellY := range cells.Y {
			_, _, y0, y1 := CellRect(v, 0, cellY, cells, pixels)
			if y0 != y1 || y0 != -int64(cellY) {
				t.Errorf("cells of %v pixels: terminal row %d shows y %d to %d, want y %d alone", cell, cellY, y0, y1, -cellY)
			}
		}
	}
}

// Snap cuts a picture down to a whole number of pixel rows for each terminal
// row, which is what keeps a row of the view in one terminal row.
func TestSnapMakesThePixelHeightAMultipleOfTheRows(t *testing.T) {
	for _, tc := range []struct{ cells, pixels, want image.Point }{
		{image.Pt(80, 10), image.Pt(640, 160), image.Pt(640, 160)},
		{image.Pt(80, 7), image.Pt(643, 101), image.Pt(643, 98)},
		{image.Pt(80, 7), image.Pt(643, 7), image.Pt(643, 7)},
		{image.Pt(80, 7), image.Pt(643, 5), image.Pt(643, 7)}, // never fewer pixel rows than terminal rows
		{image.Pt(80, 0), image.Pt(643, 5), image.Pt(643, 5)},
	} {
		if got := Snap(tc.cells, tc.pixels); got != tc.want {
			t.Errorf("Snap(%v, %v) = %v, want %v", tc.cells, tc.pixels, got, tc.want)
		}
	}
}

func TestRowsRefusesATerminalTooSmall(t *testing.T) {
	w := Whole(0, 1_000_000)
	for _, cells := range []image.Point{{7, 10}, {80, 0}, {0, 0}, {-1, 5}} {
		if _, err := Rows(w, 0, cells, image.Pt(640, 160)); !errors.Is(err, ErrTooSmall) {
			t.Errorf("Rows in %v cells: %v, want ErrTooSmall", cells, err)
		}
	}
	// Fewer pixels than cells is no picture either.
	if _, err := Rows(w, 0, image.Pt(80, 10), image.Pt(40, 5)); !errors.Is(err, ErrTooSmall) {
		t.Errorf("Rows in 40x5 pixels for 80x10 cells: %v, want ErrTooSmall", err)
	}
}
