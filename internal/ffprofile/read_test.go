// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

package ffprofile

import (
	"bytes"
	"compress/gzip"
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"

	"nimbleterminal.dev/flamingo/internal/profile"
)

const ms = uint64(1_000_000)

func readFile(t *testing.T, name string) *profile.Profile {
	t.Helper()
	f, err := os.Open("../../testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	p, err := Read(f)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return p
}

func names(p *profile.Profile, s profile.StackID) []string {
	var out []string
	for _, f := range p.Path(s) {
		out = append(out, p.Funcs[f].Name)
	}
	return out
}

func TestReadSmall(t *testing.T) {
	p := readFile(t, "small.json")
	if p.Interval != ms {
		t.Errorf("interval %d, want 1 ms from meta.interval", p.Interval)
	}
	if len(p.Threads) != 3 {
		t.Fatalf("%d threads, want 3", len(p.Threads))
	}
	main, worker := p.Threads[0], p.Threads[1]
	if main.Name != "main" || main.TID != 11 || main.PID != 10 || main.Process != "small (10)" {
		t.Errorf("thread 0 is %q tid %d pid %d of %q", main.Name, main.TID, main.PID, main.Process)
	}
	var at []uint64
	for _, e := range main.Entries {
		at = append(at, e.At)
		if e.Count != 1 {
			t.Errorf("a sample with no weight has count %d, want 1", e.Count)
		}
	}
	if want := []uint64{0, ms, 2 * ms, 3 * ms, 4 * ms}; !reflect.DeepEqual(at, want) {
		t.Errorf("thread 0 times %v, want %v", at, want)
	}
	if got := names(p, main.Entries[0].Stack); !reflect.DeepEqual(got, []string{"main.main", "main.work"}) {
		t.Errorf("the first stack is %v, want main.main then main.work", got)
	}
	if got := names(p, main.Entries[2].Stack); !reflect.DeepEqual(got, []string{"main.main"}) {
		t.Errorf("the third stack is %v, want main.main", got)
	}
	// main.main is two frames, on lines 10 and 12: one function, one node.
	if main.Entries[0].Stack != main.Entries[3].Stack {
		t.Errorf("main.main>main.work through two call sites is nodes %d and %d, want one", main.Entries[0].Stack, main.Entries[3].Stack)
	}
	if f := p.Funcs[p.Stacks[main.Entries[0].Stack].Func]; f != (profile.Func{Name: "main.work", File: "main.go", Line: 20}) {
		t.Errorf("the leaf is %+v, want main.work of main.go line 20", f)
	}
	var got []profile.Entry
	for _, e := range worker.Entries {
		got = append(got, profile.Entry{At: e.At, Count: e.Count})
	}
	if want := []profile.Entry{{At: 2 * ms, Count: 3}, {At: 7 * ms, Count: 2}, {At: 40 * ms, Count: 1}}; !reflect.DeepEqual(got, want) {
		t.Errorf("thread 1 entries %v, want %v", got, want)
	}
	if f := p.Funcs[p.Stacks[worker.Entries[0].Stack].Func]; f != (profile.Func{Name: "runtime.futex", File: "proc.go"}) {
		t.Errorf("thread 1's function is %+v, want runtime.futex of proc.go with no line", f)
	}
	if len(p.Threads[2].Entries) != 0 {
		t.Errorf("the empty thread has %d entries", len(p.Threads[2].Entries))
	}
	for id, n := range p.Stacks {
		if n.Parent >= profile.StackID(id) {
			t.Errorf("node %d has parent %d, which does not come before it", id, n.Parent)
		}
	}
}

// sliceCounts is the sum the slice tool printed when it made the fixture.
const sliceCounts = 485

func TestReadChrononSlice(t *testing.T) {
	p := readFile(t, "chronon-slice.json")
	if p.Interval != 2_756_046 {
		t.Errorf("interval %d, want the capture's measured 2,756,046 ns", p.Interval)
	}
	if len(p.Threads) != 3 {
		t.Fatalf("%d threads, want 3", len(p.Threads))
	}
	sum := 0
	for _, th := range p.Threads {
		if th.Name == "" {
			t.Errorf("thread %d has no name", th.TID)
		}
		for _, e := range th.Entries {
			if e.Count < 1 {
				t.Fatalf("thread %d has an entry of count %d", th.TID, e.Count)
			}
			sum += int(e.Count)
		}
	}
	if sum != sliceCounts {
		t.Errorf("the counts sum to %d, want %d", sum, sliceCounts)
	}
	for _, f := range p.Funcs {
		if f.Name == "" {
			t.Fatal("a function has no name")
		}
	}
}

// The committed fixtures hold nothing of the machine a capture was made on.
func TestTheFixturesNameNoRealHostOrUser(t *testing.T) {
	for _, name := range []string{"small.json", "chronon-slice.json"} {
		raw, err := os.ReadFile("../../testdata/" + name)
		if err != nil {
			t.Fatal(err)
		}
		for _, private := range []string{"jack" + "2", `"user": "n` + `m"`, "/home/"} {
			if bytes.Contains(raw, []byte(private)) {
				t.Errorf("%s contains %q", name, private)
			}
		}
	}
}

func TestReadGzip(t *testing.T) {
	raw, err := os.ReadFile("../../testdata/small.json")
	if err != nil {
		t.Fatal(err)
	}
	var zipped bytes.Buffer
	zw := gzip.NewWriter(&zipped)
	zw.Write(raw)
	zw.Close()
	got, err := Read(&zipped)
	if err != nil {
		t.Fatal(err)
	}
	want := readFile(t, "small.json")
	if !reflect.DeepEqual(got.Threads, want.Threads) || !reflect.DeepEqual(got.Funcs, want.Funcs) || !reflect.DeepEqual(got.Stacks, want.Stacks) {
		t.Error("the gzipped file read differently")
	}
}

// small returns testdata/small.json with one piece of text replaced.
func small(t *testing.T, old, new string) string {
	t.Helper()
	raw, err := os.ReadFile("../../testdata/small.json")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), old) {
		t.Fatalf("small.json has no %q", old)
	}
	return strings.Replace(string(raw), old, new, 1)
}

