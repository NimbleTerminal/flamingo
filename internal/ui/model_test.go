// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

package ui

import (
	"errors"
	"image"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"nimbleterminal.dev/ntspanmap"

	"nimbleterminal.dev/flamingo/internal/ffprofile"
	"nimbleterminal.dev/flamingo/internal/profile"
	"nimbleterminal.dev/flamingo/internal/view"
)

// mustRead is a fixture's text.
func mustRead(name string) string {
	raw, err := os.ReadFile("../../testdata/" + name)
	if err != nil {
		panic(err)
	}
	return string(raw)
}

// readProfile reads a fixture, with pieces of its text replaced first:
// old, new, old, new.
func readProfile(t *testing.T, name string, replace ...string) *profile.Profile {
	t.Helper()
	raw, err := os.ReadFile("../../testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	for i := 0; i+1 < len(replace); i += 2 {
		if !strings.Contains(text, replace[i]) {
			t.Fatalf("%s has no %q", name, replace[i])
		}
		text = strings.Replace(text, replace[i], replace[i+1], 1)
	}
	p, err := ffprofile.Read(strings.NewReader(text))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// smallModel is the program on the small profile in a terminal of width by
// height cells, with its first picture on screen. Without a terminal the
// picture is glyphs: a cell is one pixel wide and two tall.
func smallModel(t *testing.T, width, height int, replace ...string) *Model {
	t.Helper()
	m, err := New(readProfile(t, "small.json", replace...), "small.json")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m.Close)
	m.Update(tea.WindowSizeMsg{Width: width, Height: height})
	arrive(t, m)
	return m
}

// arrive delivers the picture of what the model asks for, as a render of it
// would.
func arrive(t *testing.T, m *Model) {
	t.Helper()
	g := m.geometry
	pixels := view.Snap(g.Cells, g.Pixels)
	v, err := view.Rows(m.win, -int64(m.top), g.Cells, pixels)
	if err != nil {
		t.Fatal(err)
	}
	m.Update(frameMsg{
		request: m.request, geometry: g, pixels: pixels, view: v,
		screen: m.screen, thread: m.thread, top: m.top,
		img: image.NewNRGBA(image.Rect(0, 0, pixels.X, pixels.Y)),
	})
}

// spansNow is the engine's spans of what the model asks for, as its next
// render makes them.
func spansNow(t *testing.T, m *Model) []ntspanmap.Span {
	t.Helper()
	g := m.geometry
	pixels := view.Snap(g.Cells, g.Pixels)
	v, err := view.Rows(m.win, -int64(m.top), g.Cells, pixels)
	if err != nil {
		t.Fatal(err)
	}
	return m.spansFor(v)
}

func press(m *Model, keys ...string) (cmds []tea.Cmd) {
	special := map[string]rune{
		"up": tea.KeyUp, "down": tea.KeyDown, "left": tea.KeyLeft, "right": tea.KeyRight,
		"pgup": tea.KeyPgUp, "pgdown": tea.KeyPgDown, "enter": tea.KeyEnter, "esc": tea.KeyEscape, "backspace": tea.KeyBackspace,
	}
	for _, k := range keys {
		msg := tea.KeyPressMsg{Code: []rune(k)[0], Text: k}
		if code, ok := special[k]; ok {
			msg = tea.KeyPressMsg{Code: code}
		}
		_, cmd := m.Update(msg)
		cmds = append(cmds, cmd)
	}
	return cmds
}

// quits reports whether a command, run to its end, asks the program to quit.
func quits(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	msg := cmd()
	if _, ok := msg.(tea.QuitMsg); ok {
		return true
	}
	if v := reflect.ValueOf(msg); v.IsValid() && v.Kind() == reflect.Slice {
		for i := range v.Len() {
			if c, ok := v.Index(i).Interface().(tea.Cmd); ok && quits(c) {
				return true
			}
		}
	}
	return false
}

