// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

package ui

import (
	"context"
	"errors"
	"fmt"
	"image"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"nimbleterminal.dev/ntconsole"
	"nimbleterminal.dev/ntconsole/teaconsole"
	"nimbleterminal.dev/ntpicture"
	"nimbleterminal.dev/ntspanmap"

	"nimbleterminal.dev/flamingo/internal/profile"
	"nimbleterminal.dev/flamingo/internal/view"
)

// ErrNoSamples is what New returns for a profile in which no thread has a
// sample.
var ErrNoSamples = errors.New("the profile has no samples")

// errNoPicture is what a render that returned nothing is reported as.
var errNoPicture = errors.New("the render returned no picture")

// The screen, top to bottom: the title, the line that says what is under the
// mouse, the whole legend when it is asked for, the picture with a gutter on
// its left, and the keys.
const (
	headerRows = 2 // without the whole legend
	helpRows   = 1
	// gutterWidth is the most cells the threads' names left of the picture
	// have, and minGutterTerminal the narrowest terminal that has them. A
	// narrower one has markGutter cells there, for the selection's mark.
	gutterWidth       = 18
	minGutterTerminal = 60
	markGutter        = 2
	// minPictureRows is what the whole legend leaves the picture.
	minPictureRows = 4
)

// screen is which of the screens is shown.
type screen int

const (
	overviewScreen screen = iota // every thread over time
	flameScreen                  // one thread's flame chart
)

// place is a screen and where it is at: what is shown now, and what Esc
// goes back to. The model's own is the screen in view.
type place struct {
	// The screen, the window on screen and the first row. The window is
	// of time, on the overview and a flame chart.
	screen screen
	win    view.Window
	top    int
	// A picture of boxes: on a flame chart its thread, an index into
	// p.Threads, and the thread's boxes. One box is selected, an index
	// into boxes or -1 for none, with the x in it that a move to another
	// depth looks at.
	thread int
	boxes  []profile.Box
	selBox int
	selX   uint64
	// content names the boxes: a picture of other boxes is not this
	// screen's.
	content uint64

	// A merged screen: what it is of, and how many times that had been
	// added up when the screen was made from it. extent is all of what a
	// merged picture has across, in the units of its time.
	of     *merged
	made   int
	extent view.Window
	// boxSelf is each box's own time, or noSelf, on a merged picture.
	boxSelf []uint64
	// Of two profiles compared: for each box of the merged graph the step
	// of its change, the change, and the same stack's weight on the other
	// side; and for each row of the table the function's weight on the
	// other side.
	bins    []uint8
	changes []float64
	was     []uint64
	others  []profile.FuncWeight
	// The merged graph: the windows that Esc zooms back out to, and
	// whether it is inverted.
	zooms    []view.Window
	inverted bool
	// A function's callers and callees: the function, and its row.
	fn  profile.FuncID
	mid int32
	// The table: its rows, the selected one, and their order.
	funcs  []profile.FuncWeight
	row    int
	sortBy int
}

// frameMsg carries one rendered picture back to the event loop, with the
// request it was rendered for and what it shows.
type frameMsg struct {
	request  uint64
	geometry ntpicture.RasterGeometry
	// pixels is the picture's size: the geometry's, with a whole number
	// of pixel rows for each terminal row.
	pixels image.Point
	view   ntspanmap.View
	// What the picture is of: the screen, its boxes if it is one of
	// boxes, the first row.
	screen  screen
	content uint64
	top     int
	scene   *view.Scene
	img     *image.NRGBA
	err     error
	// fatal is set when err is that there is no scene to draw with: no
	// GPU. No later render can do better.
	fatal bool
}

// frame is the picture on screen: what was asked for, and what it shows.
// What is under the mouse, and where names go, is read from this, not from
// what the model has asked for since, which may not have arrived.
type frame struct {
	request  uint64
	geometry ntpicture.RasterGeometry
	pixels   image.Point
	view     ntspanmap.View
	screen   screen
	content  uint64
	top      int
}