func TestReadRefusesOtherThings(t *testing.T) {
	for _, tc := range []struct {
		what, in, says string
	}{
		{"an empty object", "{}", "preprocessedProfileVersion"},
		{"an array", "[1,2]", "JSON"},
		{"nothing", "", "JSON"},
		{"text", "not a profile", "JSON"},
		{"a speedscope file", `{"$schema": "https://www.speedscope.app/file-format-schema.json", "shared": {"frames": []}, "profiles": []}`, "preprocessedProfileVersion"},
		{"version 56", small(t, `"preprocessedProfileVersion": 57`, `"preprocessedProfileVersion": 56`), "56"},
		{"no threads", `{"meta": {"interval": 1, "preprocessedProfileVersion": 57}, "shared": {"stringArray": []}}`, "threads"},
		{"no strings", `{"meta": {"interval": 1, "preprocessedProfileVersion": 57}, "threads": []}`, "stringArray"},
		{"no interval", small(t, `"interval": 1,`, ``), "interval"},
		{"an interval of 0", small(t, `"interval": 1,`, `"interval": 0,`), "interval"},
		{"a negative time delta", small(t, `"timeDeltas": [2, 5, 33]`, `"timeDeltas": [2, -5, 33]`), "worker"},
		{"a stack past the table", small(t, `"stack": [0, 0, 0]`, `"stack": [0, 7, 0]`), "worker"},
		{"a negative stack", small(t, `"stack": [0, 0, 0]`, `"stack": [0, -1, 0]`), "worker"},
		{"a frame past the table", small(t, `"frame": [0, 2, 1, 2]`, `"frame": [0, 2, 9, 2]`), "main"},
		{"a function past the table", small(t, `"func": [0, 0, 1]`, `"func": [0, 0, 5]`), "main"},
		{"a name past the strings", small(t, `"name": [2]`, `"name": [99]`), "worker"},
		{"a prefix that is not earlier", small(t, `"prefix": [null, 0, null, 2]`, `"prefix": [null, 1, null, 2]`), "main"},
		{"fewer deltas than samples", small(t, `"timeDeltas": [2, 5, 33]`, `"timeDeltas": [2, 5]`), "worker"},
		{"fewer weights than samples", small(t, `"weight": [3, 2, 1]`, `"weight": [3, 2]`), "worker"},
	} {
		p, err := Read(strings.NewReader(tc.in))
		if err == nil {
			t.Errorf("%s: read as a profile of %d threads, want an error", tc.what, len(p.Threads))
			continue
		}
		if !errors.Is(err, ErrFormat) {
			t.Errorf("%s: %v, which is not ErrFormat", tc.what, err)
		}
		if !strings.Contains(err.Error(), tc.says) {
			t.Errorf("%s: %q does not mention %q", tc.what, err, tc.says)
		}
	}
}

