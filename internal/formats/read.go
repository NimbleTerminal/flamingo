// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

// Package formats reads a profile in any of the formats the program knows,
// telling which it is from its bytes and not from its file's name.
package formats

import (
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"

	"nimbleterminal.dev/flamingo/internal/ffprofile"
	"nimbleterminal.dev/flamingo/internal/folded"
	"nimbleterminal.dev/flamingo/internal/pprof"
	"nimbleterminal.dev/flamingo/internal/profile"
)

// ErrFormat is wrapped by an error that says the input is in no format the
// program reads. A refusal by the reader of the format it was taken for
// wraps that reader's own ErrFormat: Refused reports either.
var ErrFormat = errors.New("not a profile this program reads")

// Refused reports whether an error is a reader's refusal of what it was
// given: something to say in one line, and no failure of the program.
func Refused(err error) bool {
	return errors.Is(err, ErrFormat) || errors.Is(err, ffprofile.ErrFormat) || errors.Is(err, folded.ErrFormat) || errors.Is(err, pprof.ErrFormat)
}

// Read reads a profile, gzipped or not: Firefox Profiler JSON, which is
// timed, or folded stacks or pprof, which are not (profile.Profile.Timed).
//
// What is not gzip, or what the gzip holds, is JSON if it begins with a
// brace, folded stacks if its first line is a stack and a count, and
// otherwise taken for pprof, which is a protocol buffer and has no mark of
// its own.
func Read(r io.Reader) (*profile.Profile, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("%w: it could not be read: %v", ErrFormat, err)
	}
	if len(data) >= 2 && data[0] == 0x1f && data[1] == 0x8b {
		zr, err := gzip.NewReader(bytes.NewReader(data))
		if err != nil {
			return nil, fmt.Errorf("%w: gzip: %v", ErrFormat, err)
		}
		if data, err = io.ReadAll(zr); err != nil {
			return nil, fmt.Errorf("%w: gzip: %v", ErrFormat, err)
		}
	}
	text := bytes.TrimLeft(data, " \t\r\n")
	first, _, _ := bytes.Cut(text, []byte("\n"))
	switch {
	case len(text) == 0:
		return nil, fmt.Errorf("%w: it is empty", ErrFormat)
	case text[0] == '{':
		return ffprofile.Read(bytes.NewReader(data))
	case folded.Line(first):
		return folded.Read(bytes.NewReader(data))
	}
	p, err := pprof.Read(bytes.NewReader(data))
	if err != nil {
		// It was taken for pprof for want of anything else, so the
		// refusal says what else it is not.
		return nil, fmt.Errorf("%w: it is not JSON, its first line is not a folded stack and a count, and it is %w", ErrFormat, err)
	}
	return p, nil
}