// Model is the program: a Bubble Tea model.
type Model struct {
	// The profile, and what the pictures are made from.
	name     string
	p        *profile.Profile
	runs     [][]profile.Run // each thread's
	grouping *profile.Grouping
	paint    Paint
	bars     [][]profile.Bar // each thread's, under the search
	order    []int           // the overview's rows: threads, busiest first
	whole    view.Window
	// covered is the time each thread's runs cover, and busy how much of
	// it is outside the waiting group.
	covered, busy []uint64
	// loaded is how long reading the file took, shown until touched.
	loaded  time.Duration
	touched bool

	// What is shown, and the screens that Esc goes back through, the last
	// first. Whether waiting is shown is the same on all of them.
	place
	back        []place
	contents    uint64 // how many sets of boxes there have been
	hideWaiting bool
	// texts is the names written over the picture on screen.
	texts []view.Text

	// The selection, which the keys move: on the overview a row, an index
	// into order, and on a picture of boxes a box (place).
	sel int
	// What a merged view is of, beside the screen it is opened from: a
	// range of time, when one is marked, and the threads that are marked,
	// by their index in p.Threads. With none marked it is every thread.
	ranged               bool
	rangeStart, rangeEnd uint64
	marks                []bool
	marked               int
	// A drag that marks a range: the time of the cell it began in, and
	// whether the pointer has left that cell.
	marking    bool
	markFrom   [2]uint64
	markedMove bool
	// The module whose functions stay lit while the rest are dimmed: its
	// path, which functions are in it, by FuncID, and whether it is on.
	module    string
	inModule  []bool
	moduleOff bool
	// measure is which of an untimed profile's measures is shown, an index
	// into p.Measures.
	measure int
	// diff is whether the profile is two, compared (NewCompared): its
	// measures are before's and after's. changePaint draws a change.
	diff        bool
	changePaint Paint
	// save writes a file where the person can find it, and says where,
	// when the program has been given a way to. note is what the last
	// export said, which the title shows until the next key.
	save func(name string, data []byte) (string, error)
	note string
	// keyed is whether a key moved the selection since the mouse last
	// moved: then the line under the title is the selection's.
	keyed bool
	// help is whether the keys are listed over the picture.
	help bool

	// The search: what both pictures dim everything but, the share of the
	// sampled time it has, and the line it is typed on while searching.
	match       *profile.Match
	searchShare float64
	searching   bool
	input       *ntconsole.Editor
	// What n and N step through: the overview's matches, made when first
	// asked for, with the one last gone to, or -1; and the open thread's
	// boxes that match.
	hits        []hit
	hitsMade    bool
	hit         int
	boxHits     []int
	boxHitsMade bool

	// A drag: while the left button is held down on the picture, the
	// window follows the pointer from where each was at the press.
	dragging  bool
	dragFrom  int         // the picture's cell the button went down in
	dragRow   int         // and its row
	dragWin   view.Window // the window then
	dragMoved bool        // whether the pointer has left that cell's column
	// now is the clock, which a test replaces, and wheeled when the last
	// wheel event came.
	now     func() time.Time
	wheeled time.Time

	session *ntpicture.TerminalSession
	pic     *ntpicture.Picture

	width, height int
	// gutter is the columns left of the picture, the widest of what is
	// written there and a space: the threads' names on the overview, none
	// in a narrow terminal, and the depths on a flame chart.
	gutter int
	// nameWidth is the cells of the longest thread name and id.
	nameWidth int
	// wholeLegend is whether the legend has lines of its own under the
	// detail line, and legendLines how many it has of them.
	wholeLegend bool
	legendLines int
	// picCols and picRows are the size the picture was last given.
	picCols, picRows int
	geometry         ntpicture.RasterGeometry

	// The producer. request names what should be on screen; any change
	// increments it. One render runs at a time, off the event loop, and on
	// is the last one that arrived for what was then asked for.
	scene    *view.Scene
	request  uint64
	on       *frame
	inflight bool
	// err is why the request failed did not draw. The next request is
	// tried all the same. fatal is why nothing can be drawn at all.
	err    error
	failed uint64
	fatal  error

	// The cell the mouse is over, and what is under it in the picture on
	// screen.
	mouse    image.Point
	hasMouse bool
	hover    string
	// hoverGroup is the group of what is under the mouse, or noGroup.
	hoverGroup profile.GroupID
}

// noGroup is the group of nothing.
const noGroup profile.GroupID = -1

// New returns the program for a profile, whose file is called name.
func New(p *profile.Profile, name string) (*Model, error) { return newModel(p, name, false) }

