// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

package profile_test

import (
	"encoding/binary"
	"math"
	"strings"
	"testing"

	. "nimbleterminal.dev/flamingo/internal/profile"
)

// fuzzNames are the functions of a fuzzed profile: Go and not, waiting and
// not, with a file and without.
var fuzzNames = []Func{
	{Name: "main.main", File: "main.go", Line: 10}, {Name: "go/printer.(*printer).expr", File: "nodes.go"},
	{Name: "runtime.futex", File: "sys_linux_amd64.s"}, {Name: "runtime.mallocgc", File: "malloc.go"},
	{Name: "memcpy", File: "/usr/lib/libc.so.6"}, {Name: "[unknown]"}, {Name: "0x7f3a12"},
	{Name: "epoll_wait"}, {Name: "slices.SortFunc[go/ast.Node]"}, {Name: "世界.函数", File: "世界.go"},
	{Name: ""}, {Name: "github.com/a/b.(*T).M.func1", File: "b.go", Line: 7},
}

// fuzzProfile makes a profile from a fuzz target's bytes. shape is the tree
// of stacks, a byte a node: its function, and its caller among the nodes
// there are, or none. samples is the threads' entries, three bytes each: the
// time since the one before in quarters of the interval (250 and up are
// long gaps, and 255 starts a new thread), a count, and a stack or none.
func fuzzProfile(interval uint32, shape, samples []byte) *Profile {
	p := &Profile{Interval: max(uint64(interval), 1), Funcs: fuzzNames}
	for i, b := range shape {
		if i >= 300 {
			break
		}
		parent := NoStack
		if n := len(p.Stacks); n > 0 && b%5 != 0 {
			parent = StackID(int(b/5) * 7 % n)
		}
		p.Intern(parent, FuncID(int(b)%len(fuzzNames)))
	}
	th := Thread{TID: 1, Name: "t1"}
	at := uint64(0)
	for i := 0; i+2 < len(samples) && i < 3*400; i += 3 {
		step, count, stack := samples[i], samples[i+1], samples[i+2]
		switch {
		case step == 255:
			p.Threads = append(p.Threads, th)
			th = Thread{TID: int64(len(p.Threads) + 1), Name: "t"}
			at = uint64(count) * p.Interval
			continue
		case step >= 250:
			at += uint64(step-249) * 100 * p.Interval
		default:
			at += uint64(step) * p.Interval / 4
		}
		e := Entry{At: at, Count: 1 + int32(count)%40, Stack: NoStack}
		if n := len(p.Stacks); n > 0 && stack != 255 {
			e.Stack = StackID(int(stack) % n)
		}
		th.Entries = append(th.Entries, e)
	}
	p.Threads = append(p.Threads, th)
	return p
}

