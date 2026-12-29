// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

package ui

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"nimbleterminal.dev/flamingo/internal/profile"
	"nimbleterminal.dev/flamingo/internal/view"
)

// A profile with no times, which pprof and folded stacks are, says how much
// each stack weighs and not when. There is no time to draw along, so there
// is no overview and no flame chart of it: it opens on the merged flame
// graph of all of it, and has that, the table of functions, and callers and
// callees. Its weights are shown in the file's own unit, and as time only
// when the file says that is what they are.

// untimed makes the program one of a profile with no times: on the merged
// graph of the measure the file would have shown first, or of the first
// that weighs anything.
func (m *Model) untimed() error {
	m.measure = min(max(m.p.Shown, 0), len(m.p.Measures)-1)
	for i := 0; i < len(m.p.Measures) && m.p.Measures[m.measure].Weights().Total == 0; i++ {
		m.measure = (m.measure + 1) % len(m.p.Measures)
	}
	w := m.p.Measures[m.measure].Weights()
	if w.Total == 0 {
		return ErrNoSamples
	}
	m.grouping = profile.NewGroupingOf(m.p, w, MaxColoured)
	m.paint = NewPaint(len(m.grouping.Names))
	m.whole = view.Whole(0, 1)
	m.rebar()
	m.place = place{screen: graphScreen, of: &merged{}, selBox: -1}
	m.weigh()
	m.build()
	return nil
}

// untimedNote is the line that says why a profile with no times has no
// screens of time.
func (m *Model) untimedNote() string {
	note := "this file has no times: its samples are added up, and there is no overview and no flame chart"
	if n := len(m.p.Measures); n > 1 {
		note += fmt.Sprintf("  (%d of its %d sample types: v for the next)", m.measure+1, n)
	}
	return note
}

// amount writes a weight. A timed profile's is time. One with no times has
// the unit its file names: it is written as time only if that unit is one
// of time, as bytes if it is bytes, and otherwise as the number it is.
func (m *Model) amount(v uint64) string {
	if m.p.Timed() {
		return view.Clock(v)
	}
	scale := uint64(0)
	switch strings.ToLower(m.p.Measures[m.measure].Unit) {
	case "nanoseconds", "nanosecond", "ns":
		scale = 1
	case "microseconds", "microsecond", "us", "µs":
		scale = 1e3
	case "milliseconds", "millisecond", "ms":
		scale = 1e6
	case "seconds", "second", "s":
		scale = 1e9
	case "bytes", "byte":
		return byteCount(v)
	default:
		return strconv.FormatUint(v, 10)
	}
	if v > math.MaxUint64/scale {
		return view.Clock(math.MaxUint64) // more than any clock shows
	}
	return view.Clock(v * scale)
}

// byteCount writes a number of bytes in the largest unit that keeps it
// above 1.
func byteCount(v uint64) string {
	switch {
	case v >= 1<<30:
		return fmt.Sprintf("%.2f GiB", float64(v)/(1<<30))
	case v >= 1<<20:
		return fmt.Sprintf("%.2f MiB", float64(v)/(1<<20))
	case v >= 1<<10:
		return fmt.Sprintf("%.1f KiB", float64(v)/(1<<10))
	}
	return fmt.Sprintf("%d B", v)
}
