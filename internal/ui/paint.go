// Package ui is the program on screen: the thread overview, a thread's flame
// chart, and the search, as a Bubble Tea model.
package ui

import (
	"image/color"
	"math"

	"nimbleterminal.dev/ntspanmap"

	"flamingo/internal/profile"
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
	p := Paint{Layers: make([]ntspanmap.LayerSpec, 2*groups), Colors: make([][4]uint8, 2*groups)}
	for g := range groups {
		c := waitingColor
		switch {
		case g == 1:
			c = otherColor
		case g > 1:
			c = groupColors[(g-2)%MaxColoured]
		}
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

// OverviewSpans returns the engine's spans of the overview: row r, the y
// value −r, is thread order[r], and each of its bars is a span on its
// group's layer, or the twin's where the bar does not match the search.
func OverviewSpans(bars [][]profile.Bar, order []int, p Paint) []ntspanmap.Span {
	n := 0
	for _, thread := range order {
		n += len(bars[thread])
	}
	spans := make([]ntspanmap.Span, 0, n)
	for row, thread := range order {
		for _, b := range bars[thread] {
			spans = append(spans, ntspanmap.Span{Start: b.Start, End: b.End, Y: -int64(row), Size: 1, Layer: p.Layer(b.Group, !b.Matched)})
		}
	}
	return spans
}

// FlameSpans returns the engine's spans of a thread's flame chart: a box at
// depth d is a span at the y value −d on its function's group's layer, or
// the twin's where the function does not match the search.
func FlameSpans(boxes []profile.Box, g *profile.Grouping, m *profile.Match, p Paint) []ntspanmap.Span {
	spans := make([]ntspanmap.Span, len(boxes))
	for i, b := range boxes {
		spans[i] = ntspanmap.Span{Start: b.Start, End: b.End, Y: -int64(b.Depth), Size: 1, Layer: p.Layer(g.Of[b.Func], !m.Func(b.Func))}
	}
	return spans
}
