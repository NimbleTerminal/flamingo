// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

// Package pprof reads a profile in pprof's format, which Go's runtime/pprof
// and net/http/pprof write: a protocol buffer of the message Profile in
// github.com/google/pprof/proto/profile.proto, gzipped or not.
//
// A pprof profile says how much each stack weighs, in each of its sample
// types, and not when: the profile it reads has no times
// (profile.Profile.Measures), a measure for each sample type.
//
// The decoder is this package's own and reads that one message. Labels,
// mappings' addresses, comments and the fields it does not know are passed
// over; text in the formats older tools wrote is refused.
package pprof

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"math"
	"unicode/utf8"

	"nimbleterminal.dev/flamingo/internal/profile"
)

// ErrFormat is wrapped by every error that says the input is not a pprof
// profile this package reads.
var ErrFormat = errors.New("not a pprof profile this program reads")

// maxTypes is the most sample types a profile may have. Go's have two to
// four. Each is a number for every stack, so a file that claimed thousands
// could ask for far more memory than its size.
const maxTypes = 32

func bad(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrFormat}, args...)...)
}

// Read reads a pprof profile, gzipped or not.
func Read(r io.Reader) (*profile.Profile, error) {
	br := bufio.NewReader(r)
	if magic, _ := br.Peek(2); len(magic) == 2 && magic[0] == 0x1f && magic[1] == 0x8b {
		zr, err := gzip.NewReader(br)
		if err != nil {
			return nil, bad("gzip: %v", err)
		}
		defer zr.Close()
		data, err := io.ReadAll(zr)
		if err != nil {
			return nil, bad("gzip: %v", err)
		}
		return decode(data)
	}
	data, err := io.ReadAll(br)
	if err != nil {
		return nil, bad("it could not be read: %v", err)
	}
	return decode(data)
}

// The wire types of a protocol buffer's fields.
const (
	wireVarint  = 0
	wireFixed64 = 1
	wireBytes   = 2
	wireFixed32 = 5
)

// field is one field of a message: its number, and its value as a number or
// as bytes, by its wire type.
type field struct {
	num  uint64
	wire uint64
	n    uint64
	data []byte
}

// errShort is a message that ends in the middle of a field.
var errShort = errors.New("it ends in the middle of a field")

func varint(b []byte) (v uint64, rest []byte, err error) {
	for shift := uint(0); shift < 64; shift += 7 {
		if len(b) == 0 {
			return 0, nil, errShort
		}
		c := b[0]
		b = b[1:]
		v |= uint64(c&0x7f) << shift
		if c < 0x80 {
			return v, b, nil
		}
	}
	return 0, nil, errors.New("a number is longer than ten bytes")
}

// next reads the field at the start of b.
func next(b []byte) (f field, rest []byte, err error) {
	key, b, err := varint(b)
	if err != nil {
		return f, nil, err
	}
	f.num, f.wire = key>>3, key&7
	switch f.wire {
	case wireVarint:
		f.n, b, err = varint(b)
	case wireFixed64:
		if len(b) < 8 {
			return f, nil, errShort
		}
		b = b[8:]
	case wireFixed32:
		if len(b) < 4 {
			return f, nil, errShort
		}
		b = b[4:]
	case wireBytes:
		var size uint64
		if size, b, err = varint(b); err == nil {
			if size > uint64(len(b)) {
				return f, nil, errShort
			}
			f.data, b = b[:size], b[size:]
		}
	default:
		return f, nil, fmt.Errorf("field %d has the wire type %d, which is not one of a protocol buffer's", f.num, f.wire)
	}
	return f, b, err
}

// each calls do for every field of a message.
func each(b []byte, do func(field) error) error {
	for len(b) > 0 {
		f, rest, err := next(b)
		if err != nil {
			return err
		}
		if err := do(f); err != nil {
			return err
		}
		b = rest
	}
	return nil
}

