// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

package folded

import (
	"bytes"
	"compress/gzip"
	"errors"
	"strings"
	"testing"
	"unicode"

	"nimbleterminal.dev/flamingo/internal/profile"
)

const sample = `main;work;compute 42
main;work 8

main;wait;runtime.futex 100
main;work;compute 3
idle  7
 5
`

// stacks is a profile's weights by stack, the frames joined as they were
// written.
func stacks(p *profile.Profile) map[string]uint64 {
	out := map[string]uint64{}
	for s, v := range p.Measures[0].Self {
		if v > 0 {
			var names []string
			for _, f := range p.Path(profile.StackID(s)) {
				names = append(names, p.Funcs[f].Name)
			}
			out[strings.Join(names, ";")] = v
		}
	}
	return out
}

func TestReadAddsUpTheStacks(t *testing.T) {
	p, err := Read(strings.NewReader(sample))
	if err != nil {
		t.Fatal(err)
	}
	if p.Timed() || len(p.Threads) != 0 || len(p.Measures) != 1 || p.Measures[0].Name != "samples" || p.Measures[0].Unit != "count" {
		t.Fatalf("the profile is timed %v, with %d threads and the measures %+v; want untimed, of samples counted", p.Timed(), len(p.Threads), p.Measures)
	}
	want := map[string]uint64{"main;work;compute": 45, "main;work": 8, "main;wait;runtime.futex": 100, "idle": 7}
	got := stacks(p)
	if len(got) != len(want) {
		t.Errorf("stacks %v, want %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s weighs %d, want %d", k, got[k], v)
		}
	}
	// A count with no stack is weight with no stack.
	if w := p.Measures[0].Weights(); w.NoStack != 5 || w.Total != 165 {
		t.Errorf("%d of %d with no stack, want 5 of 165", w.NoStack, w.Total)
	}
	if len(p.Funcs) != 6 || len(p.Stacks) != 6 || len(p.Measures[0].Self) != len(p.Stacks) {
		t.Errorf("%d functions, %d stacks, %d weights; want 6 of each: a frame is a function by its name", len(p.Funcs), len(p.Stacks), len(p.Measures[0].Self))
	}
}

func TestReadGzipAndCarriageReturns(t *testing.T) {
	var zipped bytes.Buffer
	zw := gzip.NewWriter(&zipped)
	zw.Write([]byte(strings.ReplaceAll(sample, "\n", "\r\n")))
	zw.Close()
	p, err := Read(&zipped)
	if err != nil {
		t.Fatal(err)
	}
	if got := stacks(p)["main;work;compute"]; got != 45 {
		t.Errorf("gzipped, with carriage returns: main;work;compute weighs %d, want 45", got)
	}
}

// A frame's name is the profiled program's: its control characters do not
// reach the screen, and a frame of no name is one too.
func TestReadCleansNames(t *testing.T) {
	p, err := Read(strings.NewReader("main;a\x1b[2Jb;;c\td 1\n"))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range p.Funcs {
		names = append(names, f.Name)
		if strings.IndexFunc(f.Name, unicode.IsControl) >= 0 {
			t.Errorf("the name %q has a control character", f.Name)
		}
	}
	if len(names) != 4 || names[1] != "a\ufffd[2Jb" || names[2] != "" || names[3] != "c\ufffdd" {
		t.Errorf("the names are %q", names)
	}
}

func TestReadRefusesWhatIsNotFoldedStacks(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"", "it has no lines"},
		{"\n \n\t\n", "it has no lines"},
		{"main;work 3\nmain;work\n", `line 2 has no count of samples at its end, but "main;work"`},
		{"main;work 1.5\n", `line 1 has no count of samples at its end, but "1.5"`},
		{"main;work -3\n", `line 1 has no count of samples at its end, but "-3"`},
		{"main 99999999999999999999999\n", "line 1 has a count that is too large"},
		{"main 18446744073709551615\nmain 1\n", "the counts add up to more than"},
		{"main;\xff\xfe 3\n", "line 1 is not text"},
		{`{"meta": {}}` + "\n", "line 1 has no count"},
		{"a 1\n" + strings.Repeat("x", maxLine+10) + " 1\n", "a line is longer than"},
		{"\x1f\x8bnot gzip", "gzip: "},
	} {
		_, err := Read(strings.NewReader(tc.in))
		if !errors.Is(err, ErrFormat) || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("Read(%.30q) = %v, want a refusal with %q", tc.in, err, tc.want)
			continue
		}
		if strings.Contains(err.Error(), "\n") || len(err.Error()) > 200 {
			t.Errorf("the refusal of %.30q is not one short line: %q", tc.in, err)
		}
	}
}

func TestLineTellsAFoldedStack(t *testing.T) {
	for line, want := range map[string]bool{
		"main;work 3": true, "main 0": true, "a b c;d e 12\r": true, " 5": true,
		"main;work": false, "": false, `{"meta": {`: false, "\x0a\x04cpu\x12": false, "main 1.5": false, "\xff 3": false,
	} {
		if got := Line([]byte(line)); got != want {
			t.Errorf("Line(%q) = %v, want %v", line, got, want)
		}
	}
}

// FuzzRead reads any bytes as folded stacks. It never panics. What it
// refuses, it refuses as not folded stacks (ErrFormat), in one line. What
// it reads is an untimed profile the rest of the program can trust: one
// measure with a weight for each stack, each stack's caller before it and
// one frame shallower, and no control character in any name.
func FuzzRead(f *testing.F) {
	f.Add([]byte(sample))
	f.Add([]byte("a;b;c 1\na;b 2\r\n;; 3\n 4"))
	f.Add([]byte("main 18446744073709551615\nmain 1\n"))
	f.Add([]byte("\x1f\x8b\x08\x00"))
	f.Add([]byte("a\x00b;c\x1b[0m 7"))
	f.Fuzz(func(t *testing.T, data []byte) {
		p, err := Read(bytes.NewReader(data))
		if err != nil {
			if !errors.Is(err, ErrFormat) || strings.Contains(err.Error(), "\n") {
				t.Fatalf("the refusal is %q", err)
			}
			return
		}
		if p.Timed() || len(p.Measures) != 1 || len(p.Measures[0].Self) > len(p.Stacks) {
			t.Fatalf("the profile has %d measures of %d weights for %d stacks", len(p.Measures), len(p.Measures[0].Self), len(p.Stacks))
		}
		for id, n := range p.Stacks {
			if n.Func < 0 || int(n.Func) >= len(p.Funcs) || n.Parent >= profile.StackID(id) || (n.Parent == profile.NoStack) != (n.Depth == 0) || (n.Parent != profile.NoStack && p.Stacks[n.Parent].Depth != n.Depth-1) {
				t.Fatalf("stack %d is %+v", id, n)
			}
		}
		for _, fn := range p.Funcs {
			if strings.IndexFunc(fn.Name, unicode.IsControl) >= 0 {
				t.Fatalf("the name %q has a control character", fn.Name)
			}
		}
		p.Measures[0].Weights()
	})
}
