// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT
//
// Adapted from the example viewer of ntspanmap (nimbleterminal.dev/ntspanmap,
// MIT, the same owner).

package view

import "fmt"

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
