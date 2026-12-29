// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

package ffprofile

import (
	"bytes"
	"compress/gzip"
	"errors"
	"os"
	"strings"
	"testing"
	"unicode"

	"nimbleterminal.dev/flamingo/internal/profile"
)

// FuzzRead reads any bytes as a profile. It never panics. What it refuses,
// it refuses as not a profile it reads (ErrFormat), in one line. What it
// reads is a profile the rest of the program can trust: an interval of at
// least a nanosecond, each thread's entries in time order with a count of at
// least one and a stack the profile has, each stack's caller before it and
// one frame shallower, and no control character in any name.
func FuzzRead(f *testing.F) {
	small, err := os.ReadFile("../../testdata/small.json")
	if err != nil {
		f.Fatal(err)
	}
	slice, err := os.ReadFile("../../testdata/chronon-slice.json")
	if err != nil {
		f.Fatal(err)
	}
	var zipped bytes.Buffer
	zw := gzip.NewWriter(&zipped)
	zw.Write(small)
	zw.Close()
	f.Add(small)
	f.Add(slice)
	f.Add(zipped.Bytes())
	f.Add(zipped.Bytes()[:zipped.Len()/2]) // cut short
	f.Add([]byte(`{}`))
	f.Add(bytes.Replace(small, []byte(`"name": "main", "isMainThread": true,`), []byte(`"name": "main", "isMainThread": true, "markers": {"length": 3, "startTime": [0, 2, 1], "endTime": [2, 5, 3], "data": [{"type": "OnCPU"}, {"type": "OffCPU"}, {"type": "GCCollecting"}]},`), 1))
	f.Add([]byte(`[1,2]`))
	f.Add([]byte(`{"meta":{"interval":1e-9,"preprocessedProfileVersion":57},"shared":{"stringArray":[]},"threads":[]}`))
	for _, edit := range [][2]string{
		{`"interval": 1,`, `"interval": 1e300,`},
		{`"timeDeltas": [2, 5, 33]`, `"timeDeltas": [2, 1e300, 33]`},
		{`"timeDeltas": [2, 5, 33]`, `"timeDeltas": [9e12, 9e12, 9e12]`},
		{`"weight": [3, 2, 1]`, `"weight": [1e300, -5, null]`},
		{`"stack": [1, 1, 2, 3, 3]`, `"stack": [1, null, 2, 3, 3]`},
		{`"length": 5`, `"length": 999999999999`},
		{`"length": 5`, `"length": -1`},
		{`"tid": 12`, `"tid": {"a": 1}`},
		{`"main.work"`, `"main.\u001b[2J\nwork"`},
		{`"prefix": [null, 0, null, 2]`, `"prefix": [null, 0, null, 3]`},
		{`"name": [0, 1]`, `"name": [0, -1]`},
		{`"fileName": [3, 3]`, `"fileName": [3, 99]`},
		{`"lineNumber": [9, 20]`, `"lineNumber": [-9, 1e3]`},
		{`"threads": [`, `"threads": [null,`},
	} {
		if !bytes.Contains(small, []byte(edit[0])) {
			f.Fatalf("small.json has no %q", edit[0])
		}
		f.Add(bytes.Replace(small, []byte(edit[0]), []byte(edit[1]), 1))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		p, err := Read(bytes.NewReader(data))
		if err != nil {
			if !errors.Is(err, ErrFormat) {
				t.Fatalf("Read: %v, which is not ErrFormat", err)
			}
			if strings.ContainsAny(err.Error(), "\n\r\x1b") {
				t.Fatalf("Read's error is not one clean line: %q", err)
			}
			return
		}
		if p.Interval < 1 {
			t.Fatalf("interval %d", p.Interval)
		}
		for id, n := range p.Stacks {
			if int(n.Func) < 0 || int(n.Func) >= len(p.Funcs) {
				t.Fatalf("stack %d has function %d of %d", id, n.Func, len(p.Funcs))
			}
			switch {
			case n.Parent == profile.NoStack:
				if n.Depth != 0 {
					t.Fatalf("root stack %d has depth %d", id, n.Depth)
				}
			case n.Parent < 0 || int(n.Parent) >= id || p.Stacks[n.Parent].Depth+1 != n.Depth:
				t.Fatalf("stack %d of depth %d has parent %d", id, n.Depth, n.Parent)
			}
		}
		clean := func(what, s string) {
			if strings.IndexFunc(s, unicode.IsControl) >= 0 {
				t.Fatalf("%s %q has a control character", what, s)
			}
		}
		for _, fn := range p.Funcs {
			clean("function", fn.Name)
			clean("file", fn.File)
			if fn.Line < 0 {
				t.Fatalf("function %q has line %d", fn.Name, fn.Line)
			}
		}
		for _, th := range p.Threads {
			// What was measured of a thread is stretches in time order
			// that do not touch, each of some length.
			for _, stretches := range [][]profile.Stretch{th.OffCPU, th.HasGIL, th.WaitingForGIL, th.Collecting} {
				for i, x := range stretches {
					if x.End <= x.Start || (i > 0 && x.Start <= stretches[i-1].End) {
						t.Fatalf("thread %d has the stretches %v", th.TID, stretches)
					}
				}
			}
			p.Runs(len(p.Threads) - 1)
			clean("thread", th.Name)
			clean("process", th.Process)
			for i, e := range th.Entries {
				if e.Count < 1 || (e.Stack != profile.NoStack && (e.Stack < 0 || int(e.Stack) >= len(p.Stacks))) {
					t.Fatalf("thread %d entry %d is %+v, with %d stacks", th.TID, i, e, len(p.Stacks))
				}
				if i > 0 && e.At < th.Entries[i-1].At {
					t.Fatalf("thread %d entry %d is at %d, before the one before it at %d", th.TID, i, e.At, th.Entries[i-1].At)
				}
			}
		}
	})
}
