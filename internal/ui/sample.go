// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

package ui

import "nimbleterminal.dev/ntspanmap"

// sampler makes the spans of a picture from the pieces of its rows, keeping
// one layer in each column of the view.
//
// The engine adds up the colours of the groups in a cell. Zoomed out, a
// column of the picture is longer than many bars or boxes, so a cell holds
// several groups and their sum is a colour that is no group's: blue and
// orange make white. A cell must be in a colour the legend has, so the
// pieces in a column of a row all go out on one layer: of the pieces of the
// highest rank there, the layer with the most time. The time covered is as
// it was: a gap between two pieces stays a gap, and a column that is half
// empty is drawn half as strong.
type sampler struct {
	x0, width, end uint64 // the view's first x, its columns' width, and its end
	y              int64  // the row being added to
	out            []ntspanmap.Span

	// The pieces of the column being filled, column col of the row, which
	// are not yet decided between.
	col     uint64
	pending []pending
	sum     []uint64 // for each layer, scratch
}

type pending struct {
	start, end uint64
	layer      uint16
	rank       uint8
}

func newSampler(v ntspanmap.View) *sampler {
	return &sampler{x0: v.X0, width: max(v.CellWidth, 1), end: v.X0 + uint64(max(v.W, 0))*max(v.CellWidth, 1)}
}

// row starts a row at the y value y. Rows are added one after another.
func (s *sampler) row(y int64) {
	s.flush()
	s.y = y
}

// add adds a piece of the row: [start, end) on a layer. Pieces come in time
// order and do not overlap. Where a column has pieces of several layers,
// those of the highest rank are chosen among.
func (s *sampler) add(start, end uint64, layer uint16, rank uint8) {
	start, end = max(start, s.x0), min(end, s.end)
	for start < end {
		col := (start - s.x0) / s.width
		colStart := s.x0 + col*s.width
		if len(s.pending) > 0 && col != s.col {
			s.flush()
		}
		s.col = col
		if len(s.pending) == 0 && start == colStart && end-start >= s.width {
			// The piece has these columns to itself.
			whole := (end - start) / s.width * s.width
			s.emit(start, start+whole, layer)
			start += whole
			continue
		}
		part := min(end, colStart+s.width)
		s.pending = append(s.pending, pending{start, part, layer, rank})
		start = part
	}
}

// flush decides the column being filled: its pieces go out on one layer.
func (s *sampler) flush() {
	if len(s.pending) == 0 {
		return
	}
	rank := uint8(0)
	for _, p := range s.pending {
		rank = max(rank, p.rank)
	}
	for _, p := range s.pending {
		if p.rank == rank {
			for int(p.layer) >= len(s.sum) {
				s.sum = append(s.sum, 0)
			}
			s.sum[p.layer] += p.end - p.start
		}
	}
	// The most time, and of equals the lowest layer.
	layer := uint16(0)
	found := false
	for _, p := range s.pending {
		if p.rank != rank {
			continue
		}
		if a, b := s.sum[p.layer], s.sum[layer]; !found || a > b || (a == b && p.layer < layer) {
			layer, found = p.layer, true
		}
	}
	for _, p := range s.pending {
		if p.rank == rank {
			s.sum[p.layer] = 0
		}
		s.emit(p.start, p.end, layer)
	}
	s.pending = s.pending[:0]
}

// emit adds a span, or lengthens the one before where they touch on one
// layer of one row.
func (s *sampler) emit(start, end uint64, layer uint16) {
	if n := len(s.out); n > 0 && s.out[n-1].Y == s.y && s.out[n-1].Layer == layer && s.out[n-1].End == start {
		s.out[n-1].End = end
		return
	}
	s.out = append(s.out, ntspanmap.Span{Start: start, End: end, Y: s.y, Size: 1, Layer: layer})
}

// spans returns the spans of every row added.
func (s *sampler) spans() []ntspanmap.Span {
	s.flush()
	return s.out
}
