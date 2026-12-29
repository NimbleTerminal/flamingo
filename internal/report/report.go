// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

// Package report adds a selection of a profile up and writes it out, with no
// screen: the table of functions, as text or as JSON, and folded stacks. It
// is what the commands flamingo top and flamingo folded print, and what the
// program's export writes. The numbers are the ones the merged screens show:
// the same selection, added up by the same code.
package report

import (
	"errors"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"

	"nimbleterminal.dev/flamingo/internal/profile"
	"nimbleterminal.dev/flamingo/internal/units"
)

// ErrOptions is wrapped by an error that says the options do not fit the
// profile: a thread it has not, a range of a file with no times.
var ErrOptions = errors.New("the options do not fit the profile")

func bad(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrOptions}, args...)...)
}

// Options say what of a profile is added up. The zero Options are all of it.
type Options struct {
	// From and To are the range of time, in nanoseconds from the
	// profile's first sample, where they are set.
	From, To       uint64
	HasFrom, HasTo bool
	// Threads are the threads that are in, each by its id or by its
	// name. None is every thread.
	Threads []string
	// Search keeps only what has a function whose name contains it
	// somewhere on its stack.
	Search string
	// NoWaiting leaves out what ends in a function that a parked thread
	// sits in, which is a guess from the function's name.
	NoWaiting bool
	// Type names the sample type of a profile that has several, pprof's.
	// With none named it is the one the file would show first.
	Type string
}

// Thread is a thread of the selection.
type Thread struct {
	TID  int64  `json:"tid"`
	Name string `json:"name"`
}

// Selection says what was added up. It is part of what is printed, so that
// a number is never read without what it is a number of.
type Selection struct {
	// FromNS and ToNS are the range of time, from the profile's first
	// sample, and ProfileNS how long the profile is. A profile with no
	// times has none of the three.
	FromNS    *uint64 `json:"from_ns,omitempty"`
	ToNS      *uint64 `json:"to_ns,omitempty"`
	ProfileNS *uint64 `json:"profile_ns,omitempty"`
	// Threads are the threads that are in, and ThreadsInProfile how many
	// the profile has with samples. A profile with no times has neither.
	Threads          []Thread `json:"threads,omitempty"`
	ThreadsInProfile int      `json:"threads_in_profile,omitempty"`
	Search           string   `json:"search,omitempty"`
	// Waiting is "counted" or "left out".
	Waiting string `json:"waiting"`
}

// Added is a selection of a profile, added up.
type Added struct {
	P        *profile.Profile
	W        *profile.Weights
	Grouping *profile.Grouping
	// Measure and Unit say what the weights are: for a timed profile the
	// time its samples cover, in nanoseconds, and otherwise the file's.
	Measure, Unit string
	Selection     Selection
	// WaitingTotal is how much of the weights is waiting: the time the
	// profile measured its threads to be off a CPU, or of one that did
	// not, what ends in a function a parked thread sits in, by its name.
	WaitingTotal uint64
}

// WaitingLabel is what waiting is called: by what it is.
func (a *Added) WaitingLabel() string { return a.Grouping.WaitingLabel() }

// waitingBy says how waiting was told, for the JSON.
func (a *Added) waitingBy() string {
	if a.Grouping.Measured {
		return "the profiler's record of which threads were on a CPU"
	}
	return "function name"
}