func newModel(p *profile.Profile, name string, diff bool) (*Model, error) {
	m := &Model{name: name, p: p, diff: diff, changePaint: diffPaint(), runs: make([][]profile.Run, len(p.Threads)), request: 1, now: time.Now, input: newInput(), hoverGroup: noGroup, hit: -1}
	m.selBox = -1
	m.marks = make([]bool, len(p.Threads))
	if !p.Timed() {
		if err := m.untimed(); err != nil {
			return nil, err
		}
		m.picture()
		return m, nil
	}
	x0, x1 := ^uint64(0), uint64(0)
	for i := range p.Threads {
		m.runs[i] = p.Runs(i)
		if n := len(m.runs[i]); n > 0 {
			x0, x1 = min(x0, m.runs[i][0].Start), max(x1, m.runs[i][n-1].End)
			m.order = append(m.order, i)
		}
	}
	if len(m.order) == 0 {
		return nil, ErrNoSamples
	}
	m.grouping = profile.NewGrouping(p, m.runs, MaxColoured)
	m.paint = NewPaint(len(m.grouping.Names))
	// The busiest threads first, and equally busy ones by their ids.
	busy := make([]uint64, len(p.Threads))
	m.covered, m.busy = make([]uint64, len(p.Threads)), busy
	for _, i := range m.order {
		busy[i] = profile.Busy(m.runs[i], p, m.grouping)
		for _, r := range m.runs[i] {
			m.covered[i] += r.End - r.Start
		}
	}
	sort.SliceStable(m.order, func(a, b int) bool {
		i, j := m.order[a], m.order[b]
		if busy[i] != busy[j] {
			return busy[i] > busy[j]
		}
		return p.Threads[i].TID < p.Threads[j].TID
	})
	m.whole = view.Whole(x0, x1)
	m.win = m.whole
	for _, i := range m.order {
		th := p.Threads[i]
		m.nameWidth = max(m.nameWidth, lipgloss.Width(th.Name)+1+len(strconv.FormatInt(th.TID, 10)))
	}
	m.rebar()
	m.picture()
	return m, nil
}

// picture makes the picture's place on screen.
func (m *Model) picture() {
	m.session = ntpicture.NewTerminalSession(ntpicture.TerminalOptions{})
	m.pic = ntpicture.New(ntpicture.Options{
		Session:  m.session,
		AutoMode: true,
		StableID: true,
		Render: ntpicture.Config{
			Fit:         ntpicture.FitFill,
			KittyMedium: ntpicture.KittyMediumSharedMemory,
			KittyFormat: ntpicture.KittyFormatZlib,
		},
	})
	m.geometry = m.pic.RasterGeometry()
}

// rebar makes every thread's bars again, under the search there is.
func (m *Model) rebar() {
	m.bars = make([][]profile.Bar, len(m.runs))
	for i := range m.runs {
		m.bars[i] = profile.BarsWhere(m.p, m.runs[i], m.grouping, m.litStack)
	}
}

// SetModule names the module that is the program's own: everything outside
// it is dimmed, until m is pressed. An empty path is no module.
func (m *Model) SetModule(path string) {
	m.inModule = profile.InModule(m.p, path)
	m.module = strings.TrimSuffix(strings.TrimSpace(path), "/")
	m.rebar()
	m.request++
}

// lit reports whether a function keeps its colour: it matches the search
// there is, and is in the module there is. What is not lit is dimmed.
func (m *Model) lit(f profile.FuncID) bool {
	return m.match.Func(f) && (m.moduleOff || m.inModule == nil || m.inModule[f])
}

// litStack is lit for a stretch of the overview, by its stack: a matching
// function is anywhere on the stack, and the function it ends in, which
// the stretch is coloured by, is in the module.
func (m *Model) litStack(s profile.StackID) bool {
	if !m.match.Stack(s) {
		return false
	}
	return m.moduleOff || m.inModule == nil || (s != profile.NoStack && m.inModule[m.p.Stacks[s].Func])
}

// Loaded tells the program how long reading the file took, which the title
// says until the first key.
func (m *Model) Loaded(d time.Duration) { m.loaded = d }

// Close frees the picture, the terminal session and the GPU.
func (m *Model) Close() {
	_ = m.pic.Close()
	m.session.Close()
	if m.scene != nil {
		m.scene.Close()
		m.scene = nil
	}
}