// numbers adds a repeated number field's values to out: one, or packed,
// many in the bytes of one field.
func numbers(f field, out []uint64) ([]uint64, error) {
	if f.wire != wireBytes {
		return append(out, f.n), nil
	}
	for b := f.data; len(b) > 0; {
		v, rest, err := varint(b)
		if err != nil {
			return nil, err
		}
		out, b = append(out, v), rest
	}
	return out, nil
}

// What is read of the messages. Strings are indexes into the string table.
type (
	valueType struct{ kind, unit uint64 }
	sample    struct{ locations, values []uint64 }
	line      struct{ function uint64 }
	location  struct {
		mapping, address uint64
		lines            []line
	}
	function struct{ name, system, file, start uint64 }
)

func decode(data []byte) (*profile.Profile, error) {
	switch {
	case len(data) == 0:
		return nil, bad("it is empty")
	case isText(data):
		// The profiles older tools wrote are text. They are not read.
		line, _, _ := bytes.Cut(bytes.TrimLeft(data, " \t\r\n"), []byte("\n"))
		return nil, bad("it is text and not a protocol buffer: it begins %q", profile.CleanName(string(line[:min(len(line), 24)])))
	}
	var (
		types     []valueType
		samples   []sample
		strs      []string
		preferred uint64
		locations = map[uint64]location{}
		functions = map[uint64]function{}
		mappings  = map[uint64]uint64{} // the file of each
	)
	err := each(data, func(f field) (err error) {
		switch f.num {
		case 1: // sample_type
			var t valueType
			err = each(f.data, func(f field) error {
				switch f.num {
				case 1:
					t.kind = f.n
				case 2:
					t.unit = f.n
				}
				return nil
			})
			types = append(types, t)
		case 2: // sample
			var s sample
			err = each(f.data, func(f field) (err error) {
				switch f.num {
				case 1:
					s.locations, err = numbers(f, s.locations)
				case 2:
					s.values, err = numbers(f, s.values)
				}
				return err
			})
			samples = append(samples, s)
		case 3: // mapping
			var id, file uint64
			err = each(f.data, func(f field) error {
				switch f.num {
				case 1:
					id = f.n
				case 5:
					file = f.n
				}
				return nil
			})
			mappings[id] = file
		case 4: // location
			var id uint64
			var l location
			err = each(f.data, func(f field) error {
				switch f.num {
				case 1:
					id = f.n
				case 2:
					l.mapping = f.n
				case 3:
					l.address = f.n
				case 4:
					var ln line
					if err := each(f.data, func(f field) error {
						if f.num == 1 {
							ln.function = f.n
						}
						return nil
					}); err != nil {
						return err
					}
					l.lines = append(l.lines, ln)
				}
				return nil
			})
			locations[id] = l
		case 5: // function
			var id uint64
			var fn function
			err = each(f.data, func(f field) error {
				switch f.num {
				case 1:
					id = f.n
				case 2:
					fn.name = f.n
				case 3:
					fn.system = f.n
				case 4:
					fn.file = f.n
				case 5:
					fn.start = f.n
				}
				return nil
			})
			functions[id] = fn
		case 6: // string_table
			if f.wire != wireBytes {
				return errors.New("the string table holds something that is not a string")
			}
			strs = append(strs, string(f.data))
		case 14: // default_sample_type
			preferred = f.n
		}
		return err
	})
	switch {
	case err != nil:
		return nil, bad("it is not a protocol buffer of a profile: %v", err)
	case len(types) == 0:
		return nil, bad("it has no sample types")
	case len(types) > maxTypes:
		return nil, bad("it has %d sample types, and no more than %d are read", len(types), maxTypes)
	}
	str := func(i uint64) (string, error) {
		if i >= uint64(len(strs)) {
			return "", bad("string %d of a table of %d", i, len(strs))
		}
		return profile.CleanName(strs[i]), nil
	}

	p := &profile.Profile{Interval: 1, Measures: make([]profile.Measure, len(types)), Shown: len(types) - 1}
	for i, t := range types {
		m := &p.Measures[i]
		if m.Name, err = str(t.kind); err != nil {
			return nil, err
		}
		if m.Unit, err = str(t.unit); err != nil {
			return nil, err
		}
		// The file may name the type to show first. With none named it is
		// the last, as pprof's own tools have it.
		if preferred != 0 && t.kind == preferred {
			p.Shown = i
		}
	}

	// A function of the file is a function of the profile, and a location
	// with no function, which was not symbolized, is one named by its
	// address.
	funcs, unnamed := map[uint64]profile.FuncID{}, map[uint64]profile.FuncID{}
	funcOf := func(id uint64) (profile.FuncID, error) {
		if f, ok := funcs[id]; ok {
			return f, nil
		}
		fn, ok := functions[id]
		if !ok {
			return 0, bad("a location is of function %d, which the file does not have", id)
		}
		name, err := str(fn.name)
		if err == nil && name == "" {
			name, err = str(fn.system)
		}
		if err != nil {
			return 0, err
		}
		file, err := str(fn.file)
		if err != nil {
			return 0, err
		}
		f := profile.FuncID(len(p.Funcs))
		p.Funcs = append(p.Funcs, profile.Func{Name: name, File: file, Line: int(min(fn.start, math.MaxInt32))})
		funcs[id] = f
		return f, nil
	}
	addressOf := func(id uint64, l location) (profile.FuncID, error) {
		if f, ok := unnamed[id]; ok {
			return f, nil
		}
		file := ""
		if at, ok := mappings[l.mapping]; ok {
			if file, err = str(at); err != nil {
				return 0, err
			}
		}
		f := profile.FuncID(len(p.Funcs))
		p.Funcs = append(p.Funcs, profile.Func{Name: fmt.Sprintf("0x%x", l.address), File: file})
		unnamed[id] = f
		return f, nil
	}

	self := make([][]uint64, len(types))
	for n, s := range samples {
		if len(s.values) != len(types) {
			return nil, bad("sample %d has %d values for %d sample types", n, len(s.values), len(types))
		}
		// A sample's locations are from the leaf to the root, and a
		// location's lines from the innermost of the functions inlined
		// there to the one that holds them.
		stack := profile.NoStack
		for i := len(s.locations) - 1; i >= 0; i-- {
			l, ok := locations[s.locations[i]]
			if !ok {
				return nil, bad("sample %d is at location %d, which the file does not have", n, s.locations[i])
			}
			if len(l.lines) == 0 {
				f, err := addressOf(s.locations[i], l)
				if err != nil {
					return nil, err
				}
				stack = p.Intern(stack, f)
			}
			for j := len(l.lines) - 1; j >= 0; j-- {
				f, err := funcOf(l.lines[j].function)
				if err != nil {
					return nil, err
				}
				stack = p.Intern(stack, f)
			}
		}
		for i, v := range s.values {
			// A value is a signed number, and a difference of two
			// profiles has ones below zero: there is no such weight.
			if int64(v) < 0 {
				return nil, bad("sample %d has the value %d: a difference of profiles, not a profile", n, int64(v))
			}
			at := &p.Measures[i].NoStack
			if stack != profile.NoStack {
				for len(self[i]) <= int(stack) {
					self[i] = append(self[i], 0)
				}
				at = &self[i][stack]
			}
			if *at += v; *at < v {
				return nil, bad("the values of %s add up to more than %d", p.Measures[i].Name, uint64(math.MaxUint64))
			}
		}
	}
	for i := range p.Measures {
		p.Measures[i].Self = append(self[i], make([]uint64, len(p.Stacks)-len(self[i]))...)
		total := p.Measures[i].NoStack
		for _, v := range p.Measures[i].Self {
			if total += v; total < v {
				return nil, bad("the values of %s add up to more than %d", p.Measures[i].Name, uint64(math.MaxUint64))
			}
		}
	}
	return p, nil
}

// isText reports whether data is plainly text and not a protocol buffer:
// its start has no byte that text has not.
func isText(data []byte) bool {
	head := data[:min(len(data), 64)]
	return utf8.Valid(head) && bytes.IndexFunc(head, func(r rune) bool { return r < ' ' && r != '\n' && r != '\r' && r != '\t' }) < 0
}
