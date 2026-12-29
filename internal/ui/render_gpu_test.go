// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

//go:build webgpu

package ui

import (
	"image"
	"image/color"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// render runs the model's own render of what it asks for, on the GPU, and
// returns its result without delivering it. A render the model believes is
// running, whose command a test's Update threw away, is taken as lost.
func render(t *testing.T, m *Model) frameMsg {
	t.Helper()
	m.inflight = false
	cmd := m.start()
	if cmd == nil {
		t.Fatal("the model started no render")
	}
	f, ok := cmd().(frameMsg)
	if !ok {
		t.Fatal("the render's command did not return a frame")
	}
	if f.err != nil {
		t.Fatalf("the render failed: %v", f.err)
	}
	return f
}

// pixel is the picture's pixel in the middle of terminal row row at the
// time x. Without a terminal a cell is one pixel wide and two tall.
func pixel(f frameMsg, row int, x uint64) color.NRGBA {
	col := (x - f.view.X0) / f.view.CellWidth
	px := (int(col)*f.pixels.X + f.pixels.X/2) / f.view.W
	return f.img.NRGBAAt(px, row*f.pixels.Y/f.geometry.Cells.Y)
}

// The model's own render, through a change of screen, a picture that comes
// back after its screen was left, and a search: each picture is of the
// spans of what was asked for when it was started.
func TestTheModelsRenderDrawsWhatIsAskedFor(t *testing.T) {
	m, err := New(readProfile(t, "small.json"), "small.json")
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 13})
	main := m.grouping.Of[m.p.Stacks[m.p.Threads[0].Entries[0].Stack].Func]
	background := [4]uint8{backgroundColor[0], backgroundColor[1], backgroundColor[2], 255}
	check := func(what string, f frameMsg, row int, x uint64, want [4]uint8) {
		t.Helper()
		if got := pixel(f, row, x); !near(got, want) {
			t.Errorf("%s, row %d at %d ns: %v, want %v", what, row, x, got, want)
		}
	}

	// The overview: thread 0 works, thread 1 waits.
	f := render(t, m)
	if f.scene == nil || f.pixels != image.Pt(m.geometry.Cells.X, 2*m.geometry.Cells.Y) {
		t.Fatalf("the first frame has scene %v and %v pixels", f.scene, f.pixels)
	}
	check("overview", f, 0, 2500_000, m.paint.Colors[main])
	check("overview", f, 1, 5*ms, m.paint.Colors[m.grouping.Waiting])
	check("overview", f, 1, 20*ms, background)
	m.Update(f)
	if m.scene != f.scene || m.on == nil || m.on.screen != overviewScreen {
		t.Fatal("the frame was not taken")
	}

	// Thread 0's flame chart, whose picture is held back.
	press(m, "enter")
	held := render(t, m)
	check("flame chart", held, 0, 2500_000, m.paint.Colors[main])
	check("flame chart", held, 1, 2500_000, background) // between the two main.work boxes
	check("flame chart", held, 1, 20*ms, background)    // where the overview has thread 1 and a hole

	// Esc, and then the flame chart's picture arrives: it is dropped, and
	// the next render is the overview again, of the same scene.
	press(m, "esc")
	on := m.on
	m.Update(held)
	if m.on != on {
		t.Fatal("the flame chart's picture was put on screen after Esc")
	}
	f = render(t, m)
	if f.scene != held.scene {
		t.Error("the render after a dropped frame made another scene")
	}
	check("overview again", f, 1, 5*ms, m.paint.Colors[m.grouping.Waiting])
	check("overview again", f, 0, 2500_000, m.paint.Colors[main])
	m.Update(f)

	// A search dims what does not match, in the next picture.
	search(m, "work")
	f = render(t, m)
	check("overview under a search", f, 0, 1*ms, m.paint.Colors[main])
	check("overview under a search", f, 0, 2500_000, m.paint.Colors[m.paint.Layer(main, true)])
	check("overview under a search", f, 1, 5*ms, m.paint.Colors[m.paint.Layer(m.grouping.Waiting, true)])
	m.Update(f)

	// The flame chart under it, and with waiting hidden on the overview.
	press(m, "enter")
	f = render(t, m)
	check("flame chart under a search", f, 0, 2500_000, m.paint.Colors[m.paint.Layer(main, true)])
	check("flame chart under a search", f, 1, 1*ms, m.paint.Colors[main])
	m.Update(f)
	if len(m.texts) == 0 || m.on.screen != flameScreen {
		t.Errorf("the flame chart's frame left %d names and screen %d", len(m.texts), m.on.screen)
	}
	press(m, "esc", "w")
	f = render(t, m)
	check("overview with waiting hidden", f, 1, 5*ms, background)
	check("overview with waiting hidden", f, 0, 1*ms, m.paint.Colors[main])

	// A smaller terminal: the scene draws at the new size.
	m.Update(f)
	m.Update(tea.WindowSizeMsg{Width: 70, Height: 9})
	f = render(t, m)
	if f.pixels != image.Pt(m.geometry.Cells.X, 2*m.geometry.Cells.Y) || f.img.Rect.Size() != f.pixels {
		t.Errorf("after a resize the frame is %v pixels and its picture %v", f.pixels, f.img.Rect.Size())
	}
	check("after a resize", f, 0, 1*ms, m.paint.Colors[main])
}