// cellAt is the picture's cell, on screen, that shows the time x.
func cellAt(t *testing.T, m *Model, x uint64) int {
	t.Helper()
	for c := range m.on.geometry.Cells.X {
		if x0, x1, _, _ := view.CellRect(m.on.view, c, 0, m.on.geometry.Cells, m.on.pixels); x >= x0 && x < x1 {
			return c
		}
	}
	t.Fatalf("no cell of the picture shows x %d", x)
	return 0
}

// over moves the mouse to the picture's row row at the time x and returns
// what is said to be under it.
func over(t *testing.T, m *Model, row int, x uint64) string {
	t.Helper()
	m.Update(tea.MouseMotionMsg{X: m.gutter + cellAt(t, m, x), Y: m.headerRows() + row})
	return m.hover
}

func lines(m *Model) []string { return strings.Split(ansi.Strip(m.View().Content), "\n") }

func TestNewOrdersThreadsByBusyTimeAndDropsEmptyOnes(t *testing.T) {
	m, err := New(readProfile(t, "small.json"), "small.json")
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	if !reflect.DeepEqual(m.order, []int{0, 1}) {
		t.Errorf("order %v, want thread 0 (5 ms busy), then thread 1 (waiting only), and not the empty thread 2", m.order)
	}
	if m.win != view.Whole(0, 41*ms) || m.screen != overviewScreen || m.top != 0 {
		t.Errorf("it starts at %+v on screen %d from row %d, want the whole 41 ms of the overview", m.win, m.screen, m.top)
	}
	// Equally busy threads are in the order of their ids.
	p := readProfile(t, "small.json", `"tid": 12`, `"tid": 5`, `"stack": [1, 1, 2, 3, 3]`, `"stack": []`, `"timeDeltas": [0, 1, 1, 1, 1]`, `"timeDeltas": []`, `"length": 5`, `"length": 0`)
	p.Threads = append(p.Threads, profile.Thread{TID: 3, Name: "also waiting", Entries: p.Threads[1].Entries})
	m2, err := New(p, "x")
	if err != nil {
		t.Fatal(err)
	}
	defer m2.Close()
	if !reflect.DeepEqual(m2.order, []int{3, 1}) {
		t.Errorf("order %v, want the two waiting threads by tid: thread 3 (tid 3), then thread 1 (tid 5)", m2.order)
	}
}

func TestNewRefusesAProfileWithNoSamples(t *testing.T) {
	p := readProfile(t, "small.json")
	for i := range p.Threads {
		p.Threads[i].Entries = nil
	}
	if _, err := New(p, "empty.json"); !errors.Is(err, ErrNoSamples) {
		t.Errorf("New of a profile with no samples: %v, want ErrNoSamples", err)
	}
	if _, err := New(&profile.Profile{Interval: 1}, "none.json"); !errors.Is(err, ErrNoSamples) {
		t.Errorf("New of a profile with no threads: %v, want ErrNoSamples", err)
	}
}

func TestTheScreenIsTheTerminalsHeight(t *testing.T) {
	m := smallModel(t, 100, 13)
	got := lines(m)
	if len(got) != 13 {
		t.Fatalf("the view has %d lines, want the terminal's 13", len(got))
	}
	if !strings.HasPrefix(got[0], "flamingo  small.json  2 threads  41.00 ms") {
		t.Errorf("title %q", got[0])
	}
	if !strings.Contains(got[1], "waiting (by name)") || !strings.Contains(got[1], "main") {
		t.Errorf("the line under the title %q has no legend with waiting (by name) and main", got[1])
	}
	if !strings.Contains(got[2], "main 11") || !strings.Contains(got[3], "worker 12") {
		t.Errorf("the picture's first rows %q and %q do not start with the threads' names and ids", got[2], got[3])
	}
	if !strings.Contains(got[12], "quit") {
		t.Errorf("the last line %q is not the keys", got[12])
	}
	for i, l := range got {
		if w := ansi.StringWidth(l); w > 100 {
			t.Errorf("line %d is %d cells wide in a terminal of 100", i, w)
		}
	}
	if v := m.View(); !v.AltScreen || v.MouseMode != tea.MouseModeAllMotion {
		t.Errorf("the view does not take the screen and the mouse: %+v", v)
	}
}