func (m *Model) Init() tea.Cmd { return m.pic.Init() }

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd
	switch v := msg.(type) {
	case tea.KeyPressMsg:
		m.touched = true
		switch k := v.String(); {
		case k == "ctrl+c", k == "q" && !m.searching:
			return m, tea.Sequence(m.pic.Close(), tea.Quit)
		case m.searching:
			m.searchInput(teaconsole.KeyFrom(v))
		case m.help:
			m.help = false // any key takes the list away, and does no more
		default:
			m.note = ""
			cmds = append(cmds, m.handleKey(v))
		}
	case tea.PasteMsg:
		if m.searching {
			m.searchInput(teaconsole.PasteFrom(v))
		}
	case tea.MouseWheelMsg:
		m.touched = true
		switch v.Button {
		case tea.MouseWheelUp:
			m.wheel(true)
		case tea.MouseWheelDown:
			m.wheel(false)
		}
	case tea.MouseMotionMsg:
		m.keyed = false
		m.pointAt(v.X-m.gutter, v.Y)
		if m.marking {
			m.markTo(v.X-m.gutter, v.Button)
		} else {
			m.drag(v.X-m.gutter, v.Button)
		}
	case tea.MouseClickMsg:
		m.touched = true
		m.pointAt(v.X-m.gutter, v.Y)
		if marks := v.Button == tea.MouseRight || (v.Button == tea.MouseLeft && v.Mod.Contains(tea.ModAlt)); marks {
			m.markFromCell(v.X-m.gutter, v.Y-m.headerRows())
		} else {
			m.grab(v.X-m.gutter, v.Y-m.headerRows(), v.Button)
			m.clickName(v.X, v.Y-m.headerRows(), v.Button)
		}
	case tea.MouseReleaseMsg:
		m.marking = false
		m.release()
	case tea.WindowSizeMsg:
		m.width, m.height = v.Width, v.Height
	case frameMsg:
		cmds = append(cmds, m.handleFrame(v))
	}
	// The terminal's size, the screen and the legend each change what room
	// the picture has.
	cmds = append(cmds, m.layout())
	cmds = append(cmds, m.pic.Update(msg))
	// A change of the picture's size or mode needs a picture of the new size.
	if g := m.pic.RasterGeometry(); g != m.geometry {
		m.geometry = g
		m.request++
	}
	// A taller picture, or another screen, may leave fewer rows to scroll.
	if top := min(m.top, m.maxTop()); top != m.top {
		m.top = top
		m.request++
	}
	// The selected thread, or row of the table, stays on screen: the rows
	// follow it.
	switch m.screen {
	case overviewScreen:
		m.rowsFollow(m.sel)
	case tableScreen:
		m.rowsFollow(m.row)
	}
	cmds = append(cmds, m.start())
	return m, tea.Batch(cmds...)
}

// headerRows is the lines above the picture: the title, the detail, the
// whole legend when it is asked for, and the range's ruler when a range is
// marked on a screen that has time across.
func (m *Model) headerRows() int { return headerRows + m.legendLines + m.rulerRows() }

// rulerRows is the lines the range's ruler has: one, on a screen of time
// with a range marked, in a terminal with room for it. A profile with no
// times has the line that says so in its place.
func (m *Model) rulerRows() int {
	if ((m.ranged && m.timed()) || !m.p.Timed()) && m.height > headerRows+helpRows+1 {
		return 1
	}
	return 0
}

// timed reports whether the screen has time across: the overview and a
// flame chart.
func (m *Model) timed() bool { return m.screen == overviewScreen || m.screen == flameScreen }

// layout gives the gutter and the whole legend their room, and the picture
// the rest, telling the picture when that has changed.
func (m *Model) layout() tea.Cmd {
	switch {
	case m.screen == tableScreen:
		m.gutter = 0
	case m.screen == sandwichScreen:
		// The rows are numbered from the function's: its callers below zero.
		m.gutter = len(strconv.Itoa(max(profile.Deepest(m.boxes)-1-int(m.mid), int(m.mid)+1, 0))) + 2
	case m.boxed():
		m.gutter = len(strconv.Itoa(max(profile.Deepest(m.boxes)-1, 0))) + 1
	case m.width >= minGutterTerminal:
		m.gutter = min(m.nameWidth, gutterWidth) + 1
	case m.width >= view.MinCols+markGutter:
		m.gutter = markGutter
	default:
		m.gutter = 0
	}
	m.legendLines = 0
	if m.wholeLegend {
		m.legendLines = min(len(m.legendWrapped(m.width)), max(m.height-headerRows-m.rulerRows()-helpRows-minPictureRows, 0))
	}
	cols, rows := max(0, m.width-m.gutter), max(0, m.height-m.headerRows()-helpRows)
	if m.width == 0 || (cols == m.picCols && rows == m.picRows) {
		return nil
	}
	m.picCols, m.picRows = cols, rows
	return m.pic.SetSize(cols, rows)
}

