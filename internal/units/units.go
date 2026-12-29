// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

// Package units writes weights for people to read: time, bytes, and plain
// numbers, by the unit a profile gives them in.
package units

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Clock writes a length of time in nanoseconds, or a time since the profile's
// start, as the largest unit that keeps it above 1.
func Clock(ns uint64) string {
	switch {
	case ns >= 60e9:
		return fmt.Sprintf("%.1f min", float64(ns)/60e9)
	case ns >= 1e9:
		return fmt.Sprintf("%.3f s", float64(ns)/1e9)
	case ns >= 1e6:
		return fmt.Sprintf("%.2f ms", float64(ns)/1e6)
	case ns >= 1e3:
		return fmt.Sprintf("%.1f µs", float64(ns)/1e3)
	}
	return fmt.Sprintf("%d ns", ns)
}

// Bytes writes a number of bytes in the largest unit that keeps it above 1.
func Bytes(v uint64) string {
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

// Amount writes a weight in the unit a file names: as time only if the unit
// is one of time, as bytes if it is bytes, and otherwise as the number it
// is. A time too long for a clock of nanoseconds is written as that
// clock's longest.
func Amount(unit string, v uint64) string {
	scale := uint64(0)
	switch strings.ToLower(unit) {
	case "nanoseconds", "nanosecond", "ns":
		scale = 1
	case "microseconds", "microsecond", "us", "µs":
		scale = 1e3
	case "milliseconds", "millisecond", "ms":
		scale = 1e6
	case "seconds", "second", "s":
		scale = 1e9
	case "bytes", "byte":
		return Bytes(v)
	default:
		return strconv.FormatUint(v, 10)
	}
	if v > math.MaxUint64/scale {
		return Clock(math.MaxUint64)
	}
	return Clock(v * scale)
}
