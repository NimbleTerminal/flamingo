// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT
//
// Adapted from the example viewer of ntspanmap (nimbleterminal.dev/ntspanmap,
// MIT, the same owner).

package view

import "nimbleterminal.dev/flamingo/internal/units"

// Clock writes a length of time in nanoseconds, or a time since the profile's
// start, as the largest unit that keeps it above 1.
func Clock(ns uint64) string { return units.Clock(ns) }
