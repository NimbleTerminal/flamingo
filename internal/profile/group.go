// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

package profile

import (
	"path"
	"sort"
	"strings"
)

// Truncated is the frame Chronon writes where a stack was too deep to
// capture whole: it stands for the frames that are missing, and is no
// function. TruncatedGroup is the group it has, of its own, so that it is
// not taken for code of some file.
const (
	Truncated      = "<stack truncated>"
	TruncatedGroup = "(stack cut short)"
)

// GroupID indexes Grouping.Names.
type GroupID int

// GroupName returns the group a function is coloured by: a Go function's
// package, and for anything else the file or library it is from, or "other"
// when that is not known.
//
// A Go name is one with a dot before any parenthesis or bracket, and its
// package is what comes before the first dot after the last slash:
// go/printer.(*printer).expr is of go/printer.
func GroupName(f Func) string {
	if f.Name == Truncated {
		return TruncatedGroup
	}
	name := f.Name
	if i := strings.IndexAny(name, "(["); i >= 0 {
		name = name[:i]
	}
	if strings.Contains(name, ".") {
		slash := strings.LastIndex(name, "/") + 1
		if dot := strings.Index(name[slash:], "."); dot >= 0 && slash+dot > 0 {
			return name[:slash+dot]
		}
	}
	if f.File != "" {
		return path.Base(f.File)
	}
	return "other"
}

// waiting is the functions that mean a thread is parked, not working, when
// one is the leaf of a stack. It is a guess from names, and the screen says
// so: the profile's own record of what a thread was doing is not read.
var waiting = map[string]bool{
	// The Go runtime.
	"runtime.futex": true, "runtime.futexsleep": true, "runtime.usleep": true, "runtime.osyield": true,
	"runtime.epollwait": true, "runtime.netpoll": true, "runtime.notesleep": true, "runtime.notetsleep": true,
	"runtime.notetsleepg": true, "runtime.nanosleep": true, "runtime.park_m": true, "runtime.gopark": true,
	"runtime.mPark": true, "runtime.stopm": true, "runtime.schedule": true, "runtime.findRunnable": true,
	"runtime.kevent": true, "runtime.pthread_cond_wait": true, "runtime.semasleep": true,
	// C.
	"futex": true, "epoll_wait": true, "nanosleep": true, "poll": true, "__poll": true,
	"pthread_cond_wait": true, "syscall": true,
}

// IsWaiting reports whether a function of this exact name is one that a
// parked thread sits in.
func IsWaiting(name string) bool { return waiting[name] }

// WaitingName is what the waiting group is called wherever it is shown, of a
// profile whose waiting is a guess from the names of functions.
const WaitingName = "waiting (by name)"

// OffCPUName is what the waiting group is called of a profile that measured
// which threads were on a CPU: it is the time they were not.
const OffCPUName = "off CPU"

// Grouping is the groups of a profile's functions: waiting, other, and the
// groups that have a colour of their own.
type Grouping struct {
	Names   []string  // Names[Waiting] is WaitingName or OffCPUName, Names[Other] is "other"
	Of      []GroupID // for each FuncID
	Waiting GroupID   // 0
	Other   GroupID   // 1
	// Measured is whether waiting is what the profile measured: the time
	// a thread was off a CPU (Run.Off), whatever function it was in. Then
	// no function is in the waiting group. Otherwise waiting is a guess:
	// the functions on a short list of names.
	Measured bool
}

// WaitingLabel is what the waiting group is called: by what it is.
func (g *Grouping) WaitingLabel() string { return g.Names[g.Waiting] }

// OfRun returns the group a run is coloured by: waiting, where the profile
// measured the thread to be off a CPU, and otherwise its stack's.
func (g *Grouping) OfRun(p *Profile, r Run) GroupID {
	if g.Measured && r.Off {
		return g.Waiting
	}
	return g.OfStack(p, r.Stack)
}

// NewGrouping gives the maxColoured groups with the most leaf time their own
// id, 2 and up, most time first, and the rest Other. runs is each thread's.
func NewGrouping(p *Profile, runs [][]Run, maxColoured int) *Grouping {
	leaf := make([]uint64, len(p.Stacks))
	for _, thread := range runs {
		for _, r := range thread {
			if r.Stack != NoStack && !(p.CPUMeasured && r.Off) {
				leaf[r.Stack] += r.End - r.Start
			}
		}
	}
	return groupingOf(p, leaf, maxColoured, p.CPUMeasured)
}

// NewGroupingOf is NewGrouping for weights that came from no runs, an
// untimed profile's: the groups with the most weight at the end of a stack
// have their own id.
func NewGroupingOf(p *Profile, w *Weights, maxColoured int) *Grouping {
	return groupingOf(p, w.Self, maxColoured, false)
}

// groupingOf makes a grouping from each stack's own weight. Where waiting
// was measured no function is waiting by its name.
func groupingOf(p *Profile, leaf []uint64, maxColoured int, measured bool) *Grouping {
	g := &Grouping{Names: []string{WaitingName, "other"}, Of: make([]GroupID, len(p.Funcs)), Waiting: 0, Other: 1, Measured: measured}
	waiting := waiting
	if measured {
		g.Names[g.Waiting], waiting = OffCPUName, nil
	}
	names := make([]string, len(p.Funcs))
	for f, fn := range p.Funcs {
		names[f] = GroupName(fn)
	}
	leafTime := map[string]uint64{}
	for s, weight := range leaf {
		if f := p.Stacks[s].Func; weight > 0 && !waiting[p.Funcs[f].Name] && names[f] != "other" {
			leafTime[names[f]] += weight
		}
	}
	ranked := make([]string, 0, len(leafTime))
	for name := range leafTime {
		ranked = append(ranked, name)
	}
	sort.Slice(ranked, func(i, j int) bool {
		if a, b := leafTime[ranked[i]], leafTime[ranked[j]]; a != b {
			return a > b
		}
		return ranked[i] < ranked[j]
	})
	ids := map[string]GroupID{}
	for _, name := range ranked[:min(max(maxColoured, 0), len(ranked))] {
		ids[name] = GroupID(len(g.Names))
		g.Names = append(g.Names, name)
	}
	for f, fn := range p.Funcs {
		switch id, ok := ids[names[f]]; {
		case waiting[fn.Name]:
			g.Of[f] = g.Waiting
		case ok:
			g.Of[f] = id
		default:
			g.Of[f] = g.Other
		}
	}
	return g
}

// OfStack returns the group of a stack's leaf, or Other for NoStack.
func (g *Grouping) OfStack(p *Profile, s StackID) GroupID {
	if s == NoStack {
		return g.Other
	}
	return g.Of[p.Stacks[s].Func]
}

// InModule says of each function, by its FuncID, whether it is in a module:
// its group, which for a Go function is its package (GroupName), is the
// module's path or under it. Go's main package is called main whatever
// module it is in, so it is taken to be this one's. With no module, an empty
// path, it returns nil.
func InModule(p *Profile, module string) []bool {
	module = strings.TrimSuffix(strings.TrimSpace(module), "/")
	if module == "" {
		return nil
	}
	in := make([]bool, len(p.Funcs))
	for f, fn := range p.Funcs {
		group := GroupName(fn)
		in[f] = group == module || strings.HasPrefix(group, module+"/") || (group == "main" && strings.HasPrefix(fn.Name, "main."))
	}
	return in
}