// The merged graph goes through the same render: a box is in its group's
// colour and as wide as its share of the selection, and there is nothing
// below a box that calls nothing. A search dims the rest, and without
// waiting the picture is of what is left.
func TestTheMergedGraphIsDrawn(t *testing.T) {
	m, err := New(readProfile(t, "small.json"), "small.json")
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 13})
	m.Update(render(t, m))
	main, waiting := m.grouping.Of[m.p.Stacks[m.p.Threads[0].Entries[0].Stack].Func], m.grouping.Waiting
	background := [4]uint8{backgroundColor[0], backgroundColor[1], backgroundColor[2], 255}
	check := func(what string, f frameMsg, row int, x uint64, want [4]uint8) {
		t.Helper()
		if got := pixel(f, row, x); !near(got, want) {
			t.Errorf("%s, row %d at %d ns of the selection: %v, want %v", what, row, x, got, want)
		}
	}

	// Of 12 ms: runtime.futex for 7, then main.main for 5 with main.work
	// under its first 4.
	press(m, "f")
	f := render(t, m)
	check("the graph", f, 0, 3*ms, m.paint.Colors[waiting])
	check("the graph", f, 0, 9*ms, m.paint.Colors[main])
	check("the graph", f, 1, 9*ms, m.paint.Colors[main])
	check("the graph", f, 1, 3*ms, background)
	check("the graph", f, 1, 11*ms+ms/2, background)
	check("the graph", f, 2, 9*ms, background)
	m.Update(f)
	if m.on.screen != graphScreen || len(m.texts) != 3 {
		t.Errorf("the graph's frame left screen %d and the names %v", m.on.screen, texts(m))
	}

	search(m, "work")
	f = render(t, m)
	check("under a search", f, 0, 3*ms, m.paint.Colors[m.paint.Layer(waiting, true)])
	check("under a search", f, 0, 9*ms, m.paint.Colors[m.paint.Layer(main, true)])
	check("under a search", f, 1, 9*ms, m.paint.Colors[main])
	m.Update(f)

	// Without waiting it is main's 5 ms, and zoomed into main.work its 4.
	press(m, "w")
	f = render(t, m)
	check("without waiting", f, 0, 4*ms+ms/2, m.paint.Colors[m.paint.Layer(main, true)])
	check("without waiting", f, 1, 2*ms, m.paint.Colors[main])
	check("without waiting", f, 1, 4*ms+ms/2, background)
	m.Update(f)
	press(m, "down", "enter")
	f = render(t, m)
	check("zoomed", f, 1, 3*ms+ms*9/10, m.paint.Colors[main])
	m.Update(f)

	// A function's callers and callees, and back on the overview.
	press(m, "c")
	f = render(t, m)
	check("main.work's callers", f, 0, 2*ms, m.paint.Colors[m.paint.Layer(main, true)])
	check("main.work", f, 1, 2*ms, m.paint.Colors[main])
	check("main.work's callees", f, 2, 2*ms, background)
	m.Update(f)
	press(m, "esc", "esc", "esc")
	f = render(t, m)
	check("the overview again", f, 0, 1*ms, m.paint.Colors[main])
}

// Two profiles compared are drawn in the colours of the changes: each box
// in its step's, which the legend has.
func TestAComparisonIsDrawnInTheColoursOfItsChanges(t *testing.T) {
	m, err := NewCompared(foldedProfile(t, beforeStacks), foldedProfile(t, afterStacks), "before.folded", "after.folded")
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 16})
	f := render(t, m)
	step := func(label string) [4]uint8 {
		for i, b := range diffBins {
			if b.label == label {
				return m.changePaint.Colors[i]
			}
		}
		t.Fatalf("no step %q", label)
		return [4]uint8{}
	}
	// After's 200 samples: main over all of them, and under it work for
	// 150, parse for 40 and fresh for 10.
	for _, at := range []struct {
		row  int
		x    uint64
		want string
	}{{0, 100, "about the same"}, {1, 75, "+5 or more"}, {1, 170, "−5 or more"}, {1, 195, "a function the other side has not"}} {
		if got := pixel(f, at.row, at.x); !near(got, step(at.want)) {
			t.Errorf("row %d at %d samples is %v, want the colour of %q, %v", at.row, at.x, got, at.want, step(at.want))
		}
	}
}
