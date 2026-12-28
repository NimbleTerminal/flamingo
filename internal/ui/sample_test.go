// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

package ui

import (
	"math/rand/v2"
	"reflect"
	"testing"

	"nimbleterminal.dev/ntspanmap"
)

// A view of ten columns of 100 units from x 1000, and two rows.
var tenColumns = ntspanmap.View{X0: 1000, CellWidth: 100, W: 10, Y0: -1, RowHeight: 1, H: 2}

type piece struct {
	start, end uint64
	layer      uint16
	rank       uint8
}

func sampled(v ntspanmap.View, y int64, pieces ...piece) []ntspanmap.Span {
	s := newSampler(v)
	s.row(y)
	for _, p := range pieces {
		s.add(p.start, p.end, p.layer, p.rank)
	}
	return s.spans()
}

func span(start, end uint64, y int64, layer uint16) ntspanmap.Span {
	return ntspanmap.Span{Start: start, End: end, Y: y, Size: 1, Layer: layer}
}

func TestTheSamplerKeepsOneLayerInEachColumn(t *testing.T) {
	for _, tc := range []struct {
		what   string
		pieces []piece
		want   []ntspanmap.Span
	}{
		{"a piece alone is as it was", []piece{{1230, 1570, 3, 0}}, []ntspanmap.Span{span(1230, 1570, 0, 3)}},
		{"a piece is cut to the view", []piece{{0, 1250, 3, 0}, {1900, 5000, 4, 0}}, []ntspanmap.Span{span(1000, 1250, 0, 3), span(1900, 2000, 0, 4)}},
		{"pieces outside the view are left out", []piece{{0, 1000, 3, 0}, {2000, 2100, 3, 0}}, nil},
		{"two layers in one column: the one with more time", []piece{{1200, 1230, 3, 0}, {1230, 1300, 4, 0}},
			[]ntspanmap.Span{span(1200, 1300, 0, 4)}},
		{"and only in that column", []piece{{1100, 1230, 3, 0}, {1230, 1500, 4, 0}},
			// Column 1 is all layer 3; column 2 has 30 of 3 and 70 of 4.
			[]ntspanmap.Span{span(1100, 1200, 0, 3), span(1200, 1500, 0, 4)}},
		{"the time of a layer in a column is all its pieces there", []piece{{1200, 1230, 3, 0}, {1230, 1270, 4, 0}, {1270, 1300, 3, 0}},
			[]ntspanmap.Span{span(1200, 1300, 0, 3)}},
		{"a higher rank beats more time", []piece{{1200, 1210, 3, 1}, {1210, 1300, 4, 0}},
			[]ntspanmap.Span{span(1200, 1300, 0, 3)}},
		{"equal time: the lower layer", []piece{{1200, 1250, 5, 0}, {1250, 1300, 2, 0}},
			[]ntspanmap.Span{span(1200, 1300, 0, 2)}},
		{"a gap in a column stays a gap", []piece{{1200, 1220, 3, 0}, {1260, 1300, 4, 0}},
			[]ntspanmap.Span{span(1200, 1220, 0, 4), span(1260, 1300, 0, 4)}},
		{"touching pieces of one layer are one span", []piece{{1100, 1150, 3, 0}, {1150, 1420, 3, 0}, {1420, 1500, 3, 0}, {1600, 1700, 3, 0}},
			[]ntspanmap.Span{span(1100, 1500, 0, 3), span(1600, 1700, 0, 3)}},
		{"an empty piece is nothing", []piece{{1200, 1200, 3, 0}, {1300, 1250, 3, 0}}, nil},
	} {
		if got := sampled(tenColumns, 0, tc.pieces...); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s:\n got  %+v\n want %+v", tc.what, got, tc.want)
		}
	}
}

