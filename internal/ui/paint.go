// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

// Package ui is the program on screen: the thread overview, a thread's flame
// chart, and the search, as a Bubble Tea model.
package ui

import (
	"image/color"
	"math"
	"sort"

	"nimbleterminal.dev/ntspanmap"

	"nimbleterminal.dev/flamingo/internal/profile"
)

// MaxColoured is how many groups have a colour of their own, besides
// waiting and other: 14 groups in all, and twice as many layers.
const MaxColoured = 12

// The palette. A group has the same colour in both pictures and in the
// legend. Waiting is a dim grey and other a warm one; the rest are hues that
// differ from their neighbours and from the background.
var (
	backgroundColor = [3]uint8{10, 13, 18} // view.Background, as bytes
	waitingColor    = [3]uint8{0x5a, 0x60, 0x68}
	otherColor      = [3]uint8{0x8a, 0x7f, 0x72}
	groupColors     = [MaxColoured][3]uint8{
		{0x4e, 0x9a, 0xf1}, // blue
		{0xf2, 0x8e, 0x2b}, // orange
		{0x59, 0xc3, 0x6a}, // green
		{0xe1, 0x57, 0x59}, // red
		{0xa7, 0x7b, 0xd6}, // purple
		{0xed, 0xc9, 0x48}, // yellow
		{0x3c, 0xc6, 0xd6}, // cyan
		{0xff, 0x9d, 0xa7}, // pink
		{0xb5, 0xd9, 0x4a}, // lime
		{0x6f, 0x7b, 0xf7}, // indigo
		{0xe0, 0x5f, 0xc0}, // magenta
		{0xd8, 0xa5, 0x6c}, // tan
	}
	// dimmedText is the colour of a name in a box that a search dimmed.
	dimmedText = color.RGBA{0xa8, 0xae, 0xb6, 0xff}
)

// dimShare is how far a dimmed colour is from its own toward the
// background, in quarters.
const dimShare = 3

// Paint is how groups are drawn: the engine's layers and each group's
// colour. A search dims what does not match, and a span's layer is fixed
// once the engine has it, so every group has a twin, a second group with the
// dimmed colour, and what does not match is put there.
type Paint struct {
	Layers []ntspanmap.LayerSpec // 2·G: layer g is group g, and layer G+g its dimmed twin, group G+g
	Colors [][4]uint8            // 2·G, for Style.Colors
}

// NewPaint returns the paint for groups groups, numbered as a
// profile.Grouping numbers them: waiting, other, then the coloured ones.
func NewPaint(groups int) Paint {
	colors := make([][3]uint8, groups)
	for g := range groups {
		colors[g] = waitingColor
		switch {
		case g == 1:
			colors[g] = otherColor
		case g > 1:
			colors[g] = groupColors[(g-2)%MaxColoured]
		}
	}
	return paintOf(colors)
}

// paintOf returns the paint that draws group g in colors[g], with a dimmed
// twin for each.
func paintOf(colors [][3]uint8) Paint {
	groups := len(colors)
	p := Paint{Layers: make([]ntspanmap.LayerSpec, 2*groups), Colors: make([][4]uint8, 2*groups)}
	for g, c := range colors {
		p.Layers[g].Group, p.Layers[groups+g].Group = uint16(g), uint16(groups+g)
		p.Colors[g] = [4]uint8{c[0], c[1], c[2], 255}
		for ch := range 3 {
			p.Colors[groups+g][ch] = uint8((int(c[ch]) + dimShare*int(backgroundColor[ch]) + 2) / 4)
		}
		p.Colors[groups+g][3] = 255
	}
	return p
}

func (p Paint) groups() int { return len(p.Layers) / 2 }

// Layer returns the layer of a group's spans, or of its dimmed twin's.
func (p Paint) Layer(g profile.GroupID, dimmed bool) uint16 {
	if dimmed {
		return uint16(p.groups() + int(g))
	}
	return uint16(g)
}

// Style returns the engine's style: every group in its colour, and waiting
// (group 0, with its twin) hidden or shown.
func (p Paint) Style(hideWaiting bool) ntspanmap.Style {
	visible := make([]bool, len(p.Layers))
	for i := range visible {
		visible[i] = !hideWaiting || (i != 0 && i != p.groups())
	}
	return ntspanmap.Style{Mode: ntspanmap.ModeOverlay, Visible: visible, Colors: p.Colors}
}