// A narrow terminal has no room for the threads' names.
func TestANarrowTerminalHasNoGutter(t *testing.T) {
	m := smallModel(t, 59, 13)
	if m.gutter != 0 || m.geometry.Cells.X != 59 {
		t.Errorf("gutter %d and a picture of %d cells in a terminal of 59, want none and 59", m.gutter, m.geometry.Cells.X)
	}
	// The gutter is as wide as the longest name and id, "worker 12", and a
	// space: the picture has the rest.
	if m = smallModel(t, 60, 13); m.gutter != 10 || m.geometry.Cells.X != 50 {
		t.Errorf("gutter %d and a picture of %d cells in a terminal of 60, want 10 and 50", m.gutter, m.geometry.Cells.X)
	}
	if got := lines(m); !strings.HasPrefix(got[2], "  main 11 ") || !strings.HasPrefix(got[3], "worker 12 ") {
		t.Errorf("the rows start %q and %q, want the names against the picture", got[2][:12], got[3][:12])
	}
	// A long name is cut, and the gutter is never wider than gutterWidth.
	long := smallModel(t, 100, 13, `"name": "worker"`, `"name": "a-thread-with-a-very-long-name"`)
	if long.gutter != gutterWidth+1 {
		t.Errorf("with a long thread name the gutter is %d, want %d", long.gutter, gutterWidth+1)
	}
	if got := lines(long)[3]; !strings.HasPrefix(got, "a-thread-with-… 12 ") {
		t.Errorf("the long name's row is %q, want it to start with the name cut and its id kept", got)
	}
}

// The flame chart's gutter holds depths, not names: it is as wide as the
// deepest depth's number, and the picture is wider for it.
func TestTheFlameChartsGutterIsAsWideAsItsDepths(t *testing.T) {
	m := smallModel(t, 100, 13)
	overview := m.geometry.Cells.X
	open(t, m, 0)
	if m.gutter != 2 || m.geometry.Cells.X != 98 {
		t.Errorf("on a flame chart two deep: gutter %d and a picture of %d cells, want 2 and 98", m.gutter, m.geometry.Cells.X)
	}
	if got := lines(m)[2]; !strings.HasPrefix(got, "0 ") {
		t.Errorf("the first row starts %q, want the depth 0 and the picture", got[:6])
	}
	// The mouse is read against the gutter there is.
	if got := over(t, m, 1, ms/2); !strings.Contains(got, "main.work") {
		t.Errorf("over main.work on the wider picture: %q", got)
	}
	press(m, "esc")
	if m.gutter != 10 || m.geometry.Cells.X != overview {
		t.Errorf("back on the overview: gutter %d and a picture of %d cells, want 10 and %d", m.gutter, m.geometry.Cells.X, overview)
	}
	// A narrow terminal still numbers the depths: the numbers are short.
	narrow := smallModel(t, 40, 13)
	open(t, narrow, 0)
	if narrow.gutter != 2 {
		t.Errorf("in a narrow terminal the flame chart's gutter is %d, want 2", narrow.gutter)
	}
	deep := deepModel(t, 300, 100, 13)
	open(t, deep, 0)
	if deep.gutter != 4 {
		t.Errorf("on a flame chart 300 deep the gutter is %d, want 4: three digits and a space", deep.gutter)
	}
}

// The keys are a line: in a terminal too narrow for all of them the ones
// that matter least go, and how to quit and how to search stay.
func TestTheKeysFitTheTerminal(t *testing.T) {
	for _, width := range []int{200, 100, 80, 60, 40, 24} {
		m := smallModel(t, width, 13)
		for _, flame := range []bool{false, true} {
			if flame {
				open(t, m, 0)
			}
			got := strings.TrimRight(lines(m)[12], " ")
			if w := ansi.StringWidth(got); w > width {
				t.Errorf("in %d cells the keys are %d wide: %q", width, w, got)
			}
			if !strings.HasSuffix(got, "q quit") || strings.Contains(got, "…") {
				t.Errorf("in %d cells the keys are %q, want whole keys, the last of them q quit", width, got)
			}
			if width >= 40 && !strings.Contains(got, "/ search") {
				t.Errorf("in %d cells the keys %q do not name the search", width, got)
			}
			if width >= 100 && (!strings.Contains(got, "g groups") || !strings.Contains(got, "+/- zoom") || flame != strings.Contains(got, "esc threads")) {
				t.Errorf("in %d cells, flame chart %v, the keys are %q", width, flame, got)
			}
		}
	}
}

