// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

package view

import (
	"image"
	"image/color"
	"strings"
	"unicode"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"nimbleterminal.dev/ntpicture"
)

// Text is a name to write in a Label's cells, in the colours Fg on Bg.
type Text struct {
	Label
	S      string
	Fg, Bg color.Color
	// Selected marks the text as the selection's: it is bold, and its
	// first cell holds SelectedMark where another text's holds a space.
	Selected bool
}

// SelectedMark is what the first cell of a selected text holds. It is one
// cell wide.
const SelectedMark = "▸"

// Compose returns the picture's cells with each text written over its run,
// as cells.Y lines. A picture in a terminal is a grid of cells that each
// name a part of the image, so a cell given to a letter shows that letter
// and the cells around it still show the picture.
func Compose(pic *ntpicture.Picture, cells image.Point, texts []Text) string {
	if cells.X < 1 || cells.Y < 1 {
		return ""
	}
	return compose(pic, cells, texts).Render()
}

func compose(pic *ntpicture.Picture, cells image.Point, texts []Text) uv.ScreenBuffer {
	buf := uv.NewScreenBuffer(cells.X, cells.Y)
	pic.Draw(&buf, uv.Rect(0, 0, cells.X, cells.Y))
	for _, t := range texts {
		col, width := t.Col, min(t.Width, cells.X-t.Col)
		if t.Row < 0 || t.Row >= cells.Y || col < 0 || width < 1 {
			continue
		}
		area := uv.Rect(col, t.Row, width, 1)
		lead, style := " ", uv.Style{Fg: t.Fg, Bg: t.Bg}
		if t.Selected {
			lead, style.Attrs = SelectedMark, uv.AttrBold
		}
		uv.NewStyledString(fitted(t.S, width, lead)).Draw(&buf, area)
		for x := col; x < col+width; x++ {
			c := buf.CellAt(x, t.Row)
			if c == nil {
				continue
			}
			styled := *c
			styled.Style = style
			buf.SetCell(x, t.Row, &styled)
		}
	}
	return buf
}

// fitted returns s as exactly width cells of one line: lead, which is one
// cell of padding or of a mark, s cut with an ellipsis where it is too long,
// and spaces after it. The widths are the screen buffer's (wcwidth).
func fitted(s string, width int, lead string) string {
	// A control character in a name must not reach the screen as one: a
	// line break would end the label's line, and an escape be obeyed.
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
	// Cut by the screen buffer's own widths, a rune at a time: a cut by
	// grapheme clusters counts an emoji sequence as fewer cells than the
	// buffer gives it.
	room := width - 1
	if ansi.StringWidthWc(s) > room {
		rs := []rune(s)
		rs = rs[:min(len(rs), 4*width)]
		for len(rs) > 0 && ansi.StringWidthWc(string(rs))+1 > room {
			rs = rs[:len(rs)-1]
		}
		s = ""
		if room > 0 {
			s = string(rs) + "…"
		}
	}
	s = lead + s
	return s + strings.Repeat(" ", max(width-ansi.StringWidthWc(s), 0))
}
