// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

// Package ffprofile reads a profile in the Firefox Profiler's processed
// format, which Chronon writes with --format gecko.
package ffprofile

import (
	"bufio"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"unicode"

	"nimbleterminal.dev/flamingo/internal/profile"
)

// ErrFormat is wrapped by every error that says the input is not a profile
// this package reads.
var ErrFormat = errors.New("not a Firefox Profiler profile this program reads")

// version is the processed-profile version this package knows the shape of.
const version = 57

// intervalLabel is where Chronon says what its sampling interval really was,
// which meta.interval, the interval asked for, does not.
const intervalLabel = "chronon.sample_interval_ns"

// Only the fields that are used are named. Markers, libraries, pages,
// resources and native symbols are not read.
type (
	document struct {
		Meta *struct {
			Interval *float64 `json:"interval"` // ms
			Version  *int     `json:"preprocessedProfileVersion"`
			Capture  *struct {
				Processes []struct {
					Name        string            `json:"name"`
					Labels      map[string]string `json:"labels"`
					ThreadNames map[string]string `json:"threadNames"`
				} `json:"processes"`
			} `json:"chrononCapture"`
		} `json:"meta"`
		Shared *struct {
			Strings *[]string `json:"stringArray"`
		} `json:"shared"`
		Threads *[]thread `json:"threads"`
	}
	thread struct {
		Name    string `json:"name"`
		PID     id     `json:"pid"`
		TID     id     `json:"tid"`
		Process string `json:"processName"`
		Samples struct {
			Stack  []*int     `json:"stack"`
			Deltas []float64  `json:"timeDeltas"` // ms since the sample before
			Weight []*float64 `json:"weight"`
			Length int        `json:"length"`
		} `json:"samples"`
		Stacks struct {
			Frame  []int  `json:"frame"`
			Prefix []*int `json:"prefix"`
		} `json:"stackTable"`
		Frames struct {
			Func []int `json:"func"`
		} `json:"frameTable"`
		Funcs struct {
			Name []int  `json:"name"`
			File []*int `json:"fileName"`
			Line []*int `json:"lineNumber"`
		} `json:"funcTable"`
	}
)

// id is a process or thread id, which writers give as a number or as a
// string of one. Anything else is 0.
type id int64

func (v *id) UnmarshalJSON(b []byte) error {
	s := strings.Trim(string(b), `"`)
	if n, err := strconv.ParseInt(s, 10, 64); err == nil {
		*v = id(n)
	}
	return nil
}

func bad(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrFormat}, args...)...)
}

// Read reads a profile, gzipped or not.
func Read(r io.Reader) (*profile.Profile, error) {
	br := bufio.NewReader(r)
	if magic, _ := br.Peek(2); len(magic) == 2 && magic[0] == 0x1f && magic[1] == 0x8b {
		zr, err := gzip.NewReader(br)
		if err != nil {
			return nil, bad("gzip: %v", err)
		}
		defer zr.Close()
		return read(zr)
	}
	return read(br)
}

