// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

// Package pproftest writes small pprof profiles for tests: the protocol
// buffer that the pprof reader reads, from a description of its samples.
package pproftest

import (
	"bytes"
	"compress/gzip"
)

// Frame is a function on a sample's stack. Frames that follow one with
// Inlined set were inlined into it: they share its location.
type Frame struct {
	Name, File string
	Line       int64
	Inlined    bool
	// Address makes a frame with no function: a location that was not
	// symbolized. Name and File are then the mapping's.
	Address uint64
}

// Sample is a stack, from the root to the leaf, and a value for each of the
// profile's sample types.
type Sample struct {
	Stack  []Frame
	Values []int64
}

// Profile is a pprof profile to write.
type Profile struct {
	Types   [][2]string // each a type and its unit
	Default string      // default_sample_type, or none
	Samples []Sample
}

// Varint appends a number as a protocol buffer writes it.
func Varint(b []byte, v uint64) []byte {
	for v >= 0x80 {
		b = append(b, byte(v)|0x80)
		v >>= 7
	}
	return append(b, byte(v))
}

// Number appends a number field.
func Number(b []byte, field int, v uint64) []byte {
	return Varint(Varint(b, uint64(field)<<3), v)
}

// Bytes appends a field of bytes: a string, or a message.
func Bytes(b []byte, field int, data []byte) []byte {
	return append(Varint(Varint(b, uint64(field)<<3|2), uint64(len(data))), data...)
}

// Encode returns the profile as a protocol buffer, not gzipped.
func (p Profile) Encode() []byte {
	strs, index := []string{""}, map[string]uint64{"": 0}
	str := func(s string) uint64 {
		if i, ok := index[s]; ok {
			return i
		}
		index[s] = uint64(len(strs))
		strs = append(strs, s)
		return index[s]
	}
	var out, functions, locs []byte
	funcs := map[Frame]uint64{}
	nextLocation := uint64(0)
	for _, t := range p.Types {
		out = Bytes(out, 1, Number(Number(nil, 1, str(t[0])), 2, str(t[1])))
	}
	for _, s := range p.Samples {
		// A location for each frame, or for a frame and what was inlined
		// into it: the lines of a location are innermost first.
		var ids []uint64
		for i := 0; i < len(s.Stack); {
			end := i + 1
			for end < len(s.Stack) && s.Stack[end-1].Inlined {
				end++
			}
			nextLocation++
			loc := Number(nil, 1, nextLocation)
			if s.Stack[i].Address != 0 {
				loc = Number(Number(loc, 2, 1), 3, s.Stack[i].Address)
			}
			for j := end - 1; j >= i && s.Stack[i].Address == 0; j-- {
				key := s.Stack[j]
				key.Inlined, key.Line = false, 0
				id, ok := funcs[key]
				if !ok {
					id = uint64(len(funcs) + 1)
					funcs[key] = id
					functions = Bytes(functions, 5, Number(Number(Number(Number(nil, 1, id), 2, str(key.Name)), 4, str(key.File)), 5, uint64(s.Stack[j].Line)))
				}
				loc = Bytes(loc, 4, Number(Number(nil, 1, id), 2, uint64(s.Stack[j].Line)))
			}
			locs = Bytes(locs, 4, loc)
			ids = append(ids, nextLocation)
			i = end
		}
		// Leaf first, and packed, as Go writes them.
		var packedIDs, packedValues []byte
		for i := len(ids) - 1; i >= 0; i-- {
			packedIDs = Varint(packedIDs, ids[i])
		}
		for _, v := range s.Values {
			packedValues = Varint(packedValues, uint64(v))
		}
		out = Bytes(out, 2, Bytes(Bytes(nil, 1, packedIDs), 2, packedValues))
	}
	out = Bytes(out, 3, Number(Number(nil, 1, 1), 5, str("/usr/lib/libexample.so")))
	out = append(append(out, locs...), functions...)
	preferred := uint64(0)
	if p.Default != "" {
		preferred = str(p.Default)
	}
	for _, s := range strs {
		out = Bytes(out, 6, []byte(s))
	}
	if preferred != 0 {
		out = Number(out, 14, preferred)
	}
	return out
}

// Gzip returns data gzipped, as pprof profiles are on disk.
func Gzip(data []byte) []byte {
	var b bytes.Buffer
	zw := gzip.NewWriter(&b)
	// Writing to a buffer does not fail.
	_, _ = zw.Write(data)
	_ = zw.Close()
	return b.Bytes()
}

// Small is a CPU profile of a few stacks, weighed by samples and by
// nanoseconds: main.main calls main.work, which has strings.Index inlined
// into it, and runtime.futex; and one sample is at an address with no
// function.
func Small() Profile {
	main := Frame{Name: "main.main", File: "/src/app/main.go", Line: 10}
	work := Frame{Name: "main.work", File: "/src/app/main.go", Line: 20}
	return Profile{
		Types: [][2]string{{"samples", "count"}, {"cpu", "nanoseconds"}},
		Samples: []Sample{
			{Stack: []Frame{main, work}, Values: []int64{3, 30_000_000}},
			{Stack: []Frame{main, {Name: "main.work", File: "/src/app/main.go", Line: 21, Inlined: true}, {Name: "strings.Index", File: "/go/src/strings/strings.go", Line: 5}}, Values: []int64{2, 20_000_000}},
			{Stack: []Frame{main, {Name: "runtime.futex", File: "/go/src/runtime/sys.s"}}, Values: []int64{4, 40_000_000}},
			{Stack: []Frame{main, work}, Values: []int64{1, 10_000_000}},
			{Stack: []Frame{{Address: 0x7f00dead}}, Values: []int64{1, 10_000_000}},
		},
	}
}