// The legend has room for a few groups beside what is under the mouse, and
// says how many more there are and the key that shows them: g gives the
// legend lines of its own, as many as it needs, and g again takes them back.
func TestGShowsTheWholeLegend(t *testing.T) {
	m, err := New(readProfile(t, "chronon-slice.json"), "slice")
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 20})
	arrive(t, m)
	rows := m.geometry.Cells.Y
	if got := lines(m)[1]; !strings.Contains(got, "more (g)") {
		t.Errorf("the legend %q does not say which key shows the rest", got)
	}
	if got := lines(m)[19]; !strings.Contains(got, "g groups") {
		t.Errorf("the keys %q do not name g", got)
	}
	press(m, "g")
	got := lines(m)
	if len(got) != 20 {
		t.Fatalf("with the whole legend the view has %d lines, want the terminal's 20", len(got))
	}
	extra := m.headerRows() - headerRows
	if extra < 1 || m.geometry.Cells.Y != rows-extra {
		t.Fatalf("the legend took %d lines and the picture has %d rows, want the picture to give up as many as the legend takes of its %d", extra, m.geometry.Cells.Y, rows)
	}
	legend := strings.Join(got[headerRows:headerRows+extra], "\n")
	for _, name := range m.grouping.Names {
		if !strings.Contains(legend, "■ "+name) {
			t.Errorf("the whole legend does not name %q:\n%s", name, legend)
		}
	}
	if strings.Contains(got[1], "■") || strings.Contains(legend, "more") {
		t.Errorf("with the whole legend below, the line under the title still has one, or it still counts more: %q", got[1])
	}
	for i, l := range got {
		if w := ansi.StringWidth(l); w > 100 {
			t.Errorf("line %d is %d cells wide in a terminal of 100", i, w)
		}
	}
	// The picture is below the legend, and the mouse is read there.
	arrive(t, m)
	if !strings.Contains(got[headerRows+extra], "gofmt") {
		t.Errorf("the line after the legend %q is not the first thread's row", got[headerRows+extra])
	}
	if hover := over(t, m, 0, m.runs[m.order[0]][0].Start); !strings.Contains(hover, "thread gofmt") {
		t.Errorf("with the whole legend, over the first row: %q", hover)
	}
	// It stays through a thread's flame chart, and g takes it back.
	open(t, m, 0)
	if m.headerRows() != headerRows+extra {
		t.Errorf("on the flame chart the header is %d lines, want %d", m.headerRows(), headerRows+extra)
	}
	press(m, "g")
	if m.headerRows() != headerRows || !strings.Contains(lines(m)[1], "more (g)") {
		t.Errorf("after g again: a header of %d lines and %q", m.headerRows(), lines(m)[1])
	}
}

// In a short terminal the whole legend leaves the picture some rows.
func TestTheWholeLegendLeavesRoomForThePicture(t *testing.T) {
	m, err := New(readProfile(t, "chronon-slice.json"), "slice")
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	m.Update(tea.WindowSizeMsg{Width: 30, Height: 9})
	press(m, "g")
	if m.geometry.Cells.Y < 4 || len(lines(m)) != 9 {
		t.Errorf("in 30 by 9 with the whole legend: %d rows of picture in a view of %d lines, want at least 4 in 9", m.geometry.Cells.Y, len(lines(m)))
	}
	m.Update(tea.WindowSizeMsg{Width: 30, Height: 5})
	if m.tooSmall() || len(lines(m)) != 5 {
		t.Errorf("in 30 by 5: too small %v, %d lines", m.tooSmall(), len(lines(m)))
	}
}

