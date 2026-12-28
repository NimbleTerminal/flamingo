// Command labelprobe is a throwaway: it draws a few boxes on the GPU and
// writes their names over the picture, to see by eye that text sits inside
// its box and leaves the picture around it alone. It goes when the real
// program draws names.
package main

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"os"

	tea "charm.land/bubbletea/v2"
	"nimbleterminal.dev/ntpicture"
	"nimbleterminal.dev/ntspanmap"

	"flamingo/internal/view"
)

type box struct {
	view.Rect
	name  string
	group int
}

var boxes = []box{
	{view.Rect{X0: 0, X1: 1_000_000, Y: 0}, "main.main", 0},
	{view.Rect{X0: 0, X1: 600_000, Y: -1}, "printer.(*printer).expr", 1},
	{view.Rect{X0: 600_000, X1: 1_000_000, Y: -1}, "runtime.mallocgc", 2},
	{view.Rect{X0: 0, X1: 200_000, Y: -2}, "parser.(*parser).parseFile", 1},
	{view.Rect{X0: 200_000, X1: 260_000, Y: -2}, "short", 0},
	{view.Rect{X0: 260_000, X1: 275_000, Y: -2}, "tiny", 2},
	{view.Rect{X0: 400_000, X1: 900_000, Y: -2}, "runtime.futex", 2},
	{view.Rect{X0: 100_000, X1: 150_000, Y: -4}, "deeper.one", 0},
}

var colors = [][4]uint8{{230, 120, 60, 255}, {90, 190, 110, 255}, {90, 140, 230, 255}}

type frameMsg struct {
	geometry ntpicture.RasterGeometry
	view     ntspanmap.View
	scene    *view.Scene
	img      *image.NRGBA
	err      error
}

type model struct {
	session  *ntpicture.TerminalSession
	pic      *ntpicture.Picture
	geometry ntpicture.RasterGeometry
	scene    *view.Scene
	on       *frameMsg
	inflight bool
	err      error
	zoomed   bool
}

func (m *model) Init() tea.Cmd { return m.pic.Init() }

func (m *model) window() view.Window {
	w := view.Whole(0, 1_000_000)
	if m.zoomed {
		w = w.Zoom(true)
	}
	return w
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd
	switch v := msg.(type) {
	case tea.KeyPressMsg:
		switch v.String() {
		case "q", "ctrl+c":
			return m, tea.Sequence(m.pic.Close(), tea.Quit)
		case "z":
			m.zoomed = !m.zoomed
			m.on = nil
		}
	case tea.WindowSizeMsg:
		cmds = append(cmds, m.pic.SetSize(v.Width, max(0, v.Height-2)))
	case frameMsg:
		m.inflight = false
		if v.scene != nil {
			m.scene = v.scene
		}
		switch {
		case v.err != nil:
			m.err = v.err
		case v.geometry == m.geometry:
			m.on = &v
			cmds = append(cmds, m.pic.SetImageImmutableFor(v.img, v.geometry))
		}
	}
	cmds = append(cmds, m.pic.Update(msg))
	if g := m.pic.RasterGeometry(); g != m.geometry {
		m.geometry, m.on = g, nil
	}
	cmds = append(cmds, m.start())
	return m, tea.Batch(cmds...)
}

func (m *model) start() tea.Cmd {
	g := m.geometry
	if m.inflight || m.err != nil || m.on != nil || g.Pixels.X <= 0 || g.Pixels.Y <= 0 {
		return nil
	}
	v, err := view.Rows(m.window(), 0, g.Cells, g.Pixels)
	if err != nil {
		m.err = err
		return nil
	}
	m.inflight = true
	sc := m.scene
	return func() tea.Msg {
		ctx := context.Background()
		if sc == nil {
			var err error
			if sc, err = view.NewScene(ctx, g.Pixels); err != nil {
				return frameMsg{err: err}
			}
			spans := make([]ntspanmap.Span, len(boxes))
			for i, b := range boxes {
				spans[i] = ntspanmap.Span{Start: b.X0, End: b.X1, Y: b.Y, Size: 1, Layer: uint16(b.group)}
			}
			if err := sc.SetSpans(spans, []ntspanmap.LayerSpec{{Group: 0}, {Group: 1}, {Group: 2}}); err != nil {
				return frameMsg{scene: sc, err: err}
			}
		}
		img, err := sc.Render(ctx, g.Pixels, v, ntspanmap.Style{Mode: ntspanmap.ModeOverlay, Colors: colors})
		return frameMsg{geometry: g, view: v, scene: sc, img: img, err: err}
	}
}

func (m *model) View() tea.View {
	head := fmt.Sprintf("labelprobe  %v cells  %v pixels  mode %v", m.geometry.Cells, m.geometry.Pixels, m.geometry.Mode)
	if m.err != nil {
		head += "  error: " + m.err.Error()
	}
	var texts []view.Text
	if m.on != nil {
		rects := make([]view.Rect, len(boxes))
		for i, b := range boxes {
			rects[i] = b.Rect
			rects[i].ID = i
		}
		for _, l := range view.Labels(rects, m.on.view, m.on.geometry.Cells, m.on.geometry.Pixels, 4) {
			b := boxes[l.ID]
			c := colors[b.group]
			texts = append(texts, view.Text{Label: l, S: b.name, Fg: color.Black, Bg: color.RGBA{c[0], c[1], c[2], 255}})
		}
	}
	body := view.Compose(m.pic, m.geometry.Cells, texts)
	v := tea.NewView(head + "\n" + body + "\nready: z zooms, q quits")
	v.AltScreen = true
	return v
}

func main() {
	m := &model{session: ntpicture.NewTerminalSession(ntpicture.TerminalOptions{})}
	m.pic = ntpicture.New(ntpicture.Options{
		Session: m.session, AutoMode: true, StableID: true,
		Render: ntpicture.Config{Fit: ntpicture.FitFill, KittyMedium: ntpicture.KittyMediumSharedMemory, KittyFormat: ntpicture.KittyFormatZlib},
	})
	m.geometry = m.pic.RasterGeometry()
	defer func() {
		_ = m.pic.Close()
		m.session.Close()
		if m.scene != nil {
			m.scene.Close()
		}
	}()
	if _, err := tea.NewProgram(m).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
