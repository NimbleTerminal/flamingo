// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

// Package folded reads folded stacks: the lines that the FlameGraph scripts,
// inferno and many profilers write, a stack and a count each.
//
//	main;work;compute 42
//
// The frames are from the root to the leaf, with semicolons between them,
// and the count is the last thing on the line. Nothing says when a sample
// was taken, so the profile it reads has no times (profile.Profile.Measures).
package folded

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	"nimbleterminal.dev/flamingo/internal/profile"
)

// ErrFormat is wrapped by every error that says the input is not folded
// stacks this package reads.
var ErrFormat = errors.New("not folded stacks this program reads")

// maxLine is the longest line read: a stack some thousands of frames deep.
const maxLine = 4 << 20

func bad(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrFormat}, args...)...)
}

// Read reads folded stacks, gzipped or not.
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

// Line reports whether a line is one of folded stacks: text, with a count
// of whole samples after its last space. It is how a file is told from one
// of another format by its first line.
func Line(line []byte) bool {
	_, _, err := split(bytes.TrimRight(line, "\r"))
	return err == nil
}

// split cuts a line into its stack and its count.
func split(line []byte) (stack string, count uint64, err error) {
	if !utf8.Valid(line) {
		return "", 0, errors.New("is not text")
	}
	text := strings.TrimRight(string(line), " \t")
	at := strings.LastIndexAny(text, " \t")
	digits := text[at+1:]
	if digits == "" {
		return "", 0, errors.New("is empty")
	}
	// A count is digits and nothing else: not a sign, and not a fraction,
	// which some writers give and would be rounded here if it were taken.
	for _, c := range digits {
		if c < '0' || c > '9' {
			return "", 0, fmt.Errorf("has no count of samples at its end, but %q", clip(digits))
		}
	}
	if count, err = strconv.ParseUint(digits, 10, 64); err != nil {
		return "", 0, fmt.Errorf("has a count that is too large, %q", clip(digits))
	}
	return strings.TrimRight(text[:max(at, 0)], " \t"), count, nil
}

// clip is the start of a piece of a file, to quote in a refusal.
func clip(s string) string {
	s = profile.CleanName(s)
	if len(s) > 40 {
		s = strings.ToValidUTF8(s[:40], "") + "…"
	}
	return s
}

func read(r io.Reader) (*profile.Profile, error) {
	p := &profile.Profile{Interval: 1}
	funcs := map[string]profile.FuncID{}
	var self []uint64
	none, lines, total := uint64(0), 0, uint64(0)
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64<<10), maxLine)
	for n := 1; sc.Scan(); n++ {
		line := bytes.TrimRight(sc.Bytes(), "\r")
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		stack, count, err := split(line)
		if err != nil {
			return nil, bad("line %d %v", n, err)
		}
		lines++
		if total += count; total < count {
			return nil, bad("the counts add up to more than %d", uint64(math.MaxUint64))
		}
		if stack == "" {
			none += count
			continue
		}
		s := profile.NoStack
		for _, frame := range strings.Split(stack, ";") {
			name := profile.CleanName(frame)
			f, ok := funcs[name]
			if !ok {
				f = profile.FuncID(len(p.Funcs))
				p.Funcs = append(p.Funcs, profile.Func{Name: name})
				funcs[name] = f
			}
			s = p.Intern(s, f)
		}
		for len(self) < len(p.Stacks) {
			self = append(self, 0)
		}
		self[s] += count
	}
	switch err := sc.Err(); {
	case errors.Is(err, bufio.ErrTooLong):
		return nil, bad("a line is longer than %d bytes", maxLine)
	case err != nil:
		return nil, bad("it could not be read: %v", err)
	case lines == 0:
		return nil, bad("it has no lines")
	}
	p.Measures = []profile.Measure{{Name: "samples", Unit: "count", Self: self, NoStack: none}}
	return p, nil
}