// Add adds up what the options select of a profile.
func Add(p *profile.Profile, o Options) (*Added, error) {
	a := &Added{P: p, Selection: Selection{Search: strings.TrimSpace(o.Search), Waiting: "counted"}}
	if o.NoWaiting {
		a.Selection.Waiting = "left out"
	}
	match := profile.NewMatch(p, o.Search)
	if !p.Timed() {
		switch {
		case o.HasFrom || o.HasTo:
			return nil, bad("the file has no times, so there is no range of it to take")
		case len(o.Threads) > 0:
			return nil, bad("the file has no times, and its samples are not told apart by thread")
		}
		at := min(max(p.Shown, 0), len(p.Measures)-1)
		if o.Type != "" {
			at = -1
			var names []string
			for i, m := range p.Measures {
				names = append(names, m.Name)
				if m.Name == o.Type {
					at = i
				}
			}
			if at < 0 {
				return nil, bad("the file has no sample type %q: it has %s", o.Type, strings.Join(names, ", "))
			}
		}
		m := p.Measures[at]
		all := m.Weights()
		a.Measure, a.Unit, a.Grouping = m.Name, m.Unit, profile.NewGroupingOf(p, all, 0)
		a.finish(func(f profile.Filter) *profile.Weights { return all.Filtered(p, f) }, match, o.NoWaiting)
		return a, nil
	}
	if o.Type != "" {
		return nil, bad("the file has times, and one thing its samples are weighed by: there is no sample type to choose")
	}

	runs := make([][]profile.Run, len(p.Threads))
	x0, x1, sampled := ^uint64(0), uint64(0), 0
	for i := range p.Threads {
		runs[i] = p.Runs(i)
		if n := len(runs[i]); n > 0 {
			x0, x1 = min(x0, runs[i][0].Start), max(x1, runs[i][n-1].End)
			sampled++
		}
	}
	if sampled == 0 {
		x0 = 0
	}
	length := x1 - x0
	sel := profile.Selection{Start: x0, End: x1}
	from, to := uint64(0), length
	if o.HasFrom {
		from = min(o.From, length)
		sel.Start = x0 + from
	}
	if o.HasTo {
		to = min(o.To, length)
		sel.End = x0 + to
	}
	if o.HasFrom && o.HasTo && o.To <= o.From {
		return nil, bad("the range ends at %s, which is not after its start at %s", units.Clock(o.To), units.Clock(o.From))
	}
	a.Selection.FromNS, a.Selection.ToNS, a.Selection.ProfileNS, a.Selection.ThreadsInProfile = &from, &to, &length, sampled
	if len(o.Threads) > 0 {
		sel.Threads = make([]bool, len(p.Threads))
		for _, want := range o.Threads {
			tid, err := strconv.ParseInt(want, 10, 64)
			found := false
			for i, th := range p.Threads {
				if (err == nil && th.TID == tid) || th.Name == want {
					sel.Threads[i], found = true, true
				}
			}
			if !found {
				return nil, bad("the profile has no thread %q, by id or by name", want)
			}
		}
	}
	for i, th := range p.Threads {
		if sel.Has(i) && len(runs[i]) > 0 {
			a.Selection.Threads = append(a.Selection.Threads, Thread{TID: th.TID, Name: th.Name})
		}
	}
	a.Measure, a.Unit, a.Grouping = "time covered by samples", "nanoseconds", profile.NewGrouping(p, runs, 0)
	a.finish(func(f profile.Filter) *profile.Weights { return profile.Weigh(p, runs, sel, f) }, match, o.NoWaiting)
	return a, nil
}

// finish weighs the selection as the options filter it, and what of that is
// waiting.
func (a *Added) finish(weigh func(profile.Filter) *profile.Weights, match *profile.Match, noWaiting bool) {
	without := weigh(profile.Filter{Focus: match, HideWaiting: a.Grouping})
	if a.W = without; !noWaiting {
		a.W = weigh(profile.Filter{Focus: match})
		a.WaitingTotal = a.W.Total - without.Total
	}
}

// Amount writes one of the weights for a person: as time only if the unit
// is one of time.
func (a *Added) Amount(v uint64) string { return units.Amount(a.Unit, v) }

// noStack is how the weight of samples with no stack is written in folded
// stacks: a frame of its own, in the brackets that mark what is no function.
const noStack = "(no stack)"

// WriteFolded writes the weights as folded stacks, a line each: the stack's
// functions from the root, with semicolons between them, a space, and the
// weight, in the order of the lines' text. A semicolon in a function's name
// is written as a colon, since the format has no other way to keep it out
// of the stack. It returns how many lines it wrote.
func (a *Added) WriteFolded(w io.Writer) (int, error) {
	var lines []string
	for s, self := range a.W.Self {
		if self == 0 {
			continue
		}
		path := a.P.Path(profile.StackID(s))
		names := make([]string, len(path))
		for i, f := range path {
			names[i] = strings.ReplaceAll(a.P.Funcs[f].Name, ";", ":")
		}
		lines = append(lines, strings.Join(names, ";")+" "+strconv.FormatUint(self, 10))
	}
	if a.W.NoStack > 0 {
		lines = append(lines, noStack+" "+strconv.FormatUint(a.W.NoStack, 10))
	}
	sort.Strings(lines)
	for _, l := range lines {
		if _, err := io.WriteString(w, l+"\n"); err != nil {
			return 0, err
		}
	}
	return len(lines), nil
}
