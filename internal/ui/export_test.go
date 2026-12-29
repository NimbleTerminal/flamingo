// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

package ui

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"nimbleterminal.dev/flamingo/internal/report"
)

// saved is what the program wrote with e.
type saved struct{ name, data string }

func saving(m *Model) *[]saved {
	var out []saved
	m.SetSave(func(name string, data []byte) (string, error) {
		out = append(out, saved{name, string(data)})
		return "./" + name, nil
	})
	return &out
}

// e writes what the screen adds up, or would, as folded stacks: the lines
// flamingo folded prints for the same selection. The title says where.
func TestEWritesTheSelectionAsFoldedStacks(t *testing.T) {
	m := smallModel(t, 180, 13)
	out := saving(m)
	press(m, "e")
	if len(*out) != 1 || (*out)[0].name != "small.folded" || (*out)[0].data != "main.main 1000000\nmain.main;main.work 4000000\nruntime.futex 7000000\n" {
		t.Fatalf("e on the overview wrote %+v", *out)
	}
	if got := lines(m)[0]; !strings.Contains(got, "wrote 3 stacks to ./small.folded") {
		t.Errorf("the title is %q", got)
	}
	press(m, "down")
	if got := lines(m)[0]; strings.Contains(got, "wrote") {
		t.Errorf("after another key the title still says %q", got)
	}
	// A range and a marked thread, without waiting: as the command prints.
	press(m, "up", " ", "+", "+", "+", "+")
	for range 40 {
		press(m, "left")
	}
	press(m, "]", "w", "e")
	added, err := report.Add(m.p, report.Options{HasTo: true, To: m.rangeEnd, Threads: []string{"main"}, NoWaiting: true})
	if err != nil {
		t.Fatal(err)
	}
	var want bytes.Buffer
	added.WriteFolded(&want)
	if last := (*out)[len(*out)-1]; last.name != "small-0ns-2.56ms.folded" || last.data != want.String() || want.Len() == 0 {
		t.Errorf("of a range of one thread, e wrote %+v\nwant, as flamingo folded prints,\n%s", last, want.String())
	}
	if got := lines(m)[0]; !strings.Contains(got, "wrote 2 stacks to ./small-0ns-2.56ms.folded, without waiting (by name)") {
		t.Errorf("the title is %q", got)
	}
	// From a merged screen, what it is of.
	press(m, "w", "esc", "a", "t", "e")
	if last := (*out)[len(*out)-1]; last.name != "small.folded" || !strings.Contains(last.data, "runtime.futex 7000000") {
		t.Errorf("from the table e wrote %+v", last)
	}
	// Nothing sampled, nothing written.
	n := len(*out)
	press(m, "esc", "0", "+", "+", "[", "]", " ", "e") // 15 ms to 26 ms of the thread main
	if len(*out) != n || !strings.Contains(lines(m)[0], "nothing to write") {
		t.Errorf("of a selection of nothing e wrote %d files, and the title is %q", len(*out)-n, lines(m)[0])
	}
}

func TestEWithNowhereToWrite(t *testing.T) {
	m := smallModel(t, 160, 13)
	press(m, "e")
	if got := lines(m)[0]; !strings.Contains(got, "there is nowhere to write a file from here") {
		t.Errorf("with no way to save, the title is %q", got)
	}
	m.SetSave(func(string, []byte) (string, error) { return "", errors.New("the disk is full") })
	press(m, "e")
	if got := lines(m)[0]; !strings.Contains(got, "could not write: the disk is full") {
		t.Errorf("after a failed save the title is %q", got)
	}
	// A profile with no times writes its weights, in the file's unit.
	u := pprofModel(t, 160, 13)
	out := saving(u)
	press(u, "v", "e")
	if len(*out) != 1 || (*out)[0].name != "cpu.folded" || !strings.Contains((*out)[0].data, "main.main;main.work 4\n") || !strings.Contains((*out)[0].data, "0x7f00dead 1\n") {
		t.Errorf("of the samples of a pprof profile e wrote %+v", *out)
	}
}

// The table on screen has the numbers flamingo top prints for the same
// selection.
func TestTheTableHasTheNumbersTheCommandPrints(t *testing.T) {
	m, err := New(readProfile(t, "chronon-slice.json"), "slice")
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	press(m, "+", "[", "]", "down", " ", "w", "t")
	th := m.p.Threads[m.order[1]]
	// By its id: the slice's threads all have one name.
	added, err := report.Add(m.p, report.Options{HasFrom: true, From: m.rangeStart - m.whole.FileX0, HasTo: true, To: m.rangeEnd - m.whole.FileX0, Threads: []string{"1929887"}, NoWaiting: true})
	if err != nil || th.TID != 1929887 {
		t.Fatalf("thread %d: %v", th.TID, err)
	}
	top, err := report.NewTop(added, "slice", report.BySelf, 0)
	if err != nil {
		t.Fatal(err)
	}
	if top.Total != m.of.w.Total || len(top.Functions) != len(m.funcs) || len(m.funcs) < 20 {
		t.Fatalf("the command adds up %d ns in %d functions, and the screen %d in %d", top.Total, len(top.Functions), m.of.w.Total, len(m.funcs))
	}
	for i, f := range top.Functions {
		if r := m.funcs[i]; f.Name != m.p.Funcs[r.Func].Name || f.Self != r.Self || f.Total != r.Total {
			t.Fatalf("row %d: the command has %s %d/%d, and the screen %s %d/%d", i, f.Name, f.Self, f.Total, m.p.Funcs[r.Func].Name, r.Self, r.Total)
		}
	}
}