// A sample with no stack is kept: it covers time.
func TestReadKeepsASampleWithNoStack(t *testing.T) {
	p, err := Read(strings.NewReader(small(t, `"stack": [1, 1, 2, 3, 3]`, `"stack": [1, 1, null, 3, 3]`)))
	if err != nil {
		t.Fatal(err)
	}
	if e := p.Threads[0].Entries; len(e) != 5 || e[2].Stack != profile.NoStack || e[2].At != 2*ms {
		t.Errorf("entries %v, want five with the third stackless at 2 ms", e)
	}
}

// Chronon says what its sampling interval really was, and writes a weight as
// that many milliseconds for each sample an entry stands for.
func TestReadTakesTheIntervalAndCountsFromChrononsLabel(t *testing.T) {
	in := small(t, `"interval": 1,`, `"interval": 1, "chrononCapture": {"processes": [{"pid": 10, "name": "small", "labels": {"chronon.sample_interval_ns": "2500000.4"}, "threadNames": {"12": "pool-1"}}]},`)
	in = strings.Replace(in, `"weight": [3, 2, 1]`, `"weight": [7.5, 2.5, null]`, 1)
	p, err := Read(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	if p.Interval != 2_500_000 {
		t.Errorf("interval %d, want the label's 2,500,000 ns", p.Interval)
	}
	e := p.Threads[1].Entries
	if e[0].Count != 3 || e[1].Count != 1 || e[2].Count != 1 {
		t.Errorf("counts %d, %d, %d; want 3, 1, 1", e[0].Count, e[1].Count, e[2].Count)
	}
	if p.Threads[1].Name != "pool-1" || p.Threads[0].Name != "main" {
		t.Errorf("thread names %q and %q, want the capture's pool-1 and the thread's own main", p.Threads[1].Name, p.Threads[0].Name)
	}
}

// Other writers give a tid as a string, a time as a fraction, and a weight
// that is less than one sample.
func TestReadIsLenientWhereTheFormatIs(t *testing.T) {
	in := small(t, `"tid": 12`, `"tid": "12"`)
	in = strings.Replace(in, `"timeDeltas": [2, 5, 33]`, `"timeDeltas": [2.5, 5.0000004, 33]`, 1)
	in = strings.Replace(in, `"weight": [3, 2, 1]`, `"weight": [0, 2.4, 1]`, 1)
	p, err := Read(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	th := p.Threads[1]
	if th.TID != 12 {
		t.Errorf("tid %d, want 12", th.TID)
	}
	if th.Entries[0].At != 2_500_000 || th.Entries[1].At != 7_500_000 {
		t.Errorf("times %d and %d, want 2.5 ms and 7.5 ms in whole nanoseconds", th.Entries[0].At, th.Entries[1].At)
	}
	if th.Entries[0].Count != 1 || th.Entries[1].Count != 2 {
		t.Errorf("counts %d and %d, want 1 (never less) and 2", th.Entries[0].Count, th.Entries[1].Count)
	}
}

// The capture the fixture was cut from, where it is on disk: it is not
// committed (it names the machine it was recorded on), so this is skipped
// anywhere else.
func TestReadTheLocalCapture(t *testing.T) {
	f, err := os.Open("../../testdata/local/out.gecko")
	if err != nil {
		t.Skip("no testdata/local/out.gecko")
	}
	defer f.Close()
	p, err := Read(f)
	if err != nil {
		t.Fatal(err)
	}
	sum, entries := 0, 0
	for _, th := range p.Threads {
		entries += len(th.Entries)
		for _, e := range th.Entries {
			sum += int(e.Count)
		}
	}
	if len(p.Threads) != 61 || entries != 12_532 || sum != 41_474 {
		t.Errorf("%d threads, %d entries, counts summing to %d; want 61, 12,532 and 41,474", len(p.Threads), entries, sum)
	}
	t.Logf("%d functions, %d stack nodes", len(p.Funcs), len(p.Stacks))
}

// A name is text from the profiled program, and is written to a terminal:
// one that holds an escape sequence or a line break must not reach it as
// one. Each control character reads as a replacement mark.
func TestReadTakesControlCharactersOutOfNames(t *testing.T) {
	in := small(t, `"main.work"`, `"main.\u001b]0;title\u0007wo\u001b[2Jrk\n"`)
	in = strings.Replace(in, `"name": "worker"`, `"name": "wor\nker\t\u009b"`, 1)
	in = strings.Replace(in, `"main.go"`, `"ma\rin.go"`, 1)
	in = strings.Replace(in, `"processName": "small (10)"`, `"processName": "sm\u0000all"`, 1)
	p, err := Read(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	var all []string
	for _, f := range p.Funcs {
		all = append(all, f.Name, f.File)
	}
	for _, th := range p.Threads {
		all = append(all, th.Name, th.Process)
	}
	for _, s := range all {
		for _, r := range s {
			if r < 0x20 || (r >= 0x7f && r < 0xa0) {
				t.Errorf("%q still holds the control character %U", s, r)
			}
		}
	}
	if got, want := p.Funcs[1].Name, "main.\ufffd]0;title\ufffdwo\ufffd[2Jrk\ufffd"; got != want {
		t.Errorf("the function reads as %q, want %q", got, want)
	}
	if got, want := p.Threads[1].Name, "wor\ufffdker\ufffd\ufffd"; got != want {
		t.Errorf("the thread reads as %q, want %q", got, want)
	}
	// Letters of any script, and spaces, are left as they are.
	if got := clean("héllo wörld·λ 世界"); got != "héllo wörld·λ 世界" {
		t.Errorf("clean changed ordinary text to %q", got)
	}
}

const mainThread = `"name": "main", "isMainThread": true,`

func withMarkers(t *testing.T, markers string) (*profile.Profile, error) {
	t.Helper()
	raw, err := os.ReadFile("../../testdata/small.json")
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	if !strings.Contains(text, mainThread) {
		t.Fatal("small.json has no main thread to give markers")
	}
	return Read(strings.NewReader(strings.Replace(text, mainThread, mainThread+` "markers": `+markers+`,`, 1)))
}

// What Chronon records of a thread at each sample, it writes as markers: the
// stretches in which the thread was on a CPU or off one, held the GIL or
// waited for it, and in which the collector ran. They are kept, and a file
// that has a thread on a CPU has measured it.
func TestReadKeepsWhatTheProfileMeasuredOfAThread(t *testing.T) {
	p, err := withMarkers(t, `{"length": 8, "name": [0,0,0,0,0,0,0,0], "phase": [1,1,1,1,1,1,1,1], "category": [0,0,0,0,0,0,0,0],
		"startTime": [3, 0, 2, 4, 0, 1, 2.5, 4.5], "endTime": [5, 2, 3, 5, 5, 1.5, 3, 5],
		"data": [{"type": "OnCPU"}, {"type": "OnCPU"}, {"type": "OffCPU"}, {"type": "OffCPU"}, {"type": "HasGIL"}, {"type": "GCCollecting"}, {"type": "WaitingForGIL"}, {"type": "SomethingNew", "x": [1]}]}`)
	if err != nil {
		t.Fatal(err)
	}
	const ms = 1_000_000
	th := p.Threads[0]
	if !p.CPUMeasured {
		t.Error("a file with a thread on a CPU has not measured it")
	}
	for _, tc := range []struct {
		name      string
		got, want []profile.Stretch
	}{
		{"off CPU", th.OffCPU, []profile.Stretch{{Start: 2 * ms, End: 3 * ms}, {Start: 4 * ms, End: 5 * ms}}},
		{"has GIL", th.HasGIL, []profile.Stretch{{Start: 0, End: 5 * ms}}},
		{"collecting", th.Collecting, []profile.Stretch{{Start: ms, End: ms + ms/2}}},
		{"waiting for GIL", th.WaitingForGIL, []profile.Stretch{{Start: 2*ms + ms/2, End: 3 * ms}}},
	} {
		if !reflect.DeepEqual(tc.got, tc.want) {
			t.Errorf("%s: %v, want %v", tc.name, tc.got, tc.want)
		}
	}
	if other := p.Threads[1]; len(other.OffCPU) != 0 || len(other.HasGIL) != 0 {
		t.Errorf("a thread with no markers has the stretches %v", other.OffCPU)
	}
	// Stretches of one kind that touch or overlap are one, in time order.
	p, err = withMarkers(t, `{"length": 4, "name": [0,0,0,0], "startTime": [3, 0, 1, 4], "endTime": [5, 2, 3, 4.5], "data": [{"type": "OffCPU"}, {"type": "OffCPU"}, {"type": "OffCPU"}, {"type": "OffCPU"}]}`)
	if err != nil {
		t.Fatal(err)
	}
	if got := p.Threads[0].OffCPU; !reflect.DeepEqual(got, []profile.Stretch{{Start: 0, End: 5 * ms}}) {
		t.Errorf("four stretches that overlap are %v, want one", got)
	}
	// A file where no thread was ever on a CPU did not measure it: an
	// older Chronon wrote every thread as off one throughout.
	if p.CPUMeasured {
		t.Error("a file with every thread off a CPU throughout is taken to have measured it")
	}
	// A thread with no markers table, or an empty one, has none.
	for _, markers := range []string{`{"length": 0}`, `{}`, `null`} {
		if p, err = withMarkers(t, markers); err != nil || p.CPUMeasured || len(p.Threads[0].OffCPU) != 0 {
			t.Errorf("markers %s: %v, measured %v", markers, err, p != nil && p.CPUMeasured)
		}
	}
}

func TestReadRefusesMarkersItCannotPlace(t *testing.T) {
	for _, tc := range []struct{ markers, want string }{
		{`{"length": 2, "startTime": [0], "endTime": [1, 2], "data": [{"type": "OnCPU"}, {"type": "OnCPU"}]}`, "2 markers, with 1 start times, 2 end times and 2 of data"},
		{`{"length": 1, "startTime": [3], "endTime": [1], "data": [{"type": "OffCPU"}]}`, "marker 0, OffCPU, ends at 1 ms, before it starts at 3 ms"},
		{`{"length": 1, "startTime": [-1], "endTime": [1], "data": [{"type": "OnCPU"}]}`, "marker 0, OnCPU, starts at -1 ms"},
		{`{"length": 1, "startTime": [0], "endTime": [1e300], "data": [{"type": "OnCPU"}]}`, "marker 0, OnCPU, ends at 1e+300 ms"},
		{`{"length": 1, "startTime": [0], "endTime": [null], "data": [{"type": "OffCPU"}]}`, "marker 0, OffCPU, has no end"},
		{`{"length": -1}`, "-1 markers"},
	} {
		_, err := withMarkers(t, tc.markers)
		if !errors.Is(err, ErrFormat) || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("markers %s: %v\nwant a refusal with %q", tc.markers, err, tc.want)
		}
	}
}
