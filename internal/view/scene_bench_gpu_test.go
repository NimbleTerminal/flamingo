// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

//go:build webgpu

package view

import (
	"context"
	"image"
	"math/rand/v2"
	"testing"

	"nimbleterminal.dev/ntspanmap"
)

// The cost of giving a scene new spans and drawing them once: what a search,
// or opening a thread, costs. 20,000 spans in 28 layers of 28 groups, drawn
// at 1600 × 800.
func BenchmarkSetSpans(b *testing.B) {
	ctx := context.Background()
	cells, pixels := image.Pt(200, 50), image.Pt(1600, 800)
	sc, err := NewScene(ctx, pixels)
	if err != nil {
		b.Fatalf("no scene: %v", err)
	}
	defer sc.Close()
	const groups, n = 28, 20_000
	rng := rand.New(rand.NewPCG(1, 2))
	spans := make([]ntspanmap.Span, n)
	for i := range spans {
		start := rng.Uint64N(2_000_000_000)
		spans[i] = ntspanmap.Span{Start: start, End: start + 1 + rng.Uint64N(20_000_000), Y: -rng.Int64N(60), Size: 1, Layer: uint16(rng.IntN(groups))}
	}
	layers := make([]ntspanmap.LayerSpec, groups)
	colors := make([][4]uint8, groups)
	for g := range layers {
		layers[g].Group = uint16(g)
		colors[g] = [4]uint8{uint8(40 + 7*g), uint8(250 - 7*g), 128, 255}
	}
	style := ntspanmap.Style{Mode: ntspanmap.ModeOverlay, Colors: colors}
	v, err := Rows(Whole(0, 2_020_000_000), 0, cells, pixels)
	if err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for b.Loop() {
		if err := sc.SetSpans(spans, layers); err != nil {
			b.Fatal(err)
		}
		if _, err := sc.Render(ctx, pixels, v, style); err != nil {
			b.Fatal(err)
		}
	}
}
