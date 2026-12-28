// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

package view

import (
	"image"
	"reflect"
	"testing"
)

// The window [0, 800) in 80 × 4 terminal cells of 8 × 16 pixels: a terminal
// cell is 10 units of x, and the top row is y 0.
func TestALabelCoversOnlyCellsWhollyInsideItsBox(t *testing.T) {
	cells, pixels := image.Pt(80, 4), image.Pt(640, 64)
	v, err := Rows(Whole(0, 800), 0, cells, pixels)
	if err != nil {
		t.Fatal(err)
	}
	rects := []Rect{
		{X0: 95, X1: 305, Y: 0, ID: 1},    // cells 10 to 29
		{X0: 400, X1: 425, Y: -1, ID: 2},  // two whole cells: too narrow
		{X0: 0, X1: 800, Y: -9, ID: 3},    // below the view
		{X0: 700, X1: 5000, Y: -2, ID: 4}, // clipped to the view's end
		{X0: 0, X1: 800, Y: 1, ID: 5},     // above the view
		{X0: 300, X1: 300, Y: 0, ID: 6},   // empty
		{X0: 0, X1: 40, Y: -3, ID: 7},     // exactly four cells, on the bottom row
	}
	got := Labels(rects, v, cells, pixels, 4)
	want := []Label{
		{Row: 0, Col: 10, Width: 20, ID: 1},
		{Row: 2, Col: 70, Width: 10, ID: 4},
		{Row: 3, Col: 0, Width: 4, ID: 7},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Labels = %+v\nwant     %+v", got, want)
	}
}

// Zoomed in, a box that starts before the view and ends after it has the
// whole row.
func TestALabelOfABoxWiderThanTheViewIsTheWholeRow(t *testing.T) {
	cells, pixels := image.Pt(80, 4), image.Pt(640, 64)
	v, err := Rows(Window{X0: 1000, Span: 800, FileX0: 0, FileX1: 10_000}, 0, cells, pixels)
	if err != nil {
		t.Fatal(err)
	}
	got := Labels([]Rect{{X0: 0, X1: 10_000, Y: 0, ID: 9}, {X0: 0, X1: 1000, Y: -1}, {X0: 1800, X1: 9000, Y: -1}}, v, cells, pixels, 4)
	if want := []Label{{Row: 0, Col: 0, Width: 80, ID: 9}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("Labels = %+v, want %+v", got, want)
	}
}

// Where the sizes do not divide evenly a label still never claims a cell
// that shows anything outside its box.
func TestLabelsWhereNothingDividesEvenly(t *testing.T) {
	cells, pixels := image.Pt(37, 3), image.Pt(37*7, 3*15)
	v, err := Rows(Whole(0, 1000), 0, cells, pixels)
	if err != nil {
		t.Fatal(err)
	}
	r := Rect{X0: 123, X1: 777, Y: -1}
	got := Labels([]Rect{r}, v, cells, pixels, 1)
	if len(got) != 1 || got[0].Row != 1 {
		t.Fatalf("Labels = %+v, want one label on row 1", got)
	}
	l := got[0]
	for c := 0; c < cells.X; c++ {
		x0, x1, _, _ := CellRect(v, c, 1, cells, pixels)
		inside := x0 >= r.X0 && x1 <= r.X1
		if labelled := c >= l.Col && c < l.Col+l.Width; labelled != inside {
			t.Errorf("cell %d shows x [%d, %d): labelled %v, wholly inside the box %v", c, x0, x1, labelled, inside)
		}
	}
}
