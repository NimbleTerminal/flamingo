// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

package view

import (
	"image"
	"image/color"
	"reflect"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/ansi/kitty"
	"nimbleterminal.dev/ntpicture"
)

// kittyPicture is a picture of cols × rows cells that a Kitty terminal shows:
// its cells are placeholders.
func kittyPicture(t *testing.T, cols, rows int) *ntpicture.Picture {
	t.Helper()
	p := ntpicture.New(ntpicture.Options{HostGeometry: true, Render: ntpicture.Config{Fit: ntpicture.FitFill}})
	t.Cleanup(func() { _ = p.Close() })
	img := image.NewNRGBA(image.Rect(0, 0, cols, 2*rows))
	for i := range img.Pix {
		img.Pix[i] = 0xff
	}
	var run func(tea.Cmd)
	run = func(cmd tea.Cmd) {
		if cmd == nil {
			return
		}
		msg := cmd()
		if msg == nil {
			return
		}
		if v := reflect.ValueOf(msg); v.Kind() == reflect.Slice {
			for i := range v.Len() {
				run(v.Index(i).Interface().(tea.Cmd))
			}
			return
		}
		run(p.Update(msg))
	}
	run(p.Submit(ntpicture.Frame{Image: img, Cols: cols, Rows: rows, Mode: ntpicture.PictureKitty, CellWidth: 1, CellHeight: 2}))
	return p
}

func isPlaceholder(c *uv.Cell) bool {
	return c != nil && strings.HasPrefix(c.Content, string(kitty.Placeholder))
}

func TestComposeWritesTextOverThePicture(t *testing.T) {
	cells := image.Pt(20, 2)
	pic := kittyPicture(t, cells.X, cells.Y)
	fg, bg := color.RGBA{0, 0, 0, 255}, color.RGBA{200, 120, 40, 255}
	texts := []Text{{Label: Label{Row: 1, Col: 4, Width: 8}, S: "main.work", Fg: fg, Bg: bg}}

	buf := compose(pic, cells, texts)
	for x := range cells.X {
		if !isPlaceholder(buf.CellAt(x, 0)) {
			t.Errorf("row 0 cell %d is %+v, want a picture cell", x, buf.CellAt(x, 0))
		}
		inText := x >= 4 && x < 12
		if c := buf.CellAt(x, 1); isPlaceholder(c) == inText {
			t.Errorf("row 1 cell %d is %+v: picture cell %v, want %v", x, c, isPlaceholder(c), !inText)
		}
	}
	var got strings.Builder
	for x := 4; x < 12; x++ {
		c := buf.CellAt(x, 1)
		got.WriteString(c.Content)
		if c.Style.Fg != fg || c.Style.Bg != bg {
			t.Errorf("row 1 cell %d has colours %v on %v, want the text's", x, c.Style.Fg, c.Style.Bg)
		}
	}
	if got.String() != " main.w…" {
		t.Errorf("the text cells hold %q, want %q", got.String(), " main.w…")
	}

	s := Compose(pic, cells, texts)
	lines := strings.Split(s, "\n")
	if len(lines) != 2 {
		t.Fatalf("Compose gave %d lines, want 2", len(lines))
	}
	if plain := ansi.Strip(lines[1]); !strings.Contains(plain, " main.w…") || !strings.Contains(plain, string(kitty.Placeholder)) {
		t.Errorf("line 1 is %q, want the text among picture cells", plain)
	}
	if strings.Contains(ansi.Strip(lines[0]), "main") {
		t.Errorf("line 0 holds the text: %q", ansi.Strip(lines[0]))
	}
}

func TestComposeFitsATextToItsRun(t *testing.T) {
	cells := image.Pt(20, 2)
	pic := kittyPicture(t, cells.X, cells.Y)
	read := func(buf uv.ScreenBuffer, l Label) string {
		var b strings.Builder
		for x := l.Col; x < l.Col+l.Width; x++ {
			if c := buf.CellAt(x, l.Row); c != nil {
				b.WriteString(c.Content)
			}
		}
		return b.String()
	}
	for _, tc := range []struct {
		l    Label
		s    string
		want string
	}{
		{Label{Row: 0, Col: 0, Width: 12}, "main.work", " main.work  "}, // it fits: padded to the run
		{Label{Row: 0, Col: 0, Width: 10}, "main.work", " main.work"},
		{Label{Row: 0, Col: 3, Width: 2}, "main.work", " …"},
		{Label{Row: 0, Col: 3, Width: 1}, "main.work", " "},
		{Label{Row: 1, Col: 15, Width: 5}, "", "     "},
	} {
		buf := compose(pic, cells, []Text{{Label: tc.l, S: tc.s}})
		if got := read(buf, tc.l); got != tc.want {
			t.Errorf("%q in %d cells = %q, want %q", tc.s, tc.l.Width, got, tc.want)
		}
	}
	// A label that leaves the picture is cut to it, and one outside it is
	// not drawn; neither panics.
	buf := compose(pic, cells, []Text{
		{Label: Label{Row: 1, Col: 17, Width: 9}, S: "abcdefgh"},
		{Label: Label{Row: 5, Col: 0, Width: 9}, S: "x"},
		{Label: Label{Row: 0, Col: -3, Width: 2}, S: "x"},
	})
	if got := read(buf, Label{Row: 1, Col: 17, Width: 3}); got != " a…" {
		t.Errorf("a label past the right edge = %q, want %q", got, " a…")
	}
	if !isPlaceholder(buf.CellAt(0, 0)) {
		t.Errorf("a label outside the picture changed cell 0,0: %+v", buf.CellAt(0, 0))
	}
}

// A selected text has the marker in its first cell, where another has a
// space, and is bold.
func TestComposeMarksASelectedText(t *testing.T) {
	cells := image.Pt(20, 2)
	pic := kittyPicture(t, cells.X, cells.Y)
	buf := compose(pic, cells, []Text{
		{Label: Label{Row: 0, Col: 2, Width: 8}, S: "main.work", Selected: true},
		{Label: Label{Row: 1, Col: 2, Width: 8}, S: "main.work"},
		{Label: Label{Row: 1, Col: 12, Width: 1}, S: "main.work", Selected: true},
	})
	read := func(row, col, width int) (s string, bold bool) {
		bold = true
		for x := col; x < col+width; x++ {
			c := buf.CellAt(x, row)
			s += c.Content
			bold = bold && c.Style.Attrs&uv.AttrBold != 0
		}
		return s, bold
	}
	if got, bold := read(0, 2, 8); got != SelectedMark+"main.w…" || !bold {
		t.Errorf("the selected text is %q, bold %v; want %q in bold", got, bold, SelectedMark+"main.w…")
	}
	if got, bold := read(1, 2, 8); got != " main.w…" || bold {
		t.Errorf("the other text is %q, bold %v; want it as it was", got, bold)
	}
	if got, _ := read(1, 12, 1); got != SelectedMark {
		t.Errorf("a selected text of one cell is %q, want the marker", got)
	}
}
