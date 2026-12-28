// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT
//
// Adapted from the example viewer of ntspanmap (nimbleterminal.dev/ntspanmap,
// MIT, the same owner).

package view

import (
	"context"
	"errors"
	"fmt"
	"image"
	"reflect"

	"github.com/gogpu/gputypes"
	"github.com/gogpu/wgpu"

	"nimbleterminal.dev/ntgpuimage"
	"nimbleterminal.dev/ntspanmap"
)

// Background is what shows where there is nothing: a dark blue-grey, so the
// picture is opaque whatever the terminal's own background is.
var Background = gputypes.Color{R: 0.04, G: 0.05, B: 0.07, A: 1}

// Scene is the GPU side of the program: a device with an offscreen target
// (ntgpuimage owns both, and the readback) and a span map on that device.
// Every call runs on ntgpuimage's GPU thread, one at a time.
type Scene struct {
	renderer *ntgpuimage.Renderer
	spans    *ntspanmap.Map
	// style is the style the map has, once styled is set. The map is told
	// of a style only when it changes: most frames are a pan or a zoom, and
	// SetStyle uploads the layers' tables again every time it is called.
	// SetView needs no such care: the same view is no work.
	style  ntspanmap.Style
	styled bool
}

// NewScene opens a device. The scene has no spans until SetSpans. Call it off
// the event loop: in a browser, opening a device awaits a promise.
func NewScene(ctx context.Context, size image.Point) (*Scene, error) {
	r, err := ntgpuimage.New(ctx, ntgpuimage.Options{Width: size.X, Height: size.Y, Label: "flamingo"})
	if err != nil {
		return nil, fmt.Errorf("no GPU: %w", err)
	}
	return &Scene{renderer: r}, nil
}

// Adapter says what the scene draws on: the adapter's name, its backend and
// its kind. A kind of gputypes.DeviceTypeCPU is a software rasterizer.
func (s *Scene) Adapter() gputypes.AdapterInfo { return s.renderer.AdapterInfo() }

// SetSpans gives the scene the spans it draws, in place of any it had. A map
// takes its spans once, so this makes a new map and closes the old one. On an
// error the scene has no spans.
func (s *Scene) SetSpans(spans []ntspanmap.Span, layers []ntspanmap.LayerSpec) error {
	return s.renderer.Do(func(dev *wgpu.Device) error {
		if s.spans != nil {
			err := s.spans.Close()
			s.spans, s.styled = nil, false
			if err != nil {
				return err
			}
		}
		m, err := ntspanmap.New(dev, ntspanmap.Options{Layers: layers})
		if err != nil {
			return err
		}
		if err := m.Append(spans); err != nil {
			_ = m.Close()
			return err
		}
		s.spans, s.styled = m, false
		return nil
	})
}

// ErrNoSpans is what Render returns for a scene that SetSpans has not filled.
var ErrNoSpans = errors.New("the scene has no spans")

// Render draws view under style into a size picture and returns its pixels.
func (s *Scene) Render(ctx context.Context, size image.Point, view ntspanmap.View, style ntspanmap.Style) (*image.NRGBA, error) {
	if s.spans == nil {
		return nil, ErrNoSpans
	}
	if w, h := s.renderer.Size(); w != size.X || h != size.Y {
		if err := s.renderer.Resize(size.X, size.Y); err != nil {
			return nil, err
		}
	}
	err := s.renderer.Do(func(*wgpu.Device) error {
		if err := s.spans.SetView(view); err != nil {
			return err
		}
		if s.styled && reflect.DeepEqual(s.style, style) {
			return nil
		}
		if err := s.spans.SetStyle(style); err != nil {
			return err
		}
		// The map's own copy: the caller may change its slices.
		s.style, s.styled = s.spans.Style(), true
		return nil
	})
	if err != nil {
		return nil, err
	}
	var frame *ntspanmap.Frame
	img, _, err := s.renderer.Render(ctx, func(f *ntgpuimage.Frame) error {
		// Clear to the background, then one frame of the map over it:
		// Encode adds the spans up, and EncodeColor blends the colours on.
		pass, err := f.Encoder.BeginRenderPass(&wgpu.RenderPassDescriptor{
			ColorAttachments: []wgpu.RenderPassColorAttachment{{
				View: f.Color, LoadOp: gputypes.LoadOpClear, StoreOp: gputypes.StoreOpStore, ClearValue: Background,
			}},
		})
		if err != nil {
			return err
		}
		if err := pass.End(); err != nil {
			return err
		}
		if frame, err = s.spans.Encode(f.Encoder); err != nil {
			return err
		}
		return s.spans.EncodeColor(f.Encoder, frame, ntspanmap.Target{
			View: f.Color, Format: gputypes.TextureFormatRGBA8Unorm,
			Width: f.Width, Height: f.Height, Load: true,
		})
	})
	if frame != nil {
		// The frame is submitted, or its encoder was dropped. Either way
		// the map must hear of it before its next Encode.
		_ = s.renderer.Do(func(*wgpu.Device) error { return s.spans.Submitted(frame) })
	}
	return img, err
}

// Close frees the map and the device.
func (s *Scene) Close() {
	if s.spans != nil {
		_ = s.renderer.Do(func(*wgpu.Device) error { return s.spans.Close() })
	}
	_ = s.renderer.Close()
}