// rowCount is how many rows the screen has in all: threads, depths, or
// functions.
func (m *Model) rowCount() int {
	switch {
	case m.boxed():
		return m.depthsOnScreen()
	case m.screen == tableScreen:
		return len(m.funcs)
	}
	return len(m.order)
}

// pictureRows is how many rows are on screen at once: the picture's, less
// the table's headings.
func (m *Model) pictureRows() int {
	if m.screen == tableScreen {
		return m.tableRows()
	}
	return max(m.geometry.Cells.Y, 1)
}

// maxTop is the furthest the rows scroll: the last one on the bottom row of
// the picture.
func (m *Model) maxTop() int {
	return max(0, m.rowCount()-m.pictureRows())
}

// rowsFollow scrolls the rows no further than brings row onto the screen.
func (m *Model) rowsFollow(row int) {
	rows := m.pictureRows()
	top := m.top
	switch {
	case row < top:
		top = row
	case row >= top+rows:
		top = row - rows + 1
	}
	if top = max(top, 0); top != m.top {
		m.top = top
		m.request++
	}
}

// show makes w the window, and asks for a new picture if it changed, or if
// the last one asked for failed: a key that moves nothing then tries again.
func (m *Model) show(w view.Window) {
	if w != m.win || m.failed == m.request {
		m.win = w
		m.request++
	}
}

// style is the engine's style: the groups' colours, and in the overview
// waiting hidden or shown.
func (m *Model) style() ntspanmap.Style {
	return m.shownPaint().Style(m.hideWaiting && m.screen == overviewScreen)
}

// tooSmall reports whether the terminal has no room for a picture.
func (m *Model) tooSmall() bool {
	c := m.geometry.Cells
	return m.width > 0 && (c.X < view.MinCols || c.Y < 1)
}

// start launches a render of what should be on screen, unless that is there
// already, was tried and failed, a render is running, nothing can be drawn,
// or there is no picture area.
func (m *Model) start() tea.Cmd {
	g := m.geometry
	switch {
	case m.inflight, m.fatal != nil, g.Pixels.X <= 0, g.Pixels.Y <= 0, m.tooSmall(), m.screen == tableScreen:
		return nil // the table is text: it has no picture
	case m.on != nil && m.on.request == m.request, m.failed == m.request:
		return nil
	}
	pixels := view.Snap(g.Cells, g.Pixels)
	v, err := view.Rows(m.win, -int64(m.top), g.Cells, pixels)
	if err != nil {
		m.err, m.failed = err, m.request
		return nil
	}
	m.inflight = true
	f := frameMsg{request: m.request, geometry: g, pixels: pixels, view: v, screen: m.screen, content: m.content, top: m.top}
	// The spans are made for this view, one group to a column of it, so
	// every picture has its own: a scene's map takes its spans once, and
	// the scene makes a new one each time.
	sc, style, spans, layers := m.scene, m.style(), m.spansFor(v), m.shownPaint().Layers
	return func() tea.Msg {
		ctx := context.Background()
		if sc == nil {
			var err error
			if sc, err = view.NewScene(ctx, pixels); err != nil {
				f.err, f.fatal = err, true
				return f
			}
		}
		f.scene = sc
		if f.err = sc.SetSpans(spans, layers); f.err != nil {
			return f
		}
		f.img, f.err = sc.Render(ctx, pixels, v, style)
		return f
	}
}

// spansFor is the engine's spans of the screen there is, for the view v.
func (m *Model) spansFor(v ntspanmap.View) []ntspanmap.Span {
	if m.boxed() {
		// A box that is not lit is on its colour's dimmed twin. Where
		// boxes share a column, one that is lit is drawn before one that
		// is not, and on a graph coloured by change the largest change
		// before either.
		paint := m.shownPaint()
		return BoxSpans(m.boxes, v, func(i int) (uint16, uint8) {
			lit, rank := m.lit(m.boxes[i].Func), uint8(0)
			if lit {
				rank = 1
			}
			if m.byChangeColoured() && i < len(m.bins) {
				rank += 2 * binRank(m.bins[i])
			}
			return paint.Layer(m.boxGroup(i), !lit), rank
		})
	}
	return OverviewSpans(m.bars, m.order, m.grouping.Waiting, m.paint, v, m.hideWaiting)
}