func TestTheStatusSaysHowLongLoadingTookUntilAKey(t *testing.T) {
	m := smallModel(t, 100, 13)
	m.Loaded(1234 * time.Millisecond)
	if got := lines(m)[0]; !strings.Contains(got, "loaded in 1.234 s") {
		t.Errorf("title %q, want it to say loaded in 1.234 s", got)
	}
	press(m, "+")
	if got := lines(m)[0]; strings.Contains(got, "loaded in") {
		t.Errorf("after a key the title still says %q", got)
	}
}

func TestScrollStopsAtTheLastThread(t *testing.T) {
	m := smallModel(t, 100, 13) // 10 rows of picture, 2 threads
	request := m.request
	press(m, "down", "j", "pgdown")
	if m.top != 0 || m.request != request {
		t.Errorf("scrolling down two threads in ten rows: top %d, and a new picture asked for %v; want neither", m.top, m.request != request)
	}
	// Five threads in two rows of picture: the last is on the bottom row
	// at top 3.
	p := readProfile(t, "small.json")
	for i := range 3 {
		p.Threads = append(p.Threads, profile.Thread{TID: int64(100 + i), Name: "more", Entries: p.Threads[1].Entries})
	}
	m, err := New(p, "five")
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 5})
	arrive(t, m)
	press(m, "down")
	if m.top != 1 {
		t.Errorf("down: top %d, want 1", m.top)
	}
	press(m, "j", "j", "j", "j")
	if m.top != 3 {
		t.Errorf("down past the end: top %d, want 3", m.top)
	}
	press(m, "pgup")
	if m.top != 1 {
		t.Errorf("a screen up from 3 with two rows: top %d, want 1", m.top)
	}
	press(m, "k", "up", "up")
	if m.top != 0 {
		t.Errorf("up past the start: top %d, want 0", m.top)
	}
	press(m, "pgdown", "pgdown")
	if m.top != 3 {
		t.Errorf("two screens down: top %d, want 3", m.top)
	}
	// A taller terminal shows them all: nothing is left scrolled off.
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 20})
	if m.top != 0 {
		t.Errorf("after the terminal grew: top %d, want 0", m.top)
	}
}

func TestWHidesWaiting(t *testing.T) {
	m := smallModel(t, 100, 13)
	request := m.request
	press(m, "w")
	if !m.hideWaiting || m.request == request {
		t.Errorf("after w: waiting hidden %v, a new picture asked for %v; want both", m.hideWaiting, m.request != request)
	}
	if st := m.style(); st.Visible[0] {
		t.Error("after w the style still shows the waiting layer")
	}
	press(m, "w")
	if m.hideWaiting {
		t.Error("w twice left waiting hidden")
	}
}

func TestHoverNamesWhatIsUnderTheMouse(t *testing.T) {
	m := smallModel(t, 100, 13)
	got := over(t, m, 0, 1*ms/2)
	for _, want := range []string{"thread main 11", "main.work", "2 frames"} {
		if !strings.Contains(got, want) {
			t.Errorf("over thread 0 at 0.5 ms: %q, which has no %q", got, want)
		}
	}
	if got := over(t, m, 0, 2*ms+ms/2); !strings.Contains(got, "main.main") || !strings.Contains(got, "1 frame") || strings.Contains(got, "1 frames") {
		t.Errorf("over thread 0 at 2.5 ms: %q, want main.main and 1 frame", got)
	}
	if got := over(t, m, 1, 5*ms); !strings.Contains(got, "thread worker 12") || !strings.Contains(got, "runtime.futex") {
		t.Errorf("over thread 1 at 5 ms: %q", got)
	}
	// A hole, a row with no thread, and the lines around the picture.
	if got := over(t, m, 1, 20*ms); got != "" {
		t.Errorf("over thread 1 at 20 ms, where it was not sampled: %q, want nothing", got)
	}
	if got := over(t, m, 5, 1*ms); got != "" {
		t.Errorf("over a row below the last thread: %q, want nothing", got)
	}
	m.Update(tea.MouseMotionMsg{X: m.gutter + 3, Y: 0})
	if m.hover != "" {
		t.Errorf("over the title: %q, want nothing", m.hover)
	}
	m.Update(tea.MouseMotionMsg{X: 2, Y: headerRows})
	if m.hover != "" {
		t.Errorf("over the threads' names: %q, want nothing", m.hover)
	}
}

