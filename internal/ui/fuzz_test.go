// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

package ui

import (
	"bytes"
	"fmt"
	"image"
	"strings"
	"sync"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"nimbleterminal.dev/ntspanmap"

	"nimbleterminal.dev/flamingo/internal/ffprofile"
	"nimbleterminal.dev/flamingo/internal/folded"
	"nimbleterminal.dev/flamingo/internal/pprof"
	"nimbleterminal.dev/flamingo/internal/pprof/pproftest"
	"nimbleterminal.dev/flamingo/internal/profile"
	"nimbleterminal.dev/flamingo/internal/view"
)

// FuzzSampler makes a row's spans from any pieces in any view of columns:
// they cover what the pieces cover of the view, and a column is of one
// layer, one with the most time among those of the highest rank there.
//
// A piece is four bytes of data: the gap before it, its length, its layer
// and its rank.
func FuzzSampler(f *testing.F) {
	f.Add(uint64(1000), uint8(100), uint8(10), []byte{200, 30, 3, 0, 0, 70, 4, 0, 0, 255, 2, 1, 9, 1, 0, 0})
	f.Add(uint64(0), uint8(1), uint8(60), []byte{0, 1, 0, 0, 0, 1, 1, 0, 0, 1, 2, 1, 0, 1, 3, 1})
	f.Add(uint64(1<<62), uint8(255), uint8(1), []byte{0, 255, 1, 0, 0, 255, 1, 0, 5, 5, 0, 1})
	f.Fuzz(func(t *testing.T, x0 uint64, cellWidth, w uint8, data []byte) {
		v := ntspanmap.View{X0: x0 % (1 << 62), CellWidth: 1 + uint64(cellWidth), W: 1 + int(w)%80, Y0: 0, RowHeight: 1, H: 1}
		var pieces []piece
		at := v.X0 - min(v.X0, 300)
		for i := 0; i+3 < len(data) && len(pieces) < 80; i += 4 {
			at += uint64(data[i])
			length := uint64(data[i+1])
			pieces = append(pieces, piece{at, at + length, uint16(data[i+2] % 4), data[i+3] % 2})
			at += length
		}
		checkSampled(t, v, pieces)
	})
}

// FuzzShortName shortens any name: to an end of the name, and for a name
// that is not empty, to something.
func FuzzShortName(f *testing.F) {
	for _, s := range []string{"go/printer.(*printer).expr", "github.com/a/b.F", "memcpy", "", "a/b.Map[go/ast.Node].Get", "operator/(int, int)", "/", "a/", "世界/函数.f"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, full string) {
		got := ShortName(full)
		if !strings.HasSuffix(full, got) || (full != "" && got == "" && !strings.HasSuffix(strings.SplitN(full, "(", 2)[0], "/")) {
			t.Fatalf("ShortName(%q) = %q, want an end of the name", full, got)
		}
	})
}

// The profiles the model is fuzzed on, read once: a model only reads its
// profile.
var fuzzProfiles = sync.OnceValue(func() []*profile.Profile {
	var out []*profile.Profile
	for _, name := range []string{"small.json", "chronon-slice.json"} {
		p, err := ffprofile.Read(strings.NewReader(mustRead(name)))
		if err != nil {
			panic(err)
		}
		out = append(out, p)
	}
	// And two with no times: pprof, of two sample types, and folded stacks.
	p, err := pprof.Read(bytes.NewReader(pproftest.Small().Encode()))
	if err != nil {
		panic(err)
	}
	out = append(out, p)
	if p, err = folded.Read(strings.NewReader("main;work;compute 42\nmain;work 8\nmain;wait;runtime.futex 100\n 5\n")); err != nil {
		panic(err)
	}
	out = append(out, p)
	// And one that measured which threads were on a CPU.
	measured := mustRead("small.json")
	for i := 0; i+1 < len(measuredSmall); i += 2 {
		measured = strings.Replace(measured, measuredSmall[i], measuredSmall[i+1], 1)
	}
	if p, err = ffprofile.Read(strings.NewReader(measured)); err != nil || !p.CPUMeasured {
		panic(fmt.Sprint("the measured profile: ", err))
	}
	return append(out, p)
})