func TestTheSamplerKeepsRowsApart(t *testing.T) {
	s := newSampler(tenColumns)
	s.row(0)
	s.add(1200, 1230, 3, 0)
	s.row(-1)
	s.add(1230, 1300, 4, 0) // the same column, another row: both stay
	s.add(1300, 1400, 4, 0)
	got := s.spans()
	want := []ntspanmap.Span{span(1200, 1230, 0, 3), span(1230, 1400, -1, 4)}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

// For any pieces in time order: the spans cover exactly what the pieces
// cover of the view, no column of a row has two layers, and a column's layer
// is one of the highest rank there with the most time of that rank.
func TestTheSamplerOnAnyPieces(t *testing.T) {
	rng := rand.New(rand.NewPCG(5, 9))
	for range 2000 {
		v := ntspanmap.View{X0: rng.Uint64N(500), CellWidth: 1 + rng.Uint64N(40), W: 1 + rng.IntN(30), Y0: 0, RowHeight: 1, H: 1}
		end := v.X0 + uint64(v.W)*v.CellWidth
		var pieces []piece
		at := rng.Uint64N(v.X0 + 20)
		for at < end+50 && len(pieces) < 60 {
			at += rng.Uint64N(3) * rng.Uint64N(30) // sometimes a gap
			length := 1 + rng.Uint64N(3*v.CellWidth)
			pieces = append(pieces, piece{at, at + length, uint16(rng.IntN(4)), uint8(rng.IntN(2))})
			at += length
		}
		checkSampled(t, v, pieces)
	}
}

// checkSampled is what must hold of the sampler's spans for any pieces of
// one row in time order.
func checkSampled(t *testing.T, v ntspanmap.View, pieces []piece) {
	t.Helper()
	end := v.X0 + uint64(v.W)*v.CellWidth
	got := sampled(v, 0, pieces...)
	for i, s := range got {
		if s.End <= s.Start || s.Start < v.X0 || s.End > end || (i > 0 && got[i-1].End > s.Start) {
			t.Fatalf("view %+v pieces %v: span %+v is empty, outside the view or out of order", v, pieces, s)
		}
		if i > 0 && got[i-1].End == s.Start && got[i-1].Layer == s.Layer {
			t.Fatalf("view %+v pieces %v: spans %+v and %+v touch on one layer", v, pieces, got[i-1], s)
		}
	}
	// Every unit of the view is in a span if and only if it is in a piece.
	for x := v.X0; x < end; x++ {
		inPiece, inSpan := false, false
		for _, p := range pieces {
			inPiece = inPiece || (x >= p.start && x < p.end)
		}
		for _, s := range got {
			inSpan = inSpan || (x >= s.Start && x < s.End)
		}
		if inPiece != inSpan {
			t.Fatalf("view %+v pieces %v: at %d a piece %v, a span %v; spans %+v", v, pieces, x, inPiece, inSpan, got)
		}
	}
	for c := range v.W {
		c0, c1 := v.X0+uint64(c)*v.CellWidth, v.X0+uint64(c+1)*v.CellWidth
		// What the pieces have of each layer in the column, of the highest rank.
		var sum [4]uint64
		best := -1
		for _, p := range pieces {
			lo, hi := max(p.start, c0), min(p.end, c1)
			if lo >= hi {
				continue
			}
			if int(p.rank) > best {
				best, sum = int(p.rank), [4]uint64{}
			}
			if int(p.rank) == best {
				sum[p.layer] += hi - lo
			}
		}
		layers := map[uint16]uint64{}
		for _, s := range got {
			if lo, hi := max(s.Start, c0), min(s.End, c1); lo < hi {
				layers[s.Layer] += hi - lo
			}
		}
		switch {
		case best < 0 && len(layers) != 0:
			t.Fatalf("view %+v pieces %v: column %d has %v and no piece", v, pieces, c, layers)
		case best >= 0 && len(layers) != 1:
			t.Fatalf("view %+v pieces %v: column %d has the layers %v, want one", v, pieces, c, layers)
		}
		for layer := range layers {
			if sum[layer] < max(sum[0], sum[1], sum[2], sum[3]) {
				t.Fatalf("view %+v pieces %v: column %d is of layer %d; the sums of its highest rank are %v", v, pieces, c, layer, sum)
			}
		}
	}
}