func TestHoverOverASampleWithNoStackSaysSo(t *testing.T) {
	m := smallModel(t, 100, 13, `"stack": [1, 1, 2, 3, 3]`, `"stack": [1, 1, null, 3, 3]`)
	if got := over(t, m, 0, 2*ms+ms/2); !strings.Contains(got, "(no stack)") || strings.Contains(got, "frame") {
		t.Errorf("over a sample with no stack: %q, want (no stack) and no count of frames", got)
	}
}

func TestATerminalTooSmallSaysSo(t *testing.T) {
	m, err := New(readProfile(t, "small.json"), "small.json")
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	for _, size := range [][2]int{{20, 3}, {7, 20}, {100, 2}, {1, 1}} {
		m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		got := lines(m)
		if len(got) != 1 || !strings.Contains("flamingo: the terminal is too small", strings.TrimSpace(got[0])) || strings.TrimSpace(got[0]) == "" {
			t.Errorf("in %v cells the view is %q, want one line that says the terminal is too small", size, got)
		}
		if m.inflight {
			t.Errorf("in %v cells a render started", size)
		}
	}
	// It recovers when the terminal grows.
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 13})
	if got := lines(m); len(got) != 13 || !m.inflight {
		t.Errorf("after the terminal grew: %d lines, rendering %v", len(got), m.inflight)
	}
	m.Update(tea.WindowSizeMsg{Width: 20, Height: 3})
	if cmds := press(m, "q"); !quits(cmds[0]) {
		t.Error("q in a terminal too small does not quit")
	}
}

