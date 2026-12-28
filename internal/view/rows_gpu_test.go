// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

//go:build webgpu

package view

import (
	"context"
	"image"
	"testing"

	"nimbleterminal.dev/ntspanmap"
)

// The risk this settles: a box drawn at one y must fill exactly the pixel
// rows of one terminal row, or the names written in terminal cells would
// drift off their boxes.
func TestABoxFillsItsTerminalRow(t *testing.T) {
	ctx := context.Background()
	cells, pixels := image.Pt(80, 10), image.Pt(640, 160) // a cell is 8 × 16 pixels
	sc, err := NewScene(ctx, pixels)
	if err != nil {
		t.Fatalf("no scene: %v", err)
	}
	defer sc.Close()
	w := Whole(0, 1_000_000)
	spans := []ntspanmap.Span{
		{Start: 0, End: 1_000_000, Y: 0, Size: 1, Layer: 0},
		{Start: 0, End: 1_000_000, Y: -1, Size: 1, Layer: 1},
		{Start: 0, End: 1_000_000, Y: -2, Size: 1, Layer: 2},
	}
	layers := []ntspanmap.LayerSpec{{Group: 0}, {Group: 1}, {Group: 2}}
	if err := sc.SetSpans(spans, layers); err != nil {
		t.Fatal(err)
	}
	v, err := Rows(w, 0, cells, pixels)
	if err != nil {
		t.Fatal(err)
	}
	style := ntspanmap.Style{Mode: ntspanmap.ModeOverlay, Colors: [][4]uint8{{255, 0, 0, 255}, {0, 255, 0, 255}, {0, 0, 255, 255}}}
	img, err := sc.Render(ctx, pixels, v, style)
	if err != nil {
		t.Fatal(err)
	}
	const x, cellH = 320, 16
	for row := range 3 {
		for py := row * cellH; py < (row+1)*cellH; py++ {
			c := img.NRGBAAt(x, py)
			ch := [3]uint8{c.R, c.G, c.B}
			for other := range 3 {
				if other != row && ch[other] >= ch[row] {
					t.Fatalf("pixel row %d (terminal row %d) is %v, want channel %d the largest", py, row, c, row)
				}
			}
			if ch[row] < 200 {
				t.Fatalf("pixel row %d (terminal row %d) is %v, want the row's colour at full strength", py, row, c)
			}
		}
	}
	// Terminal row 3 has nothing: the background.
	for py := 3 * cellH; py < 4*cellH; py++ {
		if c := img.NRGBAAt(x, py); c.R > 30 || c.G > 30 || c.B > 30 {
			t.Fatalf("pixel row %d (terminal row 3) is %v, want the background", py, c)
		}
	}
	// Before SetSpans a scene draws nothing, and says so; after a second
	// SetSpans it draws the new spans.
	if err := sc.SetSpans([]ntspanmap.Span{{Start: 0, End: 1_000_000, Y: -3, Size: 1, Layer: 0}}, layers[:1]); err != nil {
		t.Fatal(err)
	}
	img, err = sc.Render(ctx, pixels, v, ntspanmap.Style{Mode: ntspanmap.ModeOverlay, Colors: [][4]uint8{{255, 0, 0, 255}}})
	if err != nil {
		t.Fatal(err)
	}
	if c := img.NRGBAAt(x, 3*cellH+8); c.R < 200 {
		t.Fatalf("after new spans terminal row 3 is %v, want red", c)
	}
	if c := img.NRGBAAt(x, 8); c.R > 30 || c.G > 30 || c.B > 30 {
		t.Fatalf("after new spans terminal row 0 is %v, want the background", c)
	}
}

func TestASceneWithNoSpansSaysSo(t *testing.T) {
	ctx := context.Background()
	sc, err := NewScene(ctx, image.Pt(64, 32))
	if err != nil {
		t.Fatalf("no scene: %v", err)
	}
	defer sc.Close()
	if _, err := sc.Render(ctx, image.Pt(64, 32), ntspanmap.View{X0: 0, CellWidth: 1, W: 8, Y0: 0, RowHeight: 1, H: 1}, ntspanmap.Style{}); err != ErrNoSpans {
		t.Fatalf("Render with no spans: %v, want ErrNoSpans", err)
	}
}

// A scene with no spans at all, a thread none of whose samples has a stack,
// draws the background.
func TestASceneOfNoSpansDrawsTheBackground(t *testing.T) {
	ctx := context.Background()
	cells, pixels := image.Pt(8, 2), image.Pt(64, 32)
	sc, err := NewScene(ctx, pixels)
	if err != nil {
		t.Fatalf("no scene: %v", err)
	}
	defer sc.Close()
	if err := sc.SetSpans(nil, []ntspanmap.LayerSpec{{Group: 0}}); err != nil {
		t.Fatalf("SetSpans of no spans: %v", err)
	}
	v, err := Rows(Whole(0, 1000), 0, cells, pixels)
	if err != nil {
		t.Fatal(err)
	}
	img, err := sc.Render(ctx, pixels, v, ntspanmap.Style{Mode: ntspanmap.ModeOverlay})
	if err != nil {
		t.Fatalf("Render of no spans: %v", err)
	}
	if c := img.NRGBAAt(32, 16); c.R > 30 || c.G > 30 || c.B > 30 || c.A != 255 {
		t.Fatalf("the picture of no spans is %v in the middle, want the background", c)
	}
}
