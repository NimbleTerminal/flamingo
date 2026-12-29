// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

package report

import (
	"bytes"
	"encoding/json"
	"math"
	"strings"
	"testing"

	"nimbleterminal.dev/flamingo/internal/folded"
	"nimbleterminal.dev/flamingo/internal/profile"
)

func foldedProfile(t *testing.T, text string) *Added {
	t.Helper()
	p, err := folded.Read(strings.NewReader(text))
	if err != nil {
		t.Fatal(err)
	}
	a, err := Add(p, Options{})
	if err != nil {
		t.Fatal(err)
	}
	return a
}

// Before: 100 samples, 50 in work and 50 in parse. After, twice as long:
// 200 samples, 150 in work, 40 in parse, and 10 in a function that is new,
// while one that was there is gone.
const (
	beforeStacks = "main;work 50\nmain;parse 40\nmain;parse;old 10\n"
	afterStacks  = "main;work 150\nmain;parse 40\nmain;fresh 10\n"
)

func TestADifferenceIsOfSharesNotOfWeights(t *testing.T) {
	d, err := NewDiff(foldedProfile(t, beforeStacks), foldedProfile(t, afterStacks), "before.folded", "after.folded", ByChange, 0)
	if err != nil {
		t.Fatal(err)
	}
	if d.Before.Total != 100 || d.After.Total != 200 || d.FunctionsInEither != 5 || !strings.Contains(d.Compared, "shares") {
		t.Fatalf("the totals are %d and %d, of %d functions, compared by %q", d.Before.Total, d.After.Total, d.FunctionsInEither, d.Compared)
	}
	type row struct {
		name        string
		self, total float64 // changes, in points
		only        string
	}
	want := []row{
		{"main;work", 25, 25, ""},    // 50% to 75% of its side
		{"main;parse", -20, -30, ""}, // 40 samples both times: 40% to 20%, and with what it called 50% to 20%
		{"main;parse;old", -10, -10, "before"},
		{"main;fresh", 5, 5, "after"},
		{"main", 0, 0, ""},
	}
	for i, w := range want {
		c := d.Functions[i]
		name := w.name[strings.LastIndex(w.name, ";")+1:]
		if c.Name != name || math.Abs(c.SelfChange*100-w.self) > 1e-9 || math.Abs(c.TotalChange*100-w.total) > 1e-9 || c.Only != w.only {
			t.Errorf("row %d is %s, %+.1f and %+.1f points, only %q; want %s, %+.1f, %+.1f, %q", i, c.Name, c.SelfChange*100, c.TotalChange*100, c.Only, name, w.self, w.total, w.only)
		}
	}
	// The same profile twice has no changes, and neither has two that
	// differ only in length.
	for _, after := range []string{beforeStacks, "main;work 500\nmain;parse 400\nmain;parse;old 100\n"} {
		same, _ := NewDiff(foldedProfile(t, beforeStacks), foldedProfile(t, after), "a", "b", ByChange, 0)
		for _, c := range same.Functions {
			if math.Abs(c.SelfChange) > 1e-12 || math.Abs(c.TotalChange) > 1e-12 || c.Only != "" {
				t.Errorf("of two profiles alike but for their length, %s changed by %g and %g", c.Name, c.SelfChange, c.TotalChange)
			}
		}
	}
	if _, err := NewDiff(foldedProfile(t, beforeStacks), foldedProfile(t, afterStacks), "a", "b", "weight", 0); err == nil {
		t.Error("an order that is none of them was taken")
	}
	byTotal, _ := NewDiff(foldedProfile(t, beforeStacks), foldedProfile(t, afterStacks), "a", "b", ByTotalChange, 2)
	if len(byTotal.Functions) != 2 || byTotal.Functions[0].Name != "parse" || byTotal.Functions[1].Name != "work" {
		t.Errorf("by the change of the total, two rows: %+v", byTotal.Functions)
	}
}

// A function is matched by its name and its file, and a profile with times
// is compared with one that has none by their shares.
func TestADifferenceMatchesFunctionsByNameAndFile(t *testing.T) {
	timed, err := Add(small(t), Options{})
	if err != nil {
		t.Fatal(err)
	}
	p := &profile.Profile{Interval: 1, Funcs: []profile.Func{{Name: "main.main", File: "main.go"}, {Name: "main.work", File: "other.go"}}}
	root := p.Intern(profile.NoStack, 0)
	work := p.Intern(root, 1)
	self := make([]uint64, 2)
	self[root], self[work] = 1, 3
	p.Measures = []profile.Measure{{Name: "samples", Unit: "count", Self: self}}
	counted, err := Add(p, Options{})
	if err != nil {
		t.Fatal(err)
	}
	d, _ := NewDiff(timed, counted, "small.json", "counted", ByName, 0)
	var got []string
	for _, c := range d.Functions {
		got = append(got, c.Name+" "+c.File+" "+c.Only)
	}
	if want := "main.main main.go , main.work main.go before, main.work other.go after, runtime.futex proc.go before"; strings.Join(got, ", ") != want {
		t.Errorf("the rows are %q\nwant     %q", strings.Join(got, ", "), want)
	}
	if d.Before.Unit != "nanoseconds" || d.After.Unit != "count" || !d.Before.Timed || d.After.Timed || len(d.Guesses) != 2 {
		t.Errorf("the sides are %+v and %+v", d.Before, d.After)
	}
}

func TestADifferenceAsTextAndAsJSON(t *testing.T) {
	d, _ := NewDiff(foldedProfile(t, beforeStacks), foldedProfile(t, afterStacks), "before.folded", "after.folded", ByChange, 4)
	var out bytes.Buffer
	d.WriteText(&out)
	want := `before  before.folded: 100 of samples (count), which has no times
after   after.folded: 200 of samples (count), which has no times
compared by share of each side's total, not by weight: a change is in points of share, after less before
    self   before → after     total   before → after  group                    function
   +25.0    50.0% → 75.0%     +25.0    50.0% → 75.0%  other                    work
   -20.0    40.0% → 20.0%     -30.0    50.0% → 20.0%  other                    parse
   -10.0     10.0% → 0.0%     -10.0     10.0% → 0.0%  other                    old  (only before)
    +5.0      0.0% → 5.0%      +5.0      0.0% → 5.0%  other                    fresh  (only after)
and 1 more functions
`
	if out.String() != want {
		t.Errorf("the text is\n%s\nwant\n%s", out.String(), want)
	}
	out.Reset()
	d.WriteJSON(&out)
	var got struct {
		Schema    string
		Before    struct{ Total uint64 }
		Functions []struct {
			Name       string
			Only       string
			SelfChange float64 `json:"self_change"`
			After      struct {
				Self      uint64
				SelfShare float64 `json:"self_share"`
			}
		}
		FunctionsInEither int `json:"functions_in_either"`
	}
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Schema != DiffSchema || got.Before.Total != 100 || got.FunctionsInEither != 5 || len(got.Functions) != 4 || got.Functions[0].Name != "work" || got.Functions[0].After.Self != 150 || got.Functions[0].After.SelfShare != 0.75 || got.Functions[0].SelfChange != 0.25 || got.Functions[3].Only != "after" {
		t.Errorf("the JSON gave %+v\n%s", got, out.String())
	}
}