// handleFrame takes a render's result. A picture for what is still asked
// for goes on screen. A failure of that is reported, and the request is not
// tried again; the next one is. A result for something no longer asked for
// is dropped: Update starts the render of what is asked for now. Only having
// no scene is final.
func (m *Model) handleFrame(f frameMsg) tea.Cmd {
	m.inflight = false
	if f.scene != nil {
		m.scene = f.scene
	}
	switch {
	case f.fatal:
		m.fatal = f.err
		return nil
	case f.request != m.request || f.geometry != m.geometry:
		return nil
	case f.err == nil && f.img == nil:
		// A render that gave neither a picture nor a reason has failed.
		f.err = errNoPicture
		fallthrough
	case f.err != nil:
		m.err, m.failed = f.err, f.request
		return nil
	}
	m.err = nil
	m.on = &frame{request: f.request, geometry: f.geometry, pixels: f.pixels, view: f.view, screen: f.screen, content: f.content, top: f.top}
	m.texts = m.names()
	// The mouse has not moved, but what is under it has changed.
	m.hover, m.hoverGroup = m.describe()
	return m.pic.SetImageImmutableFor(f.img, f.geometry)
}

// pointAt notes the terminal cell the mouse is over.
func (m *Model) pointAt(cellX, cellY int) {
	m.mouse, m.hasMouse = image.Pt(cellX, cellY), true
	m.hover, m.hoverGroup = m.describe()
}

// under returns the cell of the picture on screen that the mouse is over.
func (m *Model) under() (cellX, cellY int, ok bool) {
	if m.on == nil || !m.hasMouse {
		return 0, 0, false
	}
	cells := m.on.geometry.Cells
	cellX, cellY = m.mouse.X, m.mouse.Y-m.headerRows()
	if cellX < 0 || cellX >= cells.X || cellY < 0 || cellY >= cells.Y || m.on.pixels.X <= 0 || m.on.pixels.Y <= 0 {
		return 0, 0, false
	}
	return cellX, cellY, true
}

// describe says what the profile holds under the mouse, in the picture on
// screen, and its group.
func (m *Model) describe() (string, profile.GroupID) {
	cellX, cellY, ok := m.under()
	if !ok {
		return "", noGroup
	}
	x0, x1, _, _ := view.CellRect(m.on.view, cellX, cellY, m.on.geometry.Cells, m.on.pixels)
	switch {
	case m.on.screen != m.screen:
		// The picture on screen is of the screen just left.
		return "", noGroup
	case m.boxed():
		if m.on.content != m.content {
			return "", noGroup
		}
		return m.describeFlame(m.on.top+cellY, x0, x1)
	case m.screen == tableScreen:
		return "", noGroup
	}
	return m.describeOverview(m.on.top+cellY, x0, x1)
}

// status is the end of the title: why there is no picture, how long loading
// took, or the part of the profile that is shown.
func (m *Model) status() string {
	switch {
	case m.fatal != nil:
		return "error: " + m.fatal.Error()
	case m.err != nil && m.failed == m.request:
		return "error: " + m.err.Error()
	case !m.touched && m.loaded > 0:
		return "loaded in " + view.Clock(uint64(m.loaded))
	}
	var parts []string
	if m.note != "" {
		parts = append(parts, m.note)
	}
	if s := m.searchStatus(); s != "" {
		parts = append(parts, s)
	}
	if m.inModule != nil && !m.moduleOff {
		parts = append(parts, "outside "+m.module+" dimmed")
	}
	if !m.timed() {
		return strings.Join(parts, "  ") // a merged screen's title has said what it is of
	}
	if m.ranged {
		parts = append(parts, "range "+m.rangeText())
	}
	if m.marked > 0 {
		parts = append(parts, fmt.Sprintf("%d of %d threads marked", m.marked, len(m.order)))
	}
	if m.win != m.whole {
		parts = append(parts, "showing "+view.Clock(m.win.X0-m.whole.FileX0)+" to "+view.Clock(m.win.X0+m.win.Span-m.whole.FileX0))
	}
	return strings.Join(parts, "  ")
}

var (
	titleStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("13"))
	dimStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	nameStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("7"))
	// selectedStyle is how the gutter writes what is beside the selection.
	selectedStyle = lipgloss.NewStyle().Bold(true).Reverse(true)
)

// clip cuts s to width cells.
func clip(s string, width int) string {
	return ansi.Truncate(s, max(width, 0), "…")
}