// FuzzPipeline makes the pictures' data from any profile: the time each
// entry covers, the groups, the flame boxes, the overview's bars, and a
// search. Nothing panics, and what must hold of any profile's boxes and
// bars does (checkBoxProperties). A search matches the functions whose
// names contain it, whatever the case, a stack matches when a function on
// it does, and its share of the time is between none and all.
func FuzzPipeline(f *testing.F) {
	f.Add(uint32(1_000_000), []byte{0, 1, 6, 2, 13, 7, 22, 4, 255, 9}, []byte{0, 0, 1, 4, 0, 1, 4, 2, 3, 250, 0, 2, 255, 3, 0, 4, 0, 255, 4, 39, 5}, "main")
	f.Add(uint32(2_756_046), []byte{0, 6, 11, 16, 21, 26, 31, 36, 41, 46, 51, 56, 61, 66}, []byte{4, 30, 13, 4, 29, 13, 0, 0, 13, 254, 0, 13, 4, 0, 2}, "(*printer).")
	f.Add(uint32(1), []byte{}, []byte{1, 1, 255, 1, 1, 255}, "[")
	f.Add(uint32(math.MaxUint32), []byte{2, 2, 2, 7, 7}, []byte{249, 39, 0, 249, 39, 0, 254, 0, 1}, "  ")
	f.Fuzz(func(t *testing.T, interval uint32, shape, samples []byte, query string) {
		p := fuzzProfile(interval, shape, samples)
		runs := make([][]Run, len(p.Threads))
		for i, th := range p.Threads {
			runs[i] = Cover(th.Entries, p.Interval)
			// A run for each entry that has time to cover, starting at it,
			// and none reaching the next entry.
			n := 0
			for j, e := range th.Entries {
				if j+1 < len(th.Entries) && th.Entries[j+1].At == e.At {
					continue
				}
				if n >= len(runs[i]) {
					t.Fatalf("thread %d: %d runs for more entries than that", i, len(runs[i]))
				}
				r := runs[i][n]
				if r.Start != e.At || r.End <= r.Start || r.Stack != e.Stack || r.Count != e.Count || (j+1 < len(th.Entries) && r.End > th.Entries[j+1].At) {
					t.Fatalf("thread %d: the run %+v of the entry %+v", i, r, e)
				}
				n++
			}
			if n != len(runs[i]) {
				t.Fatalf("thread %d: %d runs, want %d", i, len(runs[i]), n)
			}
		}
		checkBoxProperties(t, p, runs)

		g := NewGrouping(p, runs, 3)
		if len(g.Names) < 2 || len(g.Names) > 5 || len(g.Of) != len(p.Funcs) {
			t.Fatalf("grouping %+v", g)
		}
		for fn, id := range g.Of {
			if id < 0 || int(id) >= len(g.Names) || (id == g.Waiting) != IsWaiting(p.Funcs[fn].Name) {
				t.Fatalf("function %q is in group %d of %v", p.Funcs[fn].Name, id, g.Names)
			}
		}

		m := NewMatch(p, query)
		want := strings.ToLower(strings.TrimSpace(query))
		if (m == nil) != (want == "") {
			t.Fatalf("NewMatch(%q) = %+v", query, m)
		}
		if m == nil {
			return
		}
		count := 0
		for fn, f := range p.Funcs {
			matches := strings.Contains(strings.ToLower(f.Name), want)
			if matches {
				count++
			}
			if m.Func(FuncID(fn)) != matches {
				t.Fatalf("search %q: function %q matches %v", query, f.Name, m.Func(FuncID(fn)))
			}
		}
		if m.Count != count {
			t.Fatalf("search %q counts %d functions, want %d", query, m.Count, count)
		}
		for s := range p.Stacks {
			on := false
			for _, fn := range p.Path(StackID(s)) {
				on = on || m.Func(fn)
			}
			if m.Stack(StackID(s)) != on {
				t.Fatalf("search %q: stack %d matches %v, and a function on it %v", query, s, m.Stack(StackID(s)), on)
			}
		}
		if share := m.Share(runs); !(share >= 0 && share <= 1) {
			t.Fatalf("search %q has a share of %v", query, share)
		}
		// Under a search the bars still cover what the runs do.
		for i := range runs {
			covered, barred := uint64(0), uint64(0)
			for _, r := range runs[i] {
				covered += r.End - r.Start
			}
			for _, b := range Bars(p, runs[i], g, m) {
				barred += b.End - b.Start
			}
			if covered != barred {
				t.Fatalf("thread %d: bars under %q cover %d ns and the runs %d", i, query, barred, covered)
			}
		}
	})
}

// FuzzCover covers entries anywhere on the time axis, to its very end, at
// any interval: every run starts at its entry, is not empty, and stops by
// the next entry.
func FuzzCover(f *testing.F) {
	f.Add(uint64(1_000_000), []byte{0, 0, 0, 0, 0, 0, 0, 2, 3, 5, 0, 0, 0, 0, 0, 0, 0, 7, 2, 5})
	f.Add(uint64(0), []byte{255, 255, 255, 255, 255, 255, 255, 255, 1, 1, 255, 255, 255, 255, 255, 255, 255, 250, 1, 1})
	f.Add(uint64(math.MaxUint64), []byte{0, 0, 0, 0, 0, 0, 0, 1, 40, 0, 128, 0, 0, 0, 0, 0, 0, 0, 40, 0})
	f.Fuzz(func(t *testing.T, interval uint64, data []byte) {
		var entries []Entry
		for i := 0; i+9 < len(data) && len(entries) < 200; i += 10 {
			e := Entry{At: binary.BigEndian.Uint64(data[i:]), Count: 1 + int32(data[i+8]), Stack: StackID(data[i+9]%4) - 1}
			if n := len(entries); n > 0 && e.At < entries[n-1].At {
				e.At = entries[n-1].At // in time order, as a thread's are
			}
			entries = append(entries, e)
		}
		runs := Cover(entries, interval)
		n := 0
		for i, e := range entries {
			if n < len(runs) && runs[n].Start == e.At && (i+1 == len(entries) || entries[i+1].At != e.At) {
				r := runs[n]
				if r.End <= r.Start || r.Stack != e.Stack || r.Count != e.Count || (i+1 < len(entries) && r.End > entries[i+1].At) {
					t.Fatalf("the run %+v of entry %d, %+v, of %v at interval %d", r, i, e, entries, interval)
				}
				n++
				continue
			}
			// No run: the entry shares its time with the next, or is at the
			// end of time, where there is nothing to cover.
			if !(i+1 < len(entries) && entries[i+1].At == e.At) && e.At != math.MaxUint64 {
				t.Fatalf("entry %d, %+v, of %v has no run at interval %d: runs %v", i, e, entries, interval, runs)
			}
		}
		if n != len(runs) {
			t.Fatalf("%d runs of %v, and %d of them are of an entry", len(runs), entries, n)
		}
	})
}

