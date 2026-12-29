// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

package report

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"

	"nimbleterminal.dev/flamingo/internal/ffprofile"
	"nimbleterminal.dev/flamingo/internal/folded"
	"nimbleterminal.dev/flamingo/internal/pprof"
	"nimbleterminal.dev/flamingo/internal/pprof/pproftest"
	"nimbleterminal.dev/flamingo/internal/profile"
)

const ms = uint64(1_000_000)

func load(t testing.TB, name string) *profile.Profile {
	t.Helper()
	f, err := os.Open("../../testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	p, err := ffprofile.Read(f)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func small(t testing.TB) *profile.Profile { return load(t, "small.json") }

func untimed(t testing.TB) *profile.Profile {
	t.Helper()
	p, err := pprof.Read(bytes.NewReader(pproftest.Small().Encode()))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// rows is a table's rows as text: each function with its own weight and its
// total, in milliseconds.
func rows(t *Top) string {
	var out []string
	for _, f := range t.Functions {
		out = append(out, f.Name+" "+strings.TrimSuffix(strings.TrimSuffix(jsonNumber(float64(f.Self)/1e6), ".0"), ".")+"/"+jsonNumber(float64(f.Total)/1e6))
	}
	return strings.Join(out, ", ")
}

func jsonNumber(v float64) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// The small profile: main.main for 5 ms on the thread main 11, 4 of them in
// main.work, and runtime.futex for 7 ms on the thread worker 12, over 41 ms.
func TestAddAndTheTable(t *testing.T) {
	p := small(t)
	for _, tc := range []struct {
		name    string
		o       Options
		total   uint64
		waiting uint64
		rows    string
	}{
		{"everything", Options{}, 12 * ms, 7 * ms, "runtime.futex 7/7, main.work 4/4, main.main 1/5"},
		{"a range, on a thread by its name", Options{HasTo: true, To: 2*ms + ms/2, Threads: []string{"main"}}, 2*ms + ms/2, 0, "main.work 2/2, main.main 0.5/2.5"},
		{"a thread by its id", Options{Threads: []string{"12"}}, 7 * ms, 7 * ms, "runtime.futex 7/7"},
		{"a range that starts late", Options{HasFrom: true, From: 7 * ms}, 2 * ms, 2 * ms, "runtime.futex 2/2"},
		{"a search keeps the stacks that match", Options{Search: " WORK "}, 4 * ms, 0, "main.work 4/4, main.main 0/4"},
		{"without waiting", Options{NoWaiting: true}, 5 * ms, 0, "main.work 4/4, main.main 1/5"},
		{"a range past the end is the end", Options{HasFrom: true, From: 40 * ms, HasTo: true, To: 900 * ms}, ms, ms, "runtime.futex 1/1"},
	} {
		a, err := Add(p, tc.o)
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		top, err := NewTop(a, "small.json", BySelf, 0)
		if err != nil {
			t.Fatal(err)
		}
		if top.Total != tc.total || top.Waiting.Total != tc.waiting || rows(top) != tc.rows {
			t.Errorf("%s: %d ns in all, %d of it waiting, rows %s\nwant %d, %d, %s", tc.name, top.Total, top.Waiting.Total, rows(top), tc.total, tc.waiting, tc.rows)
		}
	}
	a, _ := Add(p, Options{})
	byTotal, _ := NewTop(a, "small.json", ByTotal, 2)
	if got := rows(byTotal); got != "runtime.futex 7/7, main.main 1/5" || byTotal.FunctionsInSelection != 3 {
		t.Errorf("by total, two rows: %s of %d", got, byTotal.FunctionsInSelection)
	}
	byName, _ := NewTop(a, "small.json", ByName, 0)
	if got := rows(byName); got != "main.main 1/5, main.work 4/4, runtime.futex 7/7" {
		t.Errorf("by name: %s", got)
	}
}

func TestOptionsThatDoNotFit(t *testing.T) {
	for _, tc := range []struct {
		p    *profile.Profile
		o    Options
		want string
	}{
		{small(t), Options{Threads: []string{"main", "nobody"}}, `the profile has no thread "nobody", by id or by name`},
		{small(t), Options{HasFrom: true, From: 5 * ms, HasTo: true, To: 2 * ms}, "the range ends at 2.00 ms, which is not after its start at 5.00 ms"},
		{small(t), Options{Type: "cpu"}, "the file has times"},
		{untimed(t), Options{HasFrom: true}, "the file has no times, so there is no range of it to take"},
		{untimed(t), Options{Threads: []string{"1"}}, "the file has no times, and its samples are not told apart by thread"},
		{untimed(t), Options{Type: "wall"}, `the file has no sample type "wall": it has samples, cpu`},
	} {
		if _, err := Add(tc.p, tc.o); !errors.Is(err, ErrOptions) || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("Add(%+v) = %v, want %q", tc.o, err, tc.want)
		}
	}
	a, _ := Add(small(t), Options{})
	if _, err := NewTop(a, "x", "weight", 0); !errors.Is(err, ErrOptions) {
		t.Errorf("an order that is none of the three: %v", err)
	}
}

// The JSON has the numbers with what they are numbers of: the unit, the
// selection, and what is a guess.
func TestTheTableAsJSON(t *testing.T) {
	a, err := Add(small(t), Options{HasFrom: true, From: ms, Threads: []string{"main"}})
	if err != nil {
		t.Fatal(err)
	}
	top, _ := NewTop(a, "small.json", BySelf, 0)
	var out bytes.Buffer
	if err := top.WriteJSON(&out); err != nil {
		t.Fatal(err)
	}
	want := `{
  "schema": "flamingo.top/1",
  "file": "small.json",
  "timed": true,
  "measure": "time covered by samples",
  "unit": "nanoseconds",
  "selection": {
    "from_ns": 1000000,
    "to_ns": 41000000,
    "profile_ns": 41000000,
    "threads": [
      {
        "tid": 11,
        "name": "main"
      }
    ],
    "threads_in_profile": 2,
    "waiting": "counted"
  },
  "total": 4000000,
  "no_stack": 0,
  "waiting": {
    "total": 0,
    "by": "function name",
    "guess": true
  },
  "guesses": [
    "waiting: a function is taken to be one a parked thread sits in when its name is on a short list; the file does not record which threads were on a CPU",
    "time: a sample is taken to last until the next on its thread, and for one sampling interval where the next is too far off to trust"
  ],
  "functions": [
    {
      "name": "main.work",
      "file": "main.go",
      "line": 20,
      "group": "main",
      "self": 3000000,
      "total": 3000000,
      "self_share": 0.75,
      "total_share": 0.75
    },
    {
      "name": "main.main",
      "file": "main.go",
      "line": 9,
      "group": "main",
      "self": 1000000,
      "total": 4000000,
      "self_share": 0.25,
      "total_share": 1
    }
  ],
  "functions_in_selection": 2
}
`
	if out.String() != want {
		t.Errorf("the JSON is\n%s\nwant\n%s", out.String(), want)
	}
	// A profile with no times has no range and no threads, and its unit
	// is the file's.
	u, err := Add(untimed(t), Options{Type: "samples", NoWaiting: true})
	if err != nil {
		t.Fatal(err)
	}
	top, _ = NewTop(u, "cpu.pb.gz", BySelf, 1)
	out.Reset()
	top.WriteJSON(&out)
	var got map[string]any
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	sel := got["selection"].(map[string]any)
	if got["timed"] != false || got["measure"] != "samples" || got["unit"] != "count" || got["total"] != 7.0 || len(sel) != 1 || sel["waiting"] != "left out" || len(got["guesses"].([]any)) != 1 || got["functions_in_selection"] != 4.0 {
		t.Errorf("of a profile with no times the JSON is\n%s", out.String())
	}
}

func TestTheTableAsText(t *testing.T) {
	a, _ := Add(small(t), Options{})
	top, _ := NewTop(a, "small.json", BySelf, 2)
	var out bytes.Buffer
	top.WriteText(&out)
	want := `small.json: 12.00 ms sampled, from 0 ns to 41.00 ms of 41.00 ms, on 2 of 2 threads; 7.00 ms of it is waiting (by name)
        self               total         group                    function
     7.00 ms  58.3%      7.00 ms  58.3%  waiting (by name)        runtime.futex
     4.00 ms  33.3%      4.00 ms  33.3%  main                     main.work
and 1 more functions
`
	if out.String() != want {
		t.Errorf("the text is\n%s\nwant\n%s", out.String(), want)
	}
	u, _ := Add(untimed(t), Options{Search: "work", NoWaiting: true})
	top, _ = NewTop(u, "cpu.pb.gz", ByTotal, 1)
	out.Reset()
	top.WriteText(&out)
	if first, _, _ := strings.Cut(out.String(), "\n"); first != `cpu.pb.gz: 60.00 ms of cpu (nanoseconds), which has no times, with "work" on the stack, without waiting (by name)` {
		t.Errorf("of a profile with no times the first line is %q", first)
	}
}

// Folded stacks of a selection are its weights, a line for each stack, and
// read back they are the same weights.
func TestFoldedStacksOfASelection(t *testing.T) {
	a, _ := Add(small(t), Options{})
	var out bytes.Buffer
	if n, err := a.WriteFolded(&out); err != nil || n != 3 {
		t.Fatalf("WriteFolded wrote %d lines: %v", n, err)
	}
	if want := "main.main 1000000\nmain.main;main.work 4000000\nruntime.futex 7000000\n"; out.String() != want {
		t.Errorf("the folded stacks are\n%swant\n%s", out.String(), want)
	}
	for _, o := range []Options{{}, {NoWaiting: true}, {Search: "printer"}, {HasFrom: true, From: 100 * ms, HasTo: true, To: 300 * ms}} {
		a, err := Add(load(t, "chronon-slice.json"), o)
		if err != nil {
			t.Fatal(err)
		}
		out.Reset()
		lines, err := a.WriteFolded(&out)
		if err != nil {
			t.Fatal(err)
		}
		back, err := folded.Read(&out)
		if err != nil {
			t.Fatalf("%+v: the folded stacks written are not read: %v", o, err)
		}
		// By the stack's names: two functions of one name, in two files,
		// are one frame once they are written.
		byName := func(p *profile.Profile, self []uint64) map[string]uint64 {
			m := map[string]uint64{}
			for s, v := range self {
				if v > 0 {
					var names []string
					for _, f := range p.Path(profile.StackID(s)) {
						names = append(names, p.Funcs[f].Name)
					}
					m[strings.Join(names, ";")] += v
				}
			}
			return m
		}
		want, got := byName(a.P, a.W.Self), byName(back, back.Measures[0].Self)
		if total := back.Measures[0].Weights().Total; total != a.W.Total || len(got) != len(want) || lines < len(want) {
			t.Fatalf("%+v: read back, %d in %d stacks; written, %d in %d stacks on %d lines", o, total, len(got), a.W.Total, len(want), lines)
		}
		for k, v := range want {
			if got[k] != v {
				t.Fatalf("%+v: the stack %s weighs %d read back, and %d written", o, k, got[k], v)
			}
		}
	}
	// A semicolon in a name cannot be in a stack, and time with no stack
	// has a line of its own.
	p := &profile.Profile{Interval: ms, Funcs: []profile.Func{{Name: "a;b"}}}
	s := p.Intern(profile.NoStack, 0)
	p.Threads = []profile.Thread{{TID: 1, Entries: []profile.Entry{{At: 0, Count: 1, Stack: s}, {At: ms, Count: 1, Stack: profile.NoStack}}}}
	a, _ = Add(p, Options{})
	out.Reset()
	a.WriteFolded(&out)
	if want := "(no stack) 1000000\na:b 1000000\n"; out.String() != want {
		t.Errorf("the folded stacks are %q, want %q", out.String(), want)
	}
}

// Of a profile that measured which threads were on a CPU, waiting is that
// and no guess: the table says so, and no function is waiting by its name.
func TestTheTableOfAProfileThatMeasured(t *testing.T) {
	raw, err := os.ReadFile("../../testdata/small.json")
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Replace(string(raw), `"name": "main", "isMainThread": true,`, `"name": "main", "isMainThread": true, "markers": {"length": 3,
		"startTime": [0, 2, 3], "endTime": [2, 3, 5], "data": [{"type": "OnCPU"}, {"type": "OffCPU"}, {"type": "OnCPU"}]},`, 1)
	text = strings.Replace(text, `"name": "worker", "isMainThread": false,`, `"name": "worker", "isMainThread": false, "markers": {"length": 1,
		"startTime": [2], "endTime": [41], "data": [{"type": "OffCPU"}]},`, 1)
	p, err := ffprofile.Read(strings.NewReader(text))
	if err != nil {
		t.Fatal(err)
	}
	a, err := Add(p, Options{})
	if err != nil {
		t.Fatal(err)
	}
	top, _ := NewTop(a, "small.json", BySelf, 0)
	if top.Total != 12*ms || top.Waiting.Total != 8*ms || top.Waiting.Guess || !strings.Contains(top.Waiting.By, "on a CPU") || len(top.Guesses) != 1 || !strings.HasPrefix(top.Guesses[0], "time:") {
		t.Errorf("the table has %d ns, %d of it waiting, told by %q, a guess %v; and the guesses %q", top.Total, top.Waiting.Total, top.Waiting.By, top.Waiting.Guess, top.Guesses)
	}
	for _, f := range top.Functions {
		if f.Waiting {
			t.Errorf("%s is waiting by its name, in a profile that measured", f.Name)
		}
	}
	var out bytes.Buffer
	top.WriteText(&out)
	if first, _, _ := strings.Cut(out.String(), "\n"); !strings.HasSuffix(first, "; 8.00 ms of it is off CPU") {
		t.Errorf("the first line is %q", first)
	}
	// Without it: what was on a CPU, whatever function it was in.
	on, _ := Add(p, Options{NoWaiting: true})
	top, _ = NewTop(on, "small.json", BySelf, 0)
	if top.Total != 4*ms || rows(top) != "main.work 4/4, main.main 0/4" {
		t.Errorf("without off CPU: %d ns, rows %s", top.Total, rows(top))
	}
	out.Reset()
	top.WriteText(&out)
	if first, _, _ := strings.Cut(out.String(), "\n"); !strings.HasSuffix(first, ", without off CPU") {
		t.Errorf("without it the first line is %q", first)
	}
}