func (m *Model) View() tea.View {
	if m.tooSmall() {
		v := tea.NewView(ansi.Truncate("flamingo: the terminal is too small", m.width, ""))
		v.AltScreen = true
		return v
	}
	subject := fmt.Sprintf("%d threads", len(m.order))
	if m.screen == flameScreen {
		th := m.p.Threads[m.thread]
		subject = fmt.Sprintf("thread %s %d", th.Name, th.TID)
	}
	subject += "  " + view.Clock(m.whole.Span)
	if !m.timed() {
		subject = m.mergedSubject()
	}
	title := titleStyle.Render("flamingo") + clip(fmt.Sprintf("  %s  %s  %s", m.name, subject, m.status()), m.width-len("flamingo"))

	// What is under the mouse on the left, or what is selected, with its
	// group in the group's colour, and the legend on the right, which
	// keeps its place whatever the detail says.
	detail, of := m.detail()
	group := ""
	if detail == "" {
		detail = "move the mouse over the picture to see what is there"
	} else if of != noGroup {
		group = "  " + m.legendItems()[of]
	}
	// The legend is beside it, as much as fits, unless it has lines of its
	// own below.
	legend, whole := "", ""
	if m.legendLines > 0 {
		whole = strings.Join(m.legendWrapped(m.width)[:m.legendLines], "\n") + "\n"
	} else {
		legend = m.legend(m.legendRoom())
	}
	room := m.width - lipgloss.Width(group)
	if legend != "" {
		room -= lipgloss.Width(legend) + 2
	}
	detailLine := dimStyle.Render(clip(detail, room)) + group
	if legend != "" {
		detailLine += strings.Repeat(" ", max(m.width-lipgloss.Width(detailLine)-lipgloss.Width(legend), 2)) + legend
	}
	detailLine = ansi.Truncate(detailLine, m.width, "")
	switch {
	case m.rulerRows() == 0:
	case m.diff:
		whole += dimStyle.Render(clip(m.comparedNote(), m.width)) + "\n"
	case !m.p.Timed():
		whole += dimStyle.Render(clip(m.untimedNote(), m.width)) + "\n"
	default:
		whole += m.ruler() + "\n"
	}

	cells := m.geometry.Cells
	texts := m.texts
	if m.help {
		texts = append(texts[:len(texts):len(texts)], m.helpTexts()...)
	}
	body := ""
	if m.screen == tableScreen {
		body = strings.Join(m.tableLines(cells.X, cells.Y), "\n")
	} else {
		body = view.Compose(m.pic, cells, texts)
	}
	if m.gutter > 0 {
		labels, selected := m.gutterLabels()
		rows := strings.Split(body, "\n")
		for r := range rows {
			label, style := "", dimStyle
			if r < len(labels) {
				label = labels[r]
			}
			if r == selected {
				style = selectedStyle
			}
			pad := strings.Repeat(" ", max(m.gutter-1-lipgloss.Width(label), 0))
			rows[r] = style.Render(pad+label) + m.markCell(r) + rows[r]
		}
		body = strings.Join(rows, "\n")
	}
	last := dimStyle.Render(clip(m.helpLine(m.width), m.width))
	if m.searching {
		last = m.searchLine(m.width)
	}
	v := tea.NewView(title + "\n" + detailLine + "\n" + whole + body + "\n" + last)
	v.AltScreen = true
	v.MouseMode = tea.MouseModeAllMotion
	return v
}

// legendRoom is the cells the legend may take: a little over half the line,
// so that what is under the mouse has the rest.
func (m *Model) legendRoom() int { return m.width * 55 / 100 }

// legend names the groups beside their colours, in at most width cells:
// waiting first, then as many of the rest as fit, and how many more there
// are, with the key that shows them. A group that is hidden is struck
// through.
func (m *Model) legend(width int) string {
	entries := m.legendItems()
	// The most groups that fit, with the count of the rest after them.
	for n := len(entries); n > 0; n-- {
		legend := strings.Join(entries[:n], "  ")
		if n < len(entries) {
			legend += dimStyle.Render(fmt.Sprintf("  +%d more (g)", len(entries)-n))
		}
		if lipgloss.Width(legend) <= width {
			return legend
		}
	}
	return ""
}

