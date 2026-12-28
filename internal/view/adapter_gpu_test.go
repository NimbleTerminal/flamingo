// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

//go:build webgpu

package view

import (
	"context"
	"image"
	"testing"

	"github.com/gogpu/gputypes"
)

// The other tests here say whether the pictures are right, not what drew
// them: a software rasterizer draws them right too. This one names the
// adapter, so a log of `task test-gpu` says which device the run was on.
func TestASceneNamesItsAdapter(t *testing.T) {
	sc, err := NewScene(context.Background(), image.Pt(64, 32))
	if err != nil {
		t.Fatalf("no scene: %v", err)
	}
	defer sc.Close()
	a := sc.Adapter()
	if a == (gputypes.AdapterInfo{}) {
		t.Fatal("the scene's adapter has no name, backend or type")
	}
	t.Logf("adapter: %q, %s on %s (vendor %q, driver %q %q)", a.Name, a.DeviceType, a.Backend, a.Vendor, a.Driver, a.DriverInfo)
	if a.DeviceType == gputypes.DeviceTypeCPU {
		t.Log("this is a software rasterizer: the pictures are drawn on the CPU")
	}
}