// FuzzGroupName names the group of any function: a name, never empty, that
// is the same each time, and for a name with no dot the file's or other.
func FuzzGroupName(f *testing.F) {
	for _, fn := range fuzzNames {
		f.Add(fn.Name, fn.File)
	}
	f.Add(".hidden", "x.c")
	f.Add("a/b/c", "")
	f.Add("a.b/c.d(e.f)", "dir/")
	f.Add("(", "/")
	f.Fuzz(func(t *testing.T, name, file string) {
		got := GroupName(Func{Name: name, File: file})
		if got == "" {
			t.Fatalf("GroupName(%q, %q) is empty", name, file)
		}
		if again := GroupName(Func{Name: name, File: file}); again != got {
			t.Fatalf("GroupName(%q, %q) is %q and then %q", name, file, got, again)
		}
		head := name
		if i := strings.IndexAny(head, "(["); i >= 0 {
			head = head[:i]
		}
		switch {
		case !strings.Contains(head, ".") && file == "" && got != "other":
			t.Fatalf("GroupName(%q) with no dot and no file is %q, want other", name, got)
		case strings.Contains(head, ".") && got != "other" && file == "" && !strings.HasPrefix(name, got):
			t.Fatalf("GroupName(%q) is %q, which is not the start of the name", name, got)
		}
		IsWaiting(name)
	})
}

// FuzzMerge takes any selection of any profile, with and without waiting
// and a focus: the weights are the time the runs cover of it, and the
// merged tree, its inverse, its boxes, the function table and the callers
// and callees of its functions all account for exactly that time
// (checkMergeProperties). Nothing panics, whatever the range and whichever
// threads.
//
// from and to are the ends of the range, in 65535ths of the profile's
// length with a little before it and after, and threads is the set of
// threads, a bit each, or with none set every thread.
func FuzzMerge(f *testing.F) {
	f.Add(uint32(1_000_000), []byte{0, 1, 6, 2, 13, 7, 22, 4, 255, 9}, []byte{0, 0, 1, 4, 0, 1, 4, 2, 3, 250, 0, 2, 255, 3, 0, 4, 0, 255, 4, 39, 5}, uint16(0), uint16(65535), uint8(0), "main")
	f.Add(uint32(2_756_046), []byte{0, 6, 11, 16, 21, 26, 31, 36, 41, 46, 51, 56, 61, 66}, []byte{4, 30, 13, 4, 29, 13, 0, 0, 13, 254, 0, 13, 4, 0, 2}, uint16(9000), uint16(40000), uint8(1), "(*printer).")
	f.Add(uint32(1), []byte{}, []byte{1, 1, 255, 1, 1, 255}, uint16(40000), uint16(9000), uint8(2), "[")
	f.Add(uint32(math.MaxUint32), []byte{2, 2, 2, 7, 7}, []byte{249, 39, 0, 249, 39, 0, 254, 0, 1}, uint16(1), uint16(2), uint8(255), "  ")
	// A function that calls itself, many deep.
	f.Add(uint32(1000), []byte{1, 6, 11, 16, 21, 26, 31, 36, 3, 8}, []byte{4, 0, 7, 4, 0, 3, 4, 0, 9, 4, 0, 5, 255, 0, 0, 4, 3, 7}, uint16(100), uint16(60000), uint8(3), "printer")
	f.Fuzz(func(t *testing.T, interval uint32, shape, samples []byte, from, to uint16, threads uint8, query string) {
		p := fuzzProfile(interval, shape, samples)
		runs := make([][]Run, len(p.Threads))
		for i, th := range p.Threads {
			runs[i] = Cover(th.Entries, p.Interval)
		}
		x0, x1 := extent(runs)
		// From a 16th of the length before the profile to a 16th after.
		unit := (x1-x0)/61439 + 1
		at := func(n uint16) uint64 {
			if before := 2048 * unit; x0+uint64(n)*unit > before {
				return x0 + uint64(n)*unit - before
			}
			return 0
		}
		sel := Selection{Start: at(from), End: at(to)}
		if threads != 0 {
			sel.Threads = make([]bool, min(len(runs), 8))
			for i := range sel.Threads {
				sel.Threads[i] = threads>>i&1 == 1
			}
		}
		checkMergeProperties(t, p, runs, sel, query)
		checkMergeProperties(t, p, runs, Everything(), query)
		checkOneThread(t, p, runs)
	})
}
