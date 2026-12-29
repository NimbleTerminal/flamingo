// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

package report

import (
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"

	"nimbleterminal.dev/flamingo/internal/profile"
	"nimbleterminal.dev/flamingo/internal/units"
)

// TopSchema names the shape of Top as JSON, and its version: a reader that
// knows it knows every field. A field may be added without a new version;
// one is never taken away or given another meaning without one.
const TopSchema = "flamingo.top/1"

// Function is a row of the table: a function and its weight in the
// selection.
type Function struct {
	Name string `json:"name"`
	File string `json:"file,omitempty"`
	Line int    `json:"line,omitempty"`
	// Group is what the screens colour the function by: a Go function's
	// package, or for other code its file.
	Group string `json:"group"`
	// Waiting is whether the function is one that a parked thread sits
	// in, which is a guess from its name. It is never set of a profile
	// that measured which threads were on a CPU.
	Waiting bool `json:"waiting_by_name,omitempty"`
	// Self is the weight with the function last on the stack, and Total
	// with it anywhere on the stack, each stretch once.
	Self  uint64 `json:"self"`
	Total uint64 `json:"total"`
	// The same as shares of the selection's total, 0 to 1.
	SelfShare  float64 `json:"self_share"`
	TotalShare float64 `json:"total_share"`
}

// Waiting says how much of the selection is waiting, how that was told, and
// whether it is a guess: it is not, of a profile that measured which
// threads were on a CPU.
type Waiting struct {
	Total uint64 `json:"total"`
	By    string `json:"by"`
	Guess bool   `json:"guess"`
}

// Top is the table of a selection's functions, with what it is a table of.
type Top struct {
	Schema string `json:"schema"`
	File   string `json:"file"`
	// Timed is whether the file says when its samples were taken.
	Timed bool `json:"timed"`
	// Measure is what the weights are of, and Unit what they are in:
	// every weight below is a whole number of that unit.
	Measure   string    `json:"measure"`
	Unit      string    `json:"unit"`
	Selection Selection `json:"selection"`
	// Total is the selection's weight, and NoStack how much of it is of
	// samples with no stack, which no function has.
	Total   uint64  `json:"total"`
	NoStack uint64  `json:"no_stack"`
	Waiting Waiting `json:"waiting"`
	// Guesses are the things here that the file does not say, each in a
	// sentence.
	Guesses []string `json:"guesses"`
	// Functions are the rows, in the order asked for, and
	// FunctionsInSelection how many there are before any limit.
	Functions            []Function `json:"functions"`
	FunctionsInSelection int        `json:"functions_in_selection"`
}

// The things a table may rest on that its file does not say.
const (
	guessWaiting = "waiting: a function is taken to be one a parked thread sits in when its name is on a short list; the file does not record which threads were on a CPU"
	guessTime    = "time: a sample is taken to last until the next on its thread, and for one sampling interval where the next is too far off to trust"
)

// waitingLabel is what waiting is called: by how it was told.
func (t *Top) waitingLabel() string {
	if t.Waiting.Guess {
		return profile.WaitingName
	}
	return profile.OffCPUName
}

// The orders of the table.
const (
	BySelf  = "self"
	ByTotal = "total"
	ByName  = "name"
)

// NewTop makes the table of what was added up, for a file of this name, in
// an order and of at most limit rows, or of all of them for a limit of 0.
func NewTop(a *Added, file, order string, limit int) (*Top, error) {
	if order != BySelf && order != ByTotal && order != ByName {
		return nil, bad("the order %q is not self, total or name", order)
	}
	t := &Top{
		Schema: TopSchema, File: file, Timed: a.P.Timed(), Measure: a.Measure, Unit: a.Unit, Selection: a.Selection,
		Total: a.W.Total, NoStack: a.W.NoStack,
		Waiting: Waiting{Total: a.WaitingTotal, By: a.waitingBy(), Guess: !a.Grouping.Measured},
		Guesses: []string{},
	}
	if !a.Grouping.Measured {
		t.Guesses = append(t.Guesses, guessWaiting)
	}
	if t.Timed {
		t.Guesses = append(t.Guesses, guessTime)
	}
	share := func(v uint64) float64 {
		if a.W.Total == 0 {
			return 0
		}
		return float64(v) / float64(a.W.Total)
	}
	rows := profile.Functions(a.P, a.W)
	name := func(i int) string { return a.P.Funcs[rows[i].Func].Name }
	sort.SliceStable(rows, func(i, j int) bool {
		x, y := rows[i], rows[j]
		switch {
		case order == ByName && name(i) != name(j):
			return name(i) < name(j)
		case order == BySelf && x.Self != y.Self:
			return x.Self > y.Self
		case x.Total != y.Total:
			return x.Total > y.Total
		case x.Self != y.Self:
			return x.Self > y.Self
		}
		return name(i) < name(j)
	})
	t.FunctionsInSelection = len(rows)
	if limit > 0 && len(rows) > limit {
		rows = rows[:limit]
	}
	t.Functions = make([]Function, len(rows))
	for i, r := range rows {
		f := a.P.Funcs[r.Func]
		t.Functions[i] = Function{
			Name: f.Name, File: f.File, Line: f.Line, Group: profile.GroupName(f), Waiting: !a.Grouping.Measured && profile.IsWaiting(f.Name),
			Self: r.Self, Total: r.Total, SelfShare: share(r.Self), TotalShare: share(r.Total),
		}
	}
	return t, nil
}

// WriteJSON writes the table as JSON.
func (t *Top) WriteJSON(w io.Writer) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(t)
}

// WriteText writes the table for a person: what it is a table of, and then
// the rows.
func (t *Top) WriteText(w io.Writer) error {
	amount := func(v uint64) string { return units.Amount(t.Unit, v) }
	var b strings.Builder
	fmt.Fprintf(&b, "%s: %s", t.File, amount(t.Total))
	if t.Timed {
		s := t.Selection
		fmt.Fprintf(&b, " sampled, from %s to %s of %s, on %d of %d threads", units.Clock(*s.FromNS), units.Clock(*s.ToNS), units.Clock(*s.ProfileNS), len(s.Threads), s.ThreadsInProfile)
	} else {
		fmt.Fprintf(&b, " of %s (%s), which has no times", t.Measure, t.Unit)
	}
	if t.Selection.Search != "" {
		fmt.Fprintf(&b, ", with %q on the stack", t.Selection.Search)
	}
	if t.Selection.Waiting == "left out" {
		fmt.Fprintf(&b, ", without %s", t.waitingLabel())
	} else {
		fmt.Fprintf(&b, "; %s of it is %s", amount(t.Waiting.Total), t.waitingLabel())
	}
	fmt.Fprintf(&b, "\n%12s %6s %12s %6s  %-24s %s\n", "self", "", "total", "", "group", "function")
	percent := func(share float64) string { return fmt.Sprintf("%.1f%%", share*100) }
	for _, f := range t.Functions {
		group := f.Group
		if f.Waiting {
			group = profile.WaitingName
		}
		if r := []rune(group); len(r) > 24 {
			group = string(r[:23]) + "…"
		}
		fmt.Fprintf(&b, "%12s %6s %12s %6s  %-24s %s\n", amount(f.Self), percent(f.SelfShare), amount(f.Total), percent(f.TotalShare), group, f.Name)
	}
	if more := t.FunctionsInSelection - len(t.Functions); more > 0 {
		fmt.Fprintf(&b, "and %d more functions\n", more)
	}
	_, err := io.WriteString(w, b.String())
	return err
}
