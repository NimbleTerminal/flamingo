// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

package report

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"sort"
	"strings"

	"nimbleterminal.dev/flamingo/internal/profile"
	"nimbleterminal.dev/flamingo/internal/units"
)

// DiffSchema names the shape of Diff as JSON, and its version.
const DiffSchema = "flamingo.diff/1"

// Side is one of the two profiles that are compared: what was added up of
// it, and how much that is.
type Side struct {
	File      string    `json:"file"`
	Timed     bool      `json:"timed"`
	Measure   string    `json:"measure"`
	Unit      string    `json:"unit"`
	Selection Selection `json:"selection"`
	Total     uint64    `json:"total"`
}

// Weight is a function's weight on one side, and the same as shares of that
// side's total, 0 to 1.
type Weight struct {
	Self       uint64  `json:"self"`
	Total      uint64  `json:"total"`
	SelfShare  float64 `json:"self_share"`
	TotalShare float64 `json:"total_share"`
}

// Change is a function's weight before and after, and how its shares
// changed.
type Change struct {
	Name    string `json:"name"`
	File    string `json:"file,omitempty"`
	Group   string `json:"group"`
	Waiting bool   `json:"waiting_by_name,omitempty"`
	// Only is "before" or "after" for a function that only that profile
	// has in its selection. Its weight in the other is nothing.
	Only   string `json:"only,omitempty"`
	Before Weight `json:"before"`
	After  Weight `json:"after"`
	// SelfChange and TotalChange are the share after less the share
	// before: 0.02 is two points more of the selection.
	SelfChange  float64 `json:"self_change"`
	TotalChange float64 `json:"total_change"`
}

// Diff is two selections compared, function by function.
//
// They are compared by share and not by weight. Two captures are rarely the
// same length, so more time in a function may only be more time recorded:
// its share of what was recorded is what can be set beside another's. Each
// side's total is given, so that a share can be turned back into a weight.
type Diff struct {
	Schema string `json:"schema"`
	Before Side   `json:"before"`
	After  Side   `json:"after"`
	// Compared says what the changes are changes of.
	Compared string   `json:"compared"`
	Guesses  []string `json:"guesses"`
	// Functions are those of either selection, in the order asked for,
	// and FunctionsInEither how many there are before any limit.
	Functions         []Change `json:"functions"`
	FunctionsInEither int      `json:"functions_in_either"`

	// waitingLabels is what waiting is called on each side.
	waitingLabels [2]string
}

// The orders of a difference, beside those of a table: by how much the own
// share changed, or the total's, the largest change first whichever way.
const (
	ByChange      = "change"
	ByTotalChange = "total-change"
)

func side(a *Added, file string) Side {
	return Side{File: file, Timed: a.P.Timed(), Measure: a.Measure, Unit: a.Unit, Selection: a.Selection, Total: a.W.Total}
}

