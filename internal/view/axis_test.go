// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT
//
// Adapted from the example viewer of ntspanmap (nimbleterminal.dev/ntspanmap,
// MIT, the same owner).

package view

import "testing"

func TestClockWritesATimeInItsLargestUnit(t *testing.T) {
	for _, tc := range []struct {
		ns   uint64
		want string
	}{
		{0, "0 ns"},
		{500, "500 ns"},
		{1_500, "1.5 µs"},
		{2_756_046, "2.76 ms"},
		{5_000_000_000, "5.000 s"},
		{90_000_000_000, "1.5 min"},
	} {
		if got := Clock(tc.ns); got != tc.want {
			t.Errorf("Clock(%d) = %q, want %q", tc.ns, got, tc.want)
		}
	}
}