func TestQAndCtrlCQuit(t *testing.T) {
	m := smallModel(t, 100, 13)
	if cmds := press(m, "q"); !quits(cmds[0]) {
		t.Error("q does not quit")
	}
	_, cmd := m.Update(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	if !quits(cmd) {
		t.Error("ctrl+c does not quit")
	}
	if cmds := press(m, "x"); quits(cmds[0]) {
		t.Error("x quits")
	}
}

func TestZeroShowsTheWholeProfile(t *testing.T) {
	m := smallModel(t, 100, 13)
	whole := m.win
	press(m, "+", "+", "right")
	if m.win == whole || m.win.Span != whole.Span/4 {
		t.Fatalf("after + + right the window is %+v", m.win)
	}
	if got := lines(m)[0]; !strings.Contains(got, " to ") {
		t.Errorf("zoomed in, the title %q does not say what part is shown", got)
	}
	press(m, "0")
	if m.win != whole {
		t.Errorf("after 0 the window is %+v, want the whole %+v", m.win, whole)
	}
	press(m, "=", "-", "h", "l", "left")
	if m.win != whole {
		t.Errorf("= - h l left from the whole: %+v, want the whole again", m.win)
	}
}

func TestTheWheelZoomsAndADragPans(t *testing.T) {
	m := smallModel(t, 100, 13)
	clock := time.Unix(1_700_000_000, 0)
	m.now = func() time.Time { return clock }
	whole := m.win
	m.Update(tea.MouseWheelMsg{Button: tea.MouseWheelUp})
	if m.win.Span >= whole.Span || m.win.Span < whole.Span*3/4 {
		t.Errorf("one notch in: %d of %d, want about a third of a doubling less", m.win.Span, whole.Span)
	}
	// A swipe: many events a few milliseconds apart zoom by its length.
	for range 100 {
		clock = clock.Add(5 * time.Millisecond)
		m.Update(tea.MouseWheelMsg{Button: tea.MouseWheelUp})
	}
	if lo, hi := whole.Span/5, whole.Span/2; m.win.Span < lo || m.win.Span > hi {
		t.Errorf("after half a second of scrolling: %d of %d, want a doubling or two in", m.win.Span, whole.Span)
	}
	arrive(t, m)
	before := m.win
	cols := m.geometry.Cells.X
	m.Update(tea.MouseClickMsg{X: m.gutter + 40, Y: headerRows + 1, Button: tea.MouseLeft})
	m.Update(tea.MouseMotionMsg{X: m.gutter + 30, Y: headerRows + 1, Button: tea.MouseLeft})
	if want := before.Dragged(-10, cols); m.win != want || m.win.X0 <= before.X0 {
		t.Errorf("dragged ten cells left: %+v, want later, %+v", m.win, want)
	}
	m.Update(tea.MouseReleaseMsg{X: m.gutter + 30, Y: headerRows + 1, Button: tea.MouseLeft})
	held := m.win
	m.Update(tea.MouseMotionMsg{X: m.gutter + 10, Y: headerRows + 1})
	if m.win != held {
		t.Errorf("a move with the button up panned the window")
	}
	// A press on the names or the title starts no drag.
	m.Update(tea.MouseClickMsg{X: 2, Y: headerRows + 1, Button: tea.MouseLeft})
	m.Update(tea.MouseMotionMsg{X: 12, Y: headerRows + 1, Button: tea.MouseLeft})
	if m.win != held {
		t.Errorf("a drag that began on the names panned the window")
	}
}

// With no GPU the screen is whole, says why there is no picture, and still
// quits.
func TestWithNoGPUTheErrorStaysOnScreen(t *testing.T) {
	m, err := New(readProfile(t, "small.json"), "small.json")
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 13})
	m.Update(frameMsg{request: m.request, geometry: m.geometry, err: errors.New("no GPU: none here"), fatal: true})
	got := lines(m)
	if len(got) != 13 || !strings.Contains(got[0], "error: no GPU: none here") || !strings.Contains(got[12], "quit") {
		t.Errorf("with no GPU: %d lines, title %q", len(got), got[0])
	}
	press(m, "+")
	if m.inflight {
		t.Error("with no GPU a key started a render")
	}
	if cmds := press(m, "q"); !quits(cmds[0]) {
		t.Error("with no GPU q does not quit")
	}
}

// A render that fails is reported, and the next picture is still tried. A
// result for a picture no longer asked for is dropped.
func TestAFailedRenderIsReportedAndTheNextIsTried(t *testing.T) {
	m := smallModel(t, 100, 13)
	press(m, "+")
	if !m.inflight {
		t.Fatal("a key that changes the window started no render")
	}
	m.Update(frameMsg{request: m.request, geometry: m.geometry, err: errors.New("the device was lost")})
	if got := lines(m)[0]; !strings.Contains(got, "error: the device was lost") {
		t.Errorf("title %q does not report the failure", got)
	}
	if m.inflight {
		t.Error("the failed picture was tried again")
	}
	press(m, "+")
	if !m.inflight {
		t.Error("after a failure the next picture was not tried")
	}
	stale := m.request
	on := m.on
	m.Update(frameMsg{request: stale - 1, geometry: m.geometry, err: errors.New("old news")})
	if strings.Contains(lines(m)[0], "old news") || m.on != on {
		t.Error("a result for a picture no longer asked for was not dropped")
	}
	arrive(t, m)
	if got := lines(m)[0]; strings.Contains(got, "error") {
		t.Errorf("after a good picture the title still says %q", got)
	}
}