// legendWrapped is the whole legend, every group, as lines of at most width
// cells.
func (m *Model) legendWrapped(width int) []string {
	var lines []string
	line, used := "", 0
	for _, entry := range m.legendItems() {
		w := lipgloss.Width(entry)
		if used > 0 && used+2+w > width {
			lines = append(lines, line)
			line, used = "", 0
		}
		if used > 0 {
			line += "  "
			used += 2
		}
		line += clip(entry, width)
		used += min(w, width)
	}
	if used > 0 {
		lines = append(lines, line)
	}
	return lines
}

// legendSwatch is a square of a group's colour.
func (m *Model) legendSwatch(g profile.GroupID) string {
	return swatch(m.paint.Colors[g])
}

// swatch is a square of a colour.
func swatch(c [4]uint8) string {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(fmt.Sprintf("#%02x%02x%02x", c[0], c[1], c[2]))).Render("■")
}

// legendEntry is a group's name beside a swatch of its colour. Waiting is
// struck through where it is hidden: everywhere but on a flame chart.
func (m *Model) legendEntry(g profile.GroupID) string {
	label := nameStyle
	if m.hideWaiting && g == m.grouping.Waiting && m.screen != flameScreen {
		label = label.Strikethrough(true).Faint(true)
	}
	return m.legendSwatch(g) + " " + label.Render(m.grouping.Names[g])
}

// shownTop is the first row of the picture on screen, or with none yet, of
// the one asked for.
func (m *Model) shownTop() int {
	if m.on != nil {
		return m.on.top
	}
	return m.top
}

// gutterLabels is what is written left of each row of the picture on
// screen, and which of those rows the selection is on, or -1.
func (m *Model) gutterLabels() (labels []string, selected int) {
	top := m.shownTop()
	switch {
	case m.boxed():
		return m.flameLabels(top)
	case m.screen == tableScreen:
		return nil, -1
	}
	return m.overviewLabels(top), m.sel - top
}

// detail is the line under the title: what is under the mouse, or, where the
// mouse is over nothing or a key has moved the selection since it moved,
// what is selected. With it is the group of what it describes, or noGroup.
func (m *Model) detail() (string, profile.GroupID) {
	if m.hover != "" && !m.keyed {
		return m.hover, m.hoverGroup
	}
	if s, g := m.describeSelection(); s != "" {
		return s, g
	}
	return m.hover, m.hoverGroup
}

// describeSelection says what is selected on the screen there is.
func (m *Model) describeSelection() (string, profile.GroupID) {
	switch {
	case m.boxed():
		if m.selBox < 0 {
			if m.screen != flameScreen {
				return "nothing was sampled in this selection", noGroup
			}
			return "", noGroup
		}
		return m.describeBox(m.selBox)
	case m.screen == tableScreen:
		if m.row >= len(m.funcs) {
			return "nothing was sampled in this selection", noGroup
		}
		r := m.funcs[m.row]
		f := m.p.Funcs[r.Func]
		where := ""
		if f.File != "" {
			where = "  " + f.File
		}
		return fmt.Sprintf("%s%s  self %s  total %s", f.Name, where, m.amount(r.Self), m.amount(r.Total)), m.grouping.Of[r.Func]
	}
	thread := m.order[m.sel]
	th := m.p.Threads[thread]
	s := fmt.Sprintf("thread %s %d  sampled %s  %s %s", th.Name, th.TID,
		view.Clock(m.covered[thread]), m.grouping.WaitingLabel(), view.Clock(m.covered[thread]-m.busy[thread]))
	// What else the profile measured of it, over all of its time.
	for _, state := range []struct {
		name      string
		stretches []profile.Stretch
	}{{"has GIL", th.HasGIL}, {"waiting for GIL", th.WaitingForGIL}, {"GC collecting", th.Collecting}} {
		if len(state.stretches) > 0 {
			s += "  " + state.name + " " + view.Clock(profile.Overlap(state.stretches, 0, math.MaxUint64))
		}
	}
	return s, noGroup
}

// legendItems is the legend of the picture in view, an entry for each
// colour it has: the groups, or on a graph coloured by change the steps of
// a change.
func (m *Model) legendItems() []string {
	if m.byChangeColoured() {
		items := make([]string, len(diffBins))
		for i, b := range diffBins {
			items[i] = swatch(m.changePaint.Colors[i]) + " " + nameStyle.Render(b.label)
		}
		return items
	}
	items := make([]string, len(m.grouping.Names))
	for g := range items {
		items[g] = m.legendEntry(profile.GroupID(g))
	}
	return items
}