// FuzzModel is the program under any run of keys, mouse moves, clicks,
// wheels, pastes, terminal sizes and pictures arriving. It never panics.
// After every step the screen is the terminal's: its number of lines, none
// wider than the terminal, or one line when the terminal is too small; the
// rows are scrolled no further than they go; and the window of time is a
// part of the profile.
//
// A step is three bytes of ops: what happens, and two numbers for it.
func FuzzModel(f *testing.F) {
	f.Add(uint8(0), uint8(100), uint8(24), []byte{9, 0, 0, 0, 0, 0, 9, 0, 0, 0, 12, 0, 9, 0, 0, 2, 40, 3, 3, 40, 3, 0, 13, 0, 9, 0, 0, 0, 11, 0, 0, 14, 0, 0, 15, 0, 0, 12, 0})
	f.Add(uint8(1), uint8(140), uint8(40), []byte{9, 0, 0, 0, 12, 0, 9, 0, 0, 0, 0, 0, 0, 0, 0, 0, 7, 0, 0, 10, 0, 9, 0, 0, 0, 11, 0, 0, 16, 0, 0, 12, 0, 9, 0, 0, 0, 13, 0, 0, 13, 0})
	f.Add(uint8(1), uint8(30), uint8(6), []byte{1, 5, 2, 9, 0, 0, 0, 10, 0, 4, 0, 0, 5, 0, 0, 0, 12, 0, 1, 200, 80, 9, 0, 0, 6, 3, 0, 1, 7, 2, 1, 0, 0})
	f.Add(uint8(0), uint8(60), uint8(13), []byte{0, 11, 0, 7, 0, 0, 7, 1, 0, 0, 16, 0, 0, 12, 0, 2, 10, 4, 3, 10, 4, 3, 10, 4, 8, 10, 4, 9, 0, 0})
	f.Fuzz(func(t *testing.T, which, width, height uint8, ops []byte) {
		// Five profiles, and of every sixth run two of them compared.
		p := fuzzProfiles()[int(which)%5]
		m, err := New(p, "fuzz.json")
		if int(which)%6 == 5 {
			m, err = NewCompared(p, fuzzProfiles()[(int(which)/6)%5], "before.json", "after.json")
			if m != nil {
				p = m.p
			}
		}
		if err != nil {
			t.Fatal(err)
		}
		defer m.Close()
		m.SetSave(func(name string, data []byte) (string, error) {
			// What is written is folded stacks, under a name that is one.
			if _, err := folded.Read(bytes.NewReader(data)); err != nil || name == "" || strings.ContainsAny(name, "/\\ \n") || !strings.HasSuffix(name, ".folded") {
				t.Fatalf("an export wrote %q, which is not read back: %v", name, err)
			}
			return name, nil
		})
		if which >= 128 {
			m.SetModule([]string{"go", "main", "runtime/internal", "no/such/module"}[int(which)%4])
		}
		keys := []string{"m", "+", "-", "left", "right", "up", "down", "pgup", "pgdown", "0", "w", "g", "/", "enter", "esc", "backspace", "a", "(", "=", "h", "l", "j", "k", " ",
			"n", "N", "?", ",", ".", "<", ">",
			"f", "t", "c", "i", "s", "[", "]", "a", "f", "t", "c", "v", "e"}
		send := func(msg tea.Msg) { m.Update(msg) }
		send(tea.WindowSizeMsg{Width: int(width), Height: int(height)})
		check := func(step int, did string) {
			t.Helper()
			if m.width <= 0 {
				return
			}
			lines := strings.Split(m.View().Content, "\n")
			switch {
			case m.tooSmall():
				if len(lines) != 1 {
					t.Fatalf("step %d, %s: a terminal too small has %d lines", step, did, len(lines))
				}
			case len(lines) != m.height:
				t.Fatalf("step %d, %s: %d lines in a terminal of %d by %d (header %d, picture %v)", step, did, len(lines), m.width, m.height, m.headerRows(), m.geometry.Cells)
			}
			for i, l := range lines {
				if w := ansi.StringWidth(l); w > m.width {
					t.Fatalf("step %d, %s: line %d is %d cells in a terminal of %d: %q", step, did, i, w, m.width, ansi.Strip(l))
				}
			}
			if m.top < 0 || m.top > m.maxTop() {
				t.Fatalf("step %d, %s: scrolled to row %d of at most %d", step, did, m.top, m.maxTop())
			}
			if w, full := m.win, m.full(); w.Span < 1 || w.X0 < full.X0 || w.X0-full.X0 > full.Span-w.Span {
				t.Fatalf("step %d, %s: the window %+v is not a part of what screen %d has across, %+v", step, did, w, m.screen, full)
			}
			// A range is a part of the profile, and the marks are counted.
			marked := 0
			for _, mark := range m.marks {
				if mark {
					marked++
				}
			}
			if marked != m.marked || (p.Timed() && m.ranged && (m.rangeStart >= m.rangeEnd || m.rangeStart < m.whole.FileX0 || m.rangeEnd > m.whole.FileX1)) {
				t.Fatalf("step %d, %s: %d threads are marked and %d counted; the range is %d to %d", step, did, marked, m.marked, m.rangeStart, m.rangeEnd)
			}
			// A merged screen is of a selection, and a screen of time of none.
			if (m.of == nil) != m.timed() || (m.screen == tableScreen && len(m.funcs) > 0 && (m.row < 0 || m.row >= len(m.funcs) || m.row < m.top || m.row >= m.top+m.tableRows())) {
				t.Fatalf("step %d, %s: screen %d is of %v; row %d of %d from %d", step, did, m.screen, m.of, m.row, len(m.funcs), m.top)
			}
			if m.gutter < 0 || m.gutter > gutterWidth+1 || m.headerRows() < headerRows {
				t.Fatalf("step %d, %s: gutter %d, header %d", step, did, m.gutter, m.headerRows())
			}
			// A thread is always selected, and on the overview its row is
			// on screen. A selected box is one of the open thread's, and
			// is looked at from a time inside it.
			if !p.Timed() {
				if m.timed() || m.ranged || m.marked != 0 || m.measure < 0 || m.measure >= len(p.Measures) {
					t.Fatalf("step %d, %s: a profile with no times is on screen %d, ranged %v, with %d marked, of measure %d", step, did, m.screen, m.ranged, m.marked, m.measure)
				}
			} else if m.sel < 0 || m.sel >= len(m.order) || (m.screen == overviewScreen && !m.tooSmall() && (m.sel < m.top || m.sel >= m.top+max(m.geometry.Cells.Y, 1))) {
				t.Fatalf("step %d, %s: row %d of %d is selected, and the rows are from %d in %v", step, did, m.sel, len(m.order), m.top, m.geometry.Cells)
			}
			if m.boxed() {
				if m.byChangeColoured() && (len(m.bins) != len(m.boxes) || len(m.changes) != len(m.boxes) || len(m.was) != len(m.boxes)) {
					t.Fatalf("step %d, %s: %d boxes of a comparison with %d steps of change", step, did, len(m.boxes), len(m.bins))
				}
				if m.screen == tableScreen && m.diff && len(m.others) != len(m.funcs) {
					t.Fatalf("step %d, %s: %d rows of a comparison with %d of the other side", step, did, len(m.funcs), len(m.others))
				}
				if len(m.boxSelf) != 0 && len(m.boxSelf) != len(m.boxes) {
					t.Fatalf("step %d, %s: %d boxes and the own times of %d", step, did, len(m.boxes), len(m.boxSelf))
				}
				if m.selBox < -1 || m.selBox >= len(m.boxes) || (m.selBox >= 0 && (m.selX < m.boxes[m.selBox].Start || m.selX >= m.boxes[m.selBox].End)) {
					t.Fatalf("step %d, %s: box %d of %d is selected, from the time %d", step, did, m.selBox, len(m.boxes), m.selX)
				}
			}
		}
		check(-1, "the first size")
		for i := 0; i+2 < len(ops) && i < 3*120; i += 3 {
			a, b := int(ops[i+1]), int(ops[i+2])
			var did string
			switch ops[i] % 10 {
			case 0:
				k := keys[a%len(keys)]
				did = "key " + k
				press(m, k)
			case 1:
				did = "resize"
				send(tea.WindowSizeMsg{Width: a, Height: b})
			case 2:
				did = "move"
				send(tea.MouseMotionMsg{X: a, Y: b, Button: []tea.MouseButton{tea.MouseNone, tea.MouseNone, tea.MouseRight}[b%3]})
			case 3:
				did = "press"
				send(tea.MouseClickMsg{X: a, Y: b, Button: []tea.MouseButton{tea.MouseLeft, tea.MouseLeft, tea.MouseRight}[a%3], Mod: []tea.KeyMod{0, tea.ModAlt}[b%2]})
			case 4:
				did = "drag"
				send(tea.MouseMotionMsg{X: a, Y: b, Button: tea.MouseLeft})
			case 5:
				did = "release"
				send(tea.MouseReleaseMsg{X: a, Y: b, Button: tea.MouseLeft})
			case 6:
				did = "wheel"
				send(tea.MouseWheelMsg{X: a, Y: b, Button: []tea.MouseButton{tea.MouseWheelUp, tea.MouseWheelDown}[a%2]})
			case 7:
				did = "paste"
				send(tea.PasteMsg{Content: []string{"print\ner", "", "\x1b[2J", "世界", strings.Repeat("ab", 200)}[a%5]})
			case 8:
				did = "a late picture"
				send(frameMsg{request: m.request - uint64(a%3), geometry: m.geometry, screen: screen(b % 5), content: uint64(b % 3), top: a})
			default:
				did = "a picture"
				g := m.geometry
				pixels := view.Snap(g.Cells, g.Pixels)
				if v, err := view.Rows(m.win, -int64(m.top), g.Cells, pixels); err == nil && pixels.X > 0 && pixels.Y > 0 && m.screen != tableScreen {
					// The spans the render would make must be ones a view holds.
					for _, s := range m.spansFor(v) {
						if s.End <= s.Start || s.Start < v.X0 || s.Y > -int64(m.top) || int(s.Layer) >= len(m.shownPaint().Layers) {
							t.Fatalf("step %d: the span %+v for the view %+v", i/3, s, v)
						}
					}
					send(frameMsg{request: m.request, geometry: g, pixels: pixels, view: v, screen: m.screen, content: m.content, top: m.top,
						img: image.NewNRGBA(image.Rect(0, 0, pixels.X, pixels.Y))})
					for _, tx := range m.texts {
						if tx.Row < 0 || tx.Row >= g.Cells.Y || tx.Col < 0 || tx.Col+tx.Width > g.Cells.X || tx.Width < 1 || (tx.Width < minLabel && !tx.Selected) {
							t.Fatalf("step %d: the name %q is at row %d, cells %d to %d of %v", i/3, tx.S, tx.Row, tx.Col, tx.Col+tx.Width, g.Cells)
						}
					}
				}
			}
			check(i/3, did)
		}
	})
}
