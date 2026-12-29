// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

package ui

import (
	"bytes"
	"fmt"
	"strings"

	"nimbleterminal.dev/flamingo/internal/profile"
	"nimbleterminal.dev/flamingo/internal/report"
	"nimbleterminal.dev/flamingo/internal/view"
)

// SetSave gives the program a way to write a file where the person can find
// it: in a terminal a file beside where they are, and in a browser a
// download from the page. It returns where the file went, to say so. With
// none given, e says that it cannot write.
func (m *Model) SetSave(save func(name string, data []byte) (string, error)) { m.save = save }

// export writes what the screen in view adds up, or would if a merged
// screen were opened from it, as folded stacks: the lines flamingo folded
// prints for the same selection. Waiting is left out of the file where it
// is hidden on screen. The title says where the file went.
func (m *Model) export() {
	of := m.merge()
	if of.w == nil {
		of = &merged{sel: of.sel}
		m.weighInto(of)
	}
	var out bytes.Buffer
	stacks, err := (&report.Added{P: m.p, W: of.w}).WriteFolded(&out)
	switch {
	case err != nil:
		m.note = "could not write: " + err.Error()
		return
	case stacks == 0:
		m.note = "nothing to write: nothing was sampled in this selection"
		return
	case m.save == nil:
		m.note = "there is nowhere to write a file from here"
		return
	}
	where, err := m.save(m.exportName(of), out.Bytes())
	if err != nil {
		m.note = "could not write: " + err.Error()
		return
	}
	what := fmt.Sprintf("%d stacks", stacks)
	if stacks == 1 {
		what = "1 stack"
	}
	m.note = fmt.Sprintf("wrote %s to %s", what, where)
	if m.hideWaiting {
		m.note += ", without " + profile.WaitingName
	}
}

// exportName is the name of the file an export writes: the profile's name
// up to its first dot, the range if the selection has one, and .folded.
func (m *Model) exportName(of *merged) string {
	from := m.name
	if m.diff {
		from = m.p.Measures[m.measure].Name // the side on screen
	}
	name, _, _ := strings.Cut(from, ".")
	name = strings.Map(func(r rune) rune {
		if r == '/' || r == '\\' || r == ':' || r <= ' ' {
			return '-'
		}
		return r
	}, name)
	if name == "" {
		name = "profile"
	}
	if s := of.sel; m.p.Timed() && (s.Start != m.whole.FileX0 || s.End != m.whole.FileX1) {
		// As the screen writes a time, without the space, and with a u
		// for the µ, which not every disk takes in a name.
		clock := func(x uint64) string {
			return strings.NewReplacer(" ", "", "µ", "u").Replace(view.Clock(x - m.whole.FileX0))
		}
		name += "-" + clock(s.Start) + "-" + clock(s.End)
	}
	return name + ".folded"
}
