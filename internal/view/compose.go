// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

package view

import (
	"image"
	"image/color"
	"strings"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"nimbleterminal.dev/ntpicture"
)

// Text is a name to write in a Label's cells, in the colours Fg on Bg.
type Text struct {
	Label
	S      string
	Fg, Bg color.Color
}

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
		uv.NewStyledString(fitted(t.S, width)).Draw(&buf, area)
		style := uv.Style{Fg: t.Fg, Bg: t.Bg}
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

// fitted returns s as exactly width cells: a cell of padding, s cut with an
// ellipsis where it is too long, and spaces after it. The widths are the
// screen buffer's (wcwidth).
func fitted(s string, width int) string {
	s = " " + ansi.TruncateWc(s, width-1, "…")
	if width == 1 {
		return " "
	}
	return s + strings.Repeat(" ", max(width-ansi.StringWidthWc(s), 0))
}