// NewDiff compares what was added up of two profiles. A function of one is
// the function of the other that has its name and its file.
func NewDiff(before, after *Added, beforeFile, afterFile, order string, limit int) (*Diff, error) {
	switch order {
	case ByChange, ByTotalChange, BySelf, ByTotal, ByName:
	default:
		return nil, bad("the order %q is not change, total-change, self, total or name", order)
	}
	d := &Diff{
		Schema: DiffSchema, Before: side(before, beforeFile), After: side(after, afterFile),
		Compared: "shares of each selection's total: a change is the share after less the share before",
		Guesses:  []string{},
	}
	measured := before.Grouping.Measured && after.Grouping.Measured
	if !measured {
		d.Guesses = append(d.Guesses, guessWaiting)
	}
	if d.Before.Timed || d.After.Timed {
		d.Guesses = append(d.Guesses, guessTime)
	}
	labels := [2]string{before.WaitingLabel(), after.WaitingLabel()}
	d.waitingLabels = labels
	type key struct{ name, file string }
	at := map[key]int{}
	add := func(a *Added, after bool) {
		share := func(v uint64) float64 {
			if a.W.Total == 0 {
				return 0
			}
			return float64(v) / float64(a.W.Total)
		}
		// Two functions of one name and file, as an inlined copy may
		// be, are one here: their weights are added.
		for _, r := range profile.Functions(a.P, a.W) {
			f := a.P.Funcs[r.Func]
			k := key{f.Name, f.File}
			i, ok := at[k]
			if !ok {
				i = len(d.Functions)
				at[k] = i
				d.Functions = append(d.Functions, Change{Name: f.Name, File: f.File, Group: profile.GroupName(f), Waiting: !measured && profile.IsWaiting(f.Name)})
			}
			w := &d.Functions[i].Before
			if after {
				w = &d.Functions[i].After
			}
			w.Self, w.Total = w.Self+r.Self, w.Total+r.Total
			w.SelfShare, w.TotalShare = share(w.Self), share(w.Total)
		}
	}
	add(before, false)
	add(after, true)
	for i := range d.Functions {
		c := &d.Functions[i]
		c.SelfChange, c.TotalChange = c.After.SelfShare-c.Before.SelfShare, c.After.TotalShare-c.Before.TotalShare
		switch {
		case c.Before.Total == 0:
			c.Only = "after"
		case c.After.Total == 0:
			c.Only = "before"
		}
	}
	rows := d.Functions
	sort.SliceStable(rows, func(i, j int) bool {
		x, y := rows[i], rows[j]
		switch {
		case order == ByName && x.Name != y.Name:
			return x.Name < y.Name
		case order == ByName:
			return x.File < y.File
		case order == ByChange && math.Abs(x.SelfChange) != math.Abs(y.SelfChange):
			return math.Abs(x.SelfChange) > math.Abs(y.SelfChange)
		case order == BySelf && x.After.SelfShare != y.After.SelfShare:
			return x.After.SelfShare > y.After.SelfShare
		case order == ByTotal && x.After.TotalShare != y.After.TotalShare:
			return x.After.TotalShare > y.After.TotalShare
		case math.Abs(x.TotalChange) != math.Abs(y.TotalChange):
			return math.Abs(x.TotalChange) > math.Abs(y.TotalChange)
		case x.Name != y.Name:
			return x.Name < y.Name
		}
		return x.File < y.File
	})
	d.FunctionsInEither = len(rows)
	if limit > 0 && len(rows) > limit {
		d.Functions = rows[:limit]
	}
	return d, nil
}

// WriteJSON writes the difference as JSON.
func (d *Diff) WriteJSON(w io.Writer) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(d)
}

// points writes a change of share in points of the selection, with its
// sign: +2.0 is two points more.
func points(change float64) string {
	if p := change * 100; math.Abs(p) >= 0.05 {
		return fmt.Sprintf("%+.1f", p)
	}
	return "0.0"
}

// WriteText writes the difference for a person: the two sides and their
// totals, that it is shares that are compared, and then the rows.
func (d *Diff) WriteText(w io.Writer) error {
	var b strings.Builder
	for i, s := range []struct {
		label string
		Side
	}{{"before", d.Before}, {"after ", d.After}} {
		fmt.Fprintf(&b, "%s  %s: %s", s.label, s.File, units.Amount(s.Unit, s.Total))
		if s.Timed {
			sel := s.Selection
			fmt.Fprintf(&b, " sampled, from %s to %s of %s, on %d of %d threads", units.Clock(*sel.FromNS), units.Clock(*sel.ToNS), units.Clock(*sel.ProfileNS), len(sel.Threads), sel.ThreadsInProfile)
		} else {
			fmt.Fprintf(&b, " of %s (%s), which has no times", s.Measure, s.Unit)
		}
		if s.Selection.Search != "" {
			fmt.Fprintf(&b, ", with %q on the stack", s.Selection.Search)
		}
		if s.Selection.Waiting == "left out" {
			fmt.Fprintf(&b, ", without %s", d.waitingLabels[i])
		}
		b.WriteString("\n")
	}
	b.WriteString("compared by share of each side's total, not by weight: a change is in points of share, after less before\n")
	fmt.Fprintf(&b, "%8s %16s  %8s %16s  %-24s %s\n", "self", "before → after", "total", "before → after", "group", "function")
	percent := func(share float64) string { return fmt.Sprintf("%.1f%%", share*100) }
	for _, c := range d.Functions {
		group := c.Group
		if c.Waiting {
			group = profile.WaitingName
		}
		if r := []rune(group); len(r) > 24 {
			group = string(r[:23]) + "…"
		}
		name := c.Name
		if c.Only != "" {
			name += "  (only " + c.Only + ")"
		}
		fmt.Fprintf(&b, "%8s %16s  %8s %16s  %-24s %s\n",
			points(c.SelfChange), percent(c.Before.SelfShare)+" → "+percent(c.After.SelfShare),
			points(c.TotalChange), percent(c.Before.TotalShare)+" → "+percent(c.After.TotalShare), group, name)
	}
	if more := d.FunctionsInEither - len(d.Functions); more > 0 {
		fmt.Fprintf(&b, "and %d more functions\n", more)
	}
	_, err := io.WriteString(w, b.String())
	return err
}