func read(r io.Reader) (*profile.Profile, error) {
	var doc document
	if err := json.NewDecoder(r).Decode(&doc); err != nil {
		var syntax *json.SyntaxError
		var kind *json.UnmarshalTypeError
		if errors.As(err, &syntax) || errors.As(err, &kind) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			return nil, bad("the JSON does not have the format's shape: %v", err)
		}
		// Whatever else stopped the reading, a gzip stream that is
		// damaged say, what there is is no profile.
		return nil, bad("it could not be read: %v", err)
	}
	switch {
	case doc.Meta == nil || doc.Meta.Version == nil:
		return nil, bad("no meta.preprocessedProfileVersion")
	case *doc.Meta.Version != version:
		return nil, bad("preprocessedProfileVersion is %d, and only %d is known", *doc.Meta.Version, version)
	case doc.Threads == nil:
		return nil, bad("no threads")
	case doc.Shared == nil || doc.Shared.Strings == nil:
		return nil, bad("no shared.stringArray")
	}

	// The interval, in ns and in ms, and whether it is Chronon's measured
	// one, which is also the unit of its weights.
	intervalMS, measured := 0.0, false
	threadNames := map[string]string{}
	processName := ""
	if c := doc.Meta.Capture; c != nil {
		for _, proc := range c.Processes {
			if ns, err := strconv.ParseFloat(proc.Labels[intervalLabel], 64); err == nil && ns >= 1 && !measured {
				intervalMS, measured = ns/1e6, true
			}
			for tid, name := range proc.ThreadNames {
				threadNames[tid] = name
			}
			if processName == "" {
				processName = proc.Name
			}
		}
	}
	if !measured {
		if doc.Meta.Interval == nil {
			return nil, bad("no meta.interval")
		}
		intervalMS = *doc.Meta.Interval
	}
	interval, ok := nanos(intervalMS)
	if !ok || interval < 1 {
		return nil, bad("a sampling interval of %v ms", intervalMS)
	}

	p := &profile.Profile{Interval: interval}
	funcIDs := map[profile.Func]profile.FuncID{}
	stringsArray := *doc.Shared.Strings
	for i := range *doc.Threads {
		t := &(*doc.Threads)[i]
		out := profile.Thread{PID: int64(t.PID), TID: int64(t.TID), Name: t.Name, Process: t.Process}
		if name := threadNames[strconv.FormatInt(out.TID, 10)]; name != "" {
			out.Name = name
		}
		if out.Process == "" {
			out.Process = processName
		}
		out.Name, out.Process = clean(out.Name), clean(out.Process)
		wrong := func(format string, args ...any) error {
			return bad("thread %q (tid %d): %s", t.Name, out.TID, fmt.Sprintf(format, args...))
		}

		// The thread's functions, as the profile's.
		funcs := make([]profile.FuncID, len(t.Funcs.Name))
		for j, name := range t.Funcs.Name {
			if name < 0 || name >= len(stringsArray) {
				return nil, wrong("function %d has name %d, and there are %d strings", j, name, len(stringsArray))
			}
			f := profile.Func{Name: clean(stringsArray[name])}
			if j < len(t.Funcs.File) && t.Funcs.File[j] != nil {
				file := *t.Funcs.File[j]
				if file < 0 || file >= len(stringsArray) {
					return nil, wrong("function %d has file name %d, and there are %d strings", j, file, len(stringsArray))
				}
				f.File = clean(stringsArray[file])
			}
			if j < len(t.Funcs.Line) && t.Funcs.Line[j] != nil && *t.Funcs.Line[j] > 0 {
				f.Line = *t.Funcs.Line[j]
			}
			id, ok := funcIDs[f]
			if !ok {
				id = profile.FuncID(len(p.Funcs))
				p.Funcs = append(p.Funcs, f)
				funcIDs[f] = id
			}
			funcs[j] = id
		}
		// Its stacks, as nodes of the profile's tree of functions: frames
		// of one function on different lines become one node.
		if len(t.Stacks.Prefix) < len(t.Stacks.Frame) {
			return nil, wrong("the stack table has %d frames and %d prefixes", len(t.Stacks.Frame), len(t.Stacks.Prefix))
		}
		stacks := make([]profile.StackID, len(t.Stacks.Frame))
		for j, frame := range t.Stacks.Frame {
			if frame < 0 || frame >= len(t.Frames.Func) {
				return nil, wrong("stack %d has frame %d, and there are %d", j, frame, len(t.Frames.Func))
			}
			fn := t.Frames.Func[frame]
			if fn < 0 || fn >= len(funcs) {
				return nil, wrong("frame %d has function %d, and there are %d", frame, fn, len(funcs))
			}
			parent := profile.NoStack
			if prefix := t.Stacks.Prefix[j]; prefix != nil {
				if *prefix < 0 || *prefix >= j {
					return nil, wrong("stack %d has prefix %d, which is not an earlier stack", j, *prefix)
				}
				parent = stacks[*prefix]
			}
			stacks[j] = p.Intern(parent, funcs[fn])
		}
		// Its samples.
		n := t.Samples.Length
		switch {
		case n < 0 || len(t.Samples.Stack) < n || len(t.Samples.Deltas) < n:
			return nil, wrong("%d samples, with %d stacks and %d time deltas", n, len(t.Samples.Stack), len(t.Samples.Deltas))
		case t.Samples.Weight != nil && len(t.Samples.Weight) < n:
			return nil, wrong("%d samples, with %d weights", n, len(t.Samples.Weight))
		}
		out.Entries = make([]profile.Entry, n)
		at := 0.0 // ms
		for j := range n {
			delta := t.Samples.Deltas[j]
			if delta < 0 {
				return nil, wrong("sample %d is %v ms before the one before it", j, -delta)
			}
			at += delta
			ns, ok := nanos(at)
			if !ok {
				return nil, wrong("sample %d is at %v ms, which is past what a time can hold", j, at)
			}
			e := profile.Entry{At: ns, Count: 1, Stack: profile.NoStack}
			if s := t.Samples.Stack[j]; s != nil {
				if *s < 0 || *s >= len(stacks) {
					return nil, wrong("sample %d has stack %d, and there are %d", j, *s, len(stacks))
				}
				e.Stack = stacks[*s]
			}
			if t.Samples.Weight != nil && t.Samples.Weight[j] != nil {
				w := *t.Samples.Weight[j]
				if measured {
					w /= intervalMS
				}
				e.Count = int32(min(max(math.Round(w), 1), math.MaxInt32))
			}
			out.Entries[j] = e
		}
		p.Threads = append(p.Threads, out)
	}
	return p, nil
}

// clean returns a name with each control character replaced by the
// replacement mark. Names are the profiled program's, and are written to a
// terminal, where an escape sequence or a line break in one would be obeyed.
func clean(s string) string {
	if strings.IndexFunc(s, unicode.IsControl) < 0 {
		return s
	}
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return unicode.ReplacementChar
		}
		return r
	}, s)
}

// nanos returns ms milliseconds as whole nanoseconds, and whether they fit.
func nanos(ms float64) (uint64, bool) {
	ns := math.Round(ms * 1e6)
	if !(ns >= 0) || ns >= 1<<63 {
		return 0, false
	}
	return uint64(ns), true
}
