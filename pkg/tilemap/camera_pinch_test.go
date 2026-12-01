package tilemap_test

import (
	"math"
	"testing"

	"github.com/nsgo-dev/game/pkg/tilemap"
	"github.com/nsgo-dev/nsgo/core"
)

type stubTwoFinger struct {
	delta  core.Point
	ok     bool
	center core.Point
	scale  float64
}

func (s stubTwoFinger) Pan() (core.Point, bool) { return s.delta, s.ok }
func (s stubTwoFinger) PinchCenter() core.Point { return s.center }
func (s stubTwoFinger) PinchStepScale() float64 { return s.scale }

func TestCameraApplyPinchPanKeepsWorldPointUnderMidpoint(t *testing.T) {
	for _, rotation := range []float32{0, math.Pi / 6, -1.2} {
		cam := &tilemap.Camera{X: 25, Y: -10, Zoom: 2, Rotation: rotation, Width: 320, Height: 180}
		center := core.Point{X: 120, Y: 60}
		delta := core.Point{X: 10, Y: -4}
		previous := core.Point{X: center.X - delta.X, Y: center.Y - delta.Y}
		anchor := cam.ViewToWorld(previous)

		if !cam.ApplyPinchPan(stubTwoFinger{delta: delta, ok: true, center: center, scale: 1.25}) {
			t.Fatalf("rotation %v: ApplyPinchPan reported no two-finger gesture", rotation)
		}
		if cam.Zoom != 2.5 {
			t.Fatalf("rotation %v: Zoom = %v, want 2.5", rotation, cam.Zoom)
		}
		if got := cam.ViewToWorld(center); !nearPt(anchor, got, 0.01) {
			t.Fatalf("rotation %v: world point under the midpoint moved from %#v to %#v", rotation, anchor, got)
		}
	}
}

func TestCameraApplyPinchPanWithoutTwoFingersLeavesCamera(t *testing.T) {
	cam := &tilemap.Camera{X: 25, Y: -10, Zoom: 2, Width: 320, Height: 180}
	if cam.ApplyPinchPan(stubTwoFinger{ok: false, center: core.Point{X: 100, Y: 50}, scale: 2}) {
		t.Fatal("ApplyPinchPan reported a gesture with fewer than two fingers")
	}
	if cam.X != 25 || cam.Y != -10 || cam.Zoom != 2 {
		t.Fatalf("camera = (%v, %v, zoom %v), want (25, -10, zoom 2)", cam.X, cam.Y, cam.Zoom)
	}
}

func TestCameraApplyPinchPanTreatsInvalidScaleAsNoZoom(t *testing.T) {
	for _, scale := range []float64{0, math.NaN(), math.Inf(1)} {
		cam := &tilemap.Camera{X: 25, Y: -10, Zoom: 2, Width: 320, Height: 180}
		center := core.Point{X: 120, Y: 60}
		delta := core.Point{X: 10, Y: -4}
		previous := core.Point{X: center.X - delta.X, Y: center.Y - delta.Y}
		anchor := cam.ViewToWorld(previous)

		if !cam.ApplyPinchPan(stubTwoFinger{delta: delta, ok: true, center: center, scale: scale}) {
			t.Fatalf("scale %v: ApplyPinchPan reported no two-finger gesture", scale)
		}
		if cam.Zoom != 2 {
			t.Fatalf("scale %v: Zoom = %v, want 2", scale, cam.Zoom)
		}
		if got := cam.ViewToWorld(center); !nearPt(anchor, got, 0.01) {
			t.Fatalf("scale %v: world point under the midpoint moved from %#v to %#v", scale, anchor, got)
		}
	}
}
