// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

package pprof

import (
	"bytes"
	"errors"
	"runtime"
	rpprof "runtime/pprof"
	"strings"
	"testing"
	"time"
	"unicode"

	"nimbleterminal.dev/flamingo/internal/pprof/pproftest"
	"nimbleterminal.dev/flamingo/internal/profile"
)

// stacks is a measure's weights by stack, the frames' names joined.
func stacks(p *profile.Profile, measure int) map[string]uint64 {
	out := map[string]uint64{}
	for s, v := range p.Measures[measure].Self {
		if v > 0 {
			var names []string
			for _, f := range p.Path(profile.StackID(s)) {
				names = append(names, p.Funcs[f].Name)
			}
			out[strings.Join(names, ">")] += v
		}
	}
	return out
}

func sameStacks(t *testing.T, what string, got, want map[string]uint64) {
	t.Helper()
	if len(got) != len(want) {
		t.Errorf("%s: stacks %v, want %v", what, got, want)
		return
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s: %s weighs %d, want %d (of %v)", what, k, got[k], v, got)
		}
	}
}

func TestReadGivesAMeasureForEachSampleType(t *testing.T) {
	for _, gz := range []bool{false, true} {
		data := pproftest.Small().Encode()
		if gz {
			data = pproftest.Gzip(data)
		}
		p, err := Read(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		if p.Timed() || len(p.Threads) != 0 || len(p.Measures) != 2 {
			t.Fatalf("the profile is timed %v, with %d threads and %d measures; want untimed, with two", p.Timed(), len(p.Threads), len(p.Measures))
		}
		if m := p.Measures; m[0].Name != "samples" || m[0].Unit != "count" || m[1].Name != "cpu" || m[1].Unit != "nanoseconds" || p.Shown != 1 {
			t.Errorf("the measures are %s in %s and %s in %s, shown first %d; want samples, cpu, and the last shown", m[0].Name, m[0].Unit, m[1].Name, m[1].Unit, p.Shown)
		}
		// Stacks from the root, a function inlined into another below it,
		// samples of one stack added up, and an address with no function
		// named by the address.
		sameStacks(t, "samples", stacks(p, 0), map[string]uint64{
			"main.main>main.work": 4, "main.main>main.work>strings.Index": 2, "main.main>runtime.futex": 4, "0x7f00dead": 1})
		sameStacks(t, "cpu", stacks(p, 1), map[string]uint64{
			"main.main>main.work": 40e6, "main.main>main.work>strings.Index": 20e6, "main.main>runtime.futex": 40e6, "0x7f00dead": 10e6})
		for _, f := range p.Funcs {
			switch f.Name {
			case "main.work":
				if f.File != "/src/app/main.go" || f.Line != 20 && f.Line != 21 {
					t.Errorf("main.work is at %s:%d", f.File, f.Line)
				}
			case "0x7f00dead":
				if f.File != "/usr/lib/libexample.so" {
					t.Errorf("the address is of %q, want its mapping's file", f.File)
				}
			}
		}
		if len(p.Funcs) != 5 {
			t.Errorf("%d functions, want 5: main.work is one, inlined or not", len(p.Funcs))
		}
	}
}

func TestReadShowsTheTypeTheFileNames(t *testing.T) {
	small := pproftest.Small()
	small.Default = "samples"
	p, err := Read(bytes.NewReader(small.Encode()))
	if err != nil {
		t.Fatal(err)
	}
	if p.Shown != 0 {
		t.Errorf("with samples named as the default, measure %d is shown first", p.Shown)
	}
}

// Numbers that are not packed, fields this reader does not know, and a
// sample with no stack are all read.
func TestReadTakesWhatOtherWritersWrite(t *testing.T) {
	b := pproftest.Bytes(nil, 1, pproftest.Number(pproftest.Number(nil, 1, 1), 2, 2))
	loc := pproftest.Number(nil, 1, 7)
	loc = pproftest.Bytes(loc, 4, pproftest.Number(nil, 1, 9))
	b = pproftest.Bytes(b, 4, loc)
	b = pproftest.Bytes(b, 5, pproftest.Number(pproftest.Number(nil, 1, 9), 2, 3))
	b = pproftest.Bytes(b, 2, pproftest.Number(pproftest.Number(nil, 1, 7), 2, 5)) // not packed
	b = pproftest.Bytes(b, 2, pproftest.Number(nil, 2, 6))                         // no stack
	b = pproftest.Number(b, 9, 1700000000)                                         // time_nanos
	b = pproftest.Bytes(b, 99, []byte("from the future"))
	b = append(pproftest.Varint(b, 98<<3|1), 1, 2, 3, 4, 5, 6, 7, 8) // a fixed64
	b = append(pproftest.Varint(b, 97<<3|5), 1, 2, 3, 4)             // a fixed32
	for _, s := range []string{"", "allocs", "count", "f\x1b[2J"} {
		b = pproftest.Bytes(b, 6, []byte(s))
	}
	p, err := Read(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	if w := p.Measures[0].Weights(); w.Total != 11 || w.NoStack != 6 || p.Measures[0].Name != "allocs" {
		t.Errorf("%s: %d in all, %d with no stack; want allocs, 11 and 6", p.Measures[0].Name, w.Total, w.NoStack)
	}
	if len(p.Funcs) != 1 || p.Funcs[0].Name != "f\ufffd[2J" {
		t.Errorf("the functions are %+v, want one, with its escape taken out", p.Funcs)
	}
}

func TestReadRefusesWhatIsNotAProfile(t *testing.T) {
	small := pproftest.Small()
	negative := pproftest.Small()
	negative.Samples[0].Values[1] = -5
	short := pproftest.Small()
	short.Samples[2].Values = short.Samples[2].Values[:1]
	types := pproftest.Bytes(nil, 1, pproftest.Number(pproftest.Number(nil, 1, 1), 2, 2))
	for _, tc := range []struct {
		name string
		in   []byte
		want string
	}{
		{"nothing", nil, "it is empty"},
		{"text", []byte("heap profile: 1: 2 [3: 4] @ heapprofile\n"), `it is text and not a protocol buffer: it begins "heap profile: 1: 2 [3: 4"`},
		{"JSON", []byte(`{"meta": {}}`), "it is text"},
		{"cut short", small.Encode()[:40], "it ends in the middle of a field"},
		{"a bad gzip", []byte("\x1f\x8b\x00\x00"), "gzip: "},
		{"a gzip cut short", pproftest.Gzip(small.Encode())[:60], "gzip: "},
		{"no sample types", pproftest.Bytes(nil, 6, []byte("\x00x")), "it has no sample types"},
		{"a group", []byte{0x0b, 0x00}, "the wire type 3"},
		{"a number too long", bytes.Repeat([]byte{0xff}, 12), "a number is longer than ten bytes"},
		{"a value below zero", negative.Encode(), "sample 0 has the value -5: a difference of profiles"},
		{"too few values", short.Encode(), "sample 2 has 1 values for 2 sample types"},
		{"a string that is not there", append(types, 0), "string 1 of a table of 0"},
		{"a location that is not there", pproftest.Bytes(pproftest.Bytes(types, 2, pproftest.Number(pproftest.Number(nil, 1, 42), 2, 1)), 6, []byte("\x00")), "it has no sample types"},
	} {
		_, err := Read(bytes.NewReader(tc.in))
		if tc.name == "a string that is not there" || tc.name == "a location that is not there" {
			// These are whatever the reader finds first wrong: a refusal.
			if !errors.Is(err, ErrFormat) {
				t.Errorf("%s: Read = %v, want a refusal", tc.name, err)
			}
			continue
		}
		if !errors.Is(err, ErrFormat) || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: Read = %v, want a refusal with %q", tc.name, err, tc.want)
			continue
		}
		if strings.ContainsAny(err.Error(), "\n\x1b") || len(err.Error()) > 200 {
			t.Errorf("%s: the refusal is not one short line: %q", tc.name, err)
		}
	}
	many := pproftest.Bytes(nil, 6, nil)
	for range maxTypes + 1 {
		many = pproftest.Bytes(many, 1, nil)
	}
	if _, err := Read(bytes.NewReader(many)); !errors.Is(err, ErrFormat) || !strings.Contains(err.Error(), "it has 33 sample types, and no more than 32 are read") {
		t.Errorf("too many sample types: %v", err)
	}
	// A sample at a location, or of a function, the file does not have.
	b := pproftest.Bytes(types, 2, pproftest.Number(pproftest.Number(nil, 1, 42), 2, 1))
	for _, s := range []string{"", "cpu", "ns"} {
		b = pproftest.Bytes(b, 6, []byte(s))
	}
	if _, err := Read(bytes.NewReader(b)); !errors.Is(err, ErrFormat) || !strings.Contains(err.Error(), "sample 0 is at location 42, which the file does not have") {
		t.Errorf("a location that is not there: %v", err)
	}
	b = pproftest.Bytes(b, 4, pproftest.Bytes(pproftest.Number(nil, 1, 42), 4, pproftest.Number(nil, 1, 8)))
	if _, err := Read(bytes.NewReader(b)); !errors.Is(err, ErrFormat) || !strings.Contains(err.Error(), "a location is of function 8, which the file does not have") {
		t.Errorf("a function that is not there: %v", err)
	}
}

var sink [][]byte

//go:noinline
func allocateForTheHeapProfile() {
	for range 64 {
		sink = append(sink, make([]byte, 1<<20))
	}
}

//go:noinline
func spinForTheCPUProfile(until time.Time) (n int) {
	for time.Now().Before(until) {
		for i := range 1000 {
			n += i * i
		}
	}
	return n
}

// The profiles that Go's own runtime writes are read: a heap profile, with
// its four sample types, has the function that allocated, and a CPU profile
// the function that spun.
func TestReadsWhatTheGoRuntimeWrites(t *testing.T) {
	old := runtime.MemProfileRate
	runtime.MemProfileRate = 1
	allocateForTheHeapProfile()
	runtime.GC()
	runtime.MemProfileRate = old
	var heap bytes.Buffer
	if err := rpprof.Lookup("heap").WriteTo(&heap, 0); err != nil {
		t.Fatal(err)
	}
	sink = nil
	p, err := Read(&heap)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, m := range p.Measures {
		names = append(names, m.Name+"/"+m.Unit)
	}
	if got := strings.Join(names, " "); got != "alloc_objects/count alloc_space/bytes inuse_objects/count inuse_space/bytes" || p.Measures[p.Shown].Name != "inuse_space" {
		t.Errorf("the heap profile's measures are %q, the first shown %s", got, p.Measures[p.Shown].Name)
	}
	found := uint64(0)
	for s, v := range p.Measures[1].Self {
		for _, f := range p.Path(profile.StackID(s)) {
			if strings.HasSuffix(p.Funcs[f].Name, ".allocateForTheHeapProfile") {
				found += v
			}
		}
	}
	if found < 64<<20 {
		t.Errorf("allocateForTheHeapProfile has %d bytes of alloc_space on its stacks, want its 64 MiB", found)
	}

	if runtime.GOOS == "js" || runtime.GOOS == "wasip1" {
		return // the runtime samples no CPU there: the profile would be empty
	}
	var cpu bytes.Buffer
	if err := rpprof.StartCPUProfile(&cpu); err != nil {
		t.Skip("a CPU profile is being taken already:", err)
	}
	spinForTheCPUProfile(time.Now().Add(250 * time.Millisecond))
	rpprof.StopCPUProfile()
	if p, err = Read(&cpu); err != nil {
		t.Fatal(err)
	}
	if len(p.Measures) != 2 || p.Measures[1].Name != "cpu" || p.Measures[1].Unit != "nanoseconds" {
		t.Fatalf("the CPU profile's measures are %+v", p.Measures)
	}
	found = 0
	for s, v := range p.Measures[1].Self {
		for _, f := range p.Path(profile.StackID(s)) {
			if strings.HasSuffix(p.Funcs[f].Name, ".spinForTheCPUProfile") {
				found += v
				break
			}
		}
	}
	if w := p.Measures[1].Weights(); w.Total == 0 || found*2 < w.Total {
		t.Errorf("spinForTheCPUProfile is on %d ns of the %d ns sampled, want most of it", found, w.Total)
	}
}

// FuzzRead reads any bytes as a pprof profile. It never panics. What it
// refuses, it refuses as not a profile it reads (ErrFormat), in one line.
// What it reads is an untimed profile the rest of the program can trust: a
// measure for each sample type with a weight for each stack, each stack's
// caller before it and one frame shallower, and no control character in
// any name.
func FuzzRead(f *testing.F) {
	small := pproftest.Small().Encode()
	f.Add(small)
	f.Add(pproftest.Gzip(small))
	f.Add(small[:len(small)/2])
	f.Add([]byte("heap profile: 1: 2"))
	f.Add([]byte{0x0a, 0x04, 0x08, 0x01, 0x10, 0x02, 0x32, 0x00, 0x32, 0x01, 'a', 0x32, 0x01, 'b'})
	f.Add(pproftest.Bytes(pproftest.Bytes(nil, 1, nil), 2, pproftest.Bytes(nil, 2, []byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x01})))
	f.Fuzz(func(t *testing.T, data []byte) {
		p, err := Read(bytes.NewReader(data))
		if err != nil {
			if !errors.Is(err, ErrFormat) || strings.ContainsAny(err.Error(), "\n\x1b") {
				t.Fatalf("the refusal is %q", err)
			}
			return
		}
		if p.Timed() || p.Shown < 0 || p.Shown >= len(p.Measures) {
			t.Fatalf("the profile has %d measures, and shows number %d first", len(p.Measures), p.Shown)
		}
		for _, m := range p.Measures {
			if len(m.Self) != len(p.Stacks) || strings.IndexFunc(m.Name+m.Unit, unicode.IsControl) >= 0 {
				t.Fatalf("the measure %q in %q has %d weights for %d stacks", m.Name, m.Unit, len(m.Self), len(p.Stacks))
			}
			m.Weights()
		}
		for id, n := range p.Stacks {
			if n.Func < 0 || int(n.Func) >= len(p.Funcs) || n.Parent >= profile.StackID(id) || (n.Parent == profile.NoStack) != (n.Depth == 0) || (n.Parent != profile.NoStack && p.Stacks[n.Parent].Depth != n.Depth-1) {
				t.Fatalf("stack %d is %+v", id, n)
			}
		}
		for _, fn := range p.Funcs {
			if strings.IndexFunc(fn.Name+fn.File, unicode.IsControl) >= 0 {
				t.Fatalf("the function %q of %q has a control character", fn.Name, fn.File)
			}
		}
	})
}