// Bg returns the colour of a group's boxes, which a name written in one has
// behind it.
func (p Paint) Bg(g profile.GroupID, dimmed bool) color.Color {
	c := p.Colors[p.Layer(g, dimmed)]
	return color.RGBA{c[0], c[1], c[2], 255}
}

// Fg returns the colour of a name written in a group's box: black or white,
// whichever is easier to read on it, and a quieter grey in a dimmed box.
func (p Paint) Fg(g profile.GroupID, dimmed bool) color.Color {
	if dimmed {
		return dimmedText
	}
	// Black on a colour has the contrast (L + 0.05) / 0.05 and white
	// 1.05 / (L + 0.05), L its relative luminance: black is the better of
	// the two above an L of about 0.18, and one of them is always at least
	// 4.5.
	if c := p.Colors[p.Layer(g, false)]; relativeLuminance(c) > 0.179 {
		return color.Black
	}
	return color.White
}

// relativeLuminance is the relative luminance of an sRGB colour, 0 to 1, as
// the contrast of text is defined by (WCAG 2).
func relativeLuminance(c [4]uint8) float64 {
	linear := func(v uint8) float64 {
		s := float64(v) / 255
		if s <= 0.04045 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	return 0.2126*linear(c[0]) + 0.7152*linear(c[1]) + 0.0722*linear(c[2])
}

// OverviewSpans returns the engine's spans of the overview for the view v:
// row r, the y value −r, is thread order[r], and each of its bars is a span
// on its group's layer, or the twin's where the bar does not match the
// search. Only the rows and the time the view shows are made, and each
// column of a row is of one layer (sampler): what matches the search before
// what does not, so that a match is never lost in a column, then whatever
// has the most time. With hideWaiting the waiting bars are left out, so that
// the work they outweigh in a column shows.
func OverviewSpans(bars [][]profile.Bar, order []int, waiting profile.GroupID, p Paint, v ntspanmap.View, hideWaiting bool) []ntspanmap.Span {
	s := newSampler(v)
	end := v.X0 + uint64(v.W)*v.CellWidth
	for y := v.Y0 + int64(v.H) - 1; y >= v.Y0; y-- {
		if y > 0 || -y >= int64(len(order)) {
			continue
		}
		thread := bars[order[-y]]
		s.row(y)
		for i := sort.Search(len(thread), func(i int) bool { return thread[i].End > v.X0 }); i < len(thread) && thread[i].Start < end; i++ {
			b := thread[i]
			if hideWaiting && b.Group == waiting {
				continue
			}
			rank := uint8(0)
			if b.Matched {
				rank = 1
			}
			s.add(b.Start, b.End, p.Layer(b.Group, !b.Matched), rank)
		}
	}
	return s.spans()
}

// FlameSpans returns the engine's spans of a thread's flame chart for the
// view v: a box at depth d is a span at the y value −d on its function's
// group's layer, or the twin's where the function is not lit: it does not
// match the search, say.
// Only the depths and the time the view shows are made, and each column of a
// row is of one layer: what matches before what does not, then the most
// time. boxes are as profile.Boxes sorts them.
func FlameSpans(boxes []profile.Box, g *profile.Grouping, lit func(profile.FuncID) bool, p Paint, v ntspanmap.View) []ntspanmap.Span {
	return BoxSpans(boxes, v, func(i int) (uint16, uint8) {
		if lit(boxes[i].Func) {
			return p.Layer(g.Of[boxes[i].Func], false), 1
		}
		return p.Layer(g.Of[boxes[i].Func], true), 0
	})
}

// BoxSpans returns the engine's spans of a picture of boxes for the view v,
// with the layer of each box, and its rank among the boxes that share a
// column with it, given by layerOf for the box's index. Only the depths
// and the x the view shows are made, and each column of a row is of one
// layer: of the boxes of the highest rank there, the one with the most of
// the column. boxes are as profile.Boxes sorts them.
func BoxSpans(boxes []profile.Box, v ntspanmap.View, layerOf func(i int) (layer uint16, rank uint8)) []ntspanmap.Span {
	s := newSampler(v)
	end := v.X0 + uint64(v.W)*v.CellWidth
	for y := v.Y0 + int64(v.H) - 1; y >= v.Y0; y-- {
		if y > 0 || -y > math.MaxInt32 {
			continue
		}
		depth := int32(-y)
		s.row(y)
		for i := firstBox(boxes, depth, v.X0); i < len(boxes) && boxes[i].Depth == depth && boxes[i].Start < end; i++ {
			layer, rank := layerOf(i)
			s.add(boxes[i].Start, boxes[i].End, layer, rank)
		}
	}
	return s.spans()
}