// The legend leaves room for what is under the mouse: it has at most a
// little over half the line, and says how many groups it left out.
func TestTheLegendLeavesRoomForTheDetail(t *testing.T) {
	m, err := New(readProfile(t, "chronon-slice.json"), "slice")
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 20})
	arrive(t, m)
	if len(m.grouping.Names) < 8 {
		t.Fatalf("the slice has %d groups, too few to fill a legend", len(m.grouping.Names))
	}
	legend := ansi.Strip(m.legend(m.legendRoom()))
	if w := ansi.StringWidth(legend); w > 55 || w < 20 {
		t.Errorf("the legend is %d cells of 100: %q", w, legend)
	}
	if !strings.HasPrefix(legend, "■ waiting (by name)") || !strings.Contains(legend, " more") {
		t.Errorf("the legend %q does not start with waiting (by name) and end with how many more there are", legend)
	}
	over(t, m, 0, m.runs[m.order[0]][0].Start)
	detail := lines(m)[1]
	if !strings.Contains(detail, "thread gofmt") || !strings.Contains(detail, "waiting (by name)") {
		t.Errorf("the line under the title %q does not have both the thread under the mouse and the legend", detail)
	}
	// Everything fits in a wide terminal, and nothing is left out.
	m.Update(tea.WindowSizeMsg{Width: 400, Height: 20})
	if legend := ansi.Strip(m.legend(m.legendRoom())); strings.Contains(legend, " more") || strings.Count(legend, "■") != len(m.grouping.Names) {
		t.Errorf("in 400 cells the legend is %q, want all %d groups", legend, len(m.grouping.Names))
	}
}

// What is under the mouse is said with its group, in the group's colour:
// the legend has room for few groups, and in a narrow terminal for none, so
// this is where a colour is named.
func TestHoverNamesTheGroupOfWhatIsUnderTheMouse(t *testing.T) {
	m := smallModel(t, 100, 13)
	main := m.grouping.Of[m.p.Stacks[m.p.Threads[0].Entries[0].Stack].Func]
	over(t, m, 0, ms/2)
	if m.hoverGroup != main {
		t.Errorf("over thread 0: group %d, want main's %d", m.hoverGroup, main)
	}
	if detail := lines(m)[1]; strings.Count(detail, "■ main") != 2 {
		t.Errorf("the line under the title %q, want main named with its swatch beside what is under the mouse, and in the legend", detail)
	}
	over(t, m, 1, 5*ms)
	if m.hoverGroup != m.grouping.Waiting {
		t.Errorf("over thread 1: group %d, want waiting", m.hoverGroup)
	}
	over(t, m, 1, 20*ms)
	if m.hoverGroup != noGroup || strings.Count(lines(m)[1], "■ main") != 1 {
		t.Errorf("over a hole: group %d and the line %q, want no group but the legend's", m.hoverGroup, lines(m)[1])
	}
	// On the flame chart it is the group of the box.
	open(t, m, 0)
	over(t, m, 1, ms/2)
	if m.hoverGroup != main || strings.Count(lines(m)[1], "■ main") != 2 {
		t.Errorf("over main.work's box: group %d and the line %q", m.hoverGroup, lines(m)[1])
	}
	// A terminal too narrow for a legend still says what the grey is.
	narrow := smallModel(t, 30, 13)
	if legend := narrow.legend(narrow.legendRoom()); legend != "" {
		t.Fatalf("a terminal of 30 cells has the legend %q", legend)
	}
	over(t, narrow, 1, 5*ms)
	detail := lines(narrow)[1]
	if !strings.Contains(detail, "■ waiting (by name)") || ansi.StringWidth(detail) > 30 {
		t.Errorf("in 30 cells the line under the title is %q, want it to name waiting (by name) and fit", detail)
	}
}

// With waiting hidden there is nothing under the mouse where a thread waits.
func TestHoverSaysNothingOfWaitingThatIsHidden(t *testing.T) {
	m := smallModel(t, 100, 13)
	if got := over(t, m, 1, 5*ms); !strings.Contains(got, "runtime.futex") {
		t.Fatalf("over the waiting thread: %q", got)
	}
	press(m, "w")
	arrive(t, m)
	if m.hover != "" || m.hoverGroup != noGroup {
		t.Errorf("with waiting hidden, over the waiting thread: %q in group %d, want nothing", m.hover, m.hoverGroup)
	}
	if got := over(t, m, 0, ms/2); !strings.Contains(got, "main.work") {
		t.Errorf("with waiting hidden, over a working thread: %q", got)
	}
}
