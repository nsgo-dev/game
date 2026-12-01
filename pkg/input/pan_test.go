package input_test

import (
	"math"
	"testing"
	"time"

	"github.com/nsgo-dev/game/pkg/input"
	"github.com/nsgo-dev/game/pkg/tilemap"
	"github.com/nsgo-dev/nsgo/core"
)

func twoTouches(phase core.TouchPhase, x1, y1, x2, y2 core.Points) core.TouchEvent {
	return core.TouchEvent{Phase: phase, Touches: []core.Touch{{ID: 1, Position: core.Point{X: x1, Y: y1}, Changed: true}, {ID: 2, Position: core.Point{X: x2, Y: y2}, Changed: true}}}
}

func nearPoint(a, b core.Point, tolerance float64) bool {
	return math.Abs(float64(a.X-b.X)) <= tolerance && math.Abs(float64(a.Y-b.Y)) <= tolerance
}

func TestGestureTwoFingerPan(t *testing.T) {
	g := input.NewGestureRecognizer(nil)
	g.OnTouch(twoTouches(core.TouchStart, 10, 20, 30, 20))
	g.Update(time.Millisecond)
	if got, ok := g.Pan(); !ok || got != (core.Point{}) {
		t.Fatalf("Pan after touch down = %#v, %v, want a valid zero delta", got, ok)
	}

	// Two moves between steps add up rather than the second replacing the first.
	g.OnTouch(twoTouches(core.TouchMove, 12, 22, 32, 22))
	g.OnTouch(twoTouches(core.TouchMove, 14, 25, 34, 25))
	g.Update(time.Millisecond)
	if got, ok := g.Pan(); !ok || got.X != 4 || got.Y != 5 {
		t.Fatalf("Pan = %#v, %v, want (4, 5)", got, ok)
	}

	// Fingers resting still report a valid zero delta, not the previous step's movement again.
	g.Update(time.Millisecond)
	if got, ok := g.Pan(); !ok || got != (core.Point{}) {
		t.Fatalf("stationary Pan = %#v, %v", got, ok)
	}
	g.OnTouch(twoTouches(core.TouchMove, 14, 25, 34, 25))
	g.Update(time.Millisecond)
	if got, ok := g.Pan(); !ok || got != (core.Point{}) {
		t.Fatalf("Pan after a move in place = %#v, %v", got, ok)
	}

	g.OnTouch(core.TouchEvent{Phase: core.TouchEnd, Touches: []core.Touch{{ID: 2, Position: core.Point{X: 34, Y: 25}, Changed: true}}})
	g.Update(time.Millisecond)
	if _, ok := g.Pan(); ok {
		t.Fatal("Pan is valid with one finger down")
	}
}

func TestGesturePinchCenterAndStepScale(t *testing.T) {
	g := input.NewGestureRecognizer(nil)
	g.OnTouch(twoTouches(core.TouchStart, 10, 20, 110, 20))
	if got := g.PinchCenter(); got != (core.Point{X: 60, Y: 20}) {
		t.Fatalf("PinchCenter = %#v, want (60, 20)", got)
	}
	g.Update(time.Millisecond)
	if got := g.PinchStepScale(); got != 1 {
		t.Fatalf("first PinchStepScale = %v, want 1", got)
	}

	// The spacing doubles while the midpoint stays put.
	g.OnTouch(twoTouches(core.TouchMove, -40, 20, 160, 20))
	g.Update(time.Millisecond)
	if got := g.PinchStepScale(); got != 2 {
		t.Fatalf("PinchStepScale = %v, want 2", got)
	}
	if got := g.PinchCenter(); got != (core.Point{X: 60, Y: 20}) {
		t.Fatalf("PinchCenter = %#v, want (60, 20)", got)
	}

	// Fingers resting do not change the spacing.
	g.Update(time.Millisecond)
	if got := g.PinchStepScale(); got != 1 {
		t.Fatalf("resting PinchStepScale = %v, want 1", got)
	}

	// MapPoint applies before the midpoint is reported.
	g.Reset()
	g.MapPoint = func(p core.Point) (core.Point, bool) { return core.Point{X: p.X * 2, Y: p.Y * 2}, true }
	g.OnTouch(twoTouches(core.TouchStart, 10, 20, 30, 20))
	if got := g.PinchCenter(); got != (core.Point{X: 40, Y: 40}) {
		t.Fatalf("mapped PinchCenter = %#v, want (40, 40)", got)
	}

	g.OnTouch(core.TouchEvent{Phase: core.TouchEnd, Touches: []core.Touch{{ID: 2, Position: core.Point{X: 30, Y: 20}, Changed: true}}})
	if got := g.PinchCenter(); got != (core.Point{}) {
		t.Fatalf("PinchCenter with one finger = %#v, want the zero point", got)
	}
}

func TestGesturePanKindTriggersAndReportsDelta(t *testing.T) {
	actions := input.NewActions()
	g := input.NewGestureRecognizer(actions)
	g.BindGesture("look", input.GesturePan)

	g.OnTouch(twoTouches(core.TouchStart, 10, 20, 30, 20))
	g.Update(time.Millisecond)
	if g.Triggered(input.GesturePan) {
		t.Fatal("GesturePan fired on the touch-down step")
	}

	g.OnTouch(twoTouches(core.TouchMove, 15, 25, 35, 25))
	g.Update(time.Millisecond)
	if !g.Triggered(input.GesturePan) {
		t.Fatal("GesturePan did not fire on a moving two-finger step")
	}
	events := g.Events()
	var pan *input.GestureEvent
	for i := range events {
		if events[i].Kind == input.GesturePan {
			pan = &events[i]
		}
	}
	if pan == nil {
		t.Fatalf("Events = %+v, want a pan event", events)
	}
	if pan.Delta != (core.Point{X: 5, Y: 5}) || pan.Position != (core.Point{X: 25, Y: 25}) {
		t.Fatalf("pan event = %+v, want delta (5, 5) at position (25, 25)", *pan)
	}
	actions.Step()
	if !actions.Pressed("look") {
		t.Fatal("the pan-bound action is not pressed")
	}

	// Resting fingers report a valid zero delta but do not raise GesturePan.
	g.Update(time.Millisecond)
	actions.Step()
	if g.Triggered(input.GesturePan) || actions.Pressed("look") {
		t.Fatal("GesturePan fired while the fingers rested")
	}
}

func TestGestureIgnoredTouchesOnBoundRegionDoNotDoubleFire(t *testing.T) {
	actions := input.NewActions()
	actions.Bind("fire", input.TouchRegion(core.Bounds{Size: core.Size{Width: 100, Height: 100}}))
	g := input.NewGestureRecognizer(actions)
	g.BindGesture("tap", input.GestureTap)

	// A tap inside the fire region presses fire and must not also raise GestureTap.
	start := touchAt(core.TouchStart, 1, 20, 20)
	actions.OnTouch(start)
	g.OnTouch(start)
	actions.Step()
	if !actions.Pressed("fire") || !actions.JustPressed("fire") {
		t.Fatal("a touch inside a bound region did not press its action")
	}
	g.Update(time.Millisecond)
	end := touchAt(core.TouchEnd, 1, 20, 20)
	actions.OnTouch(end)
	g.OnTouch(end)
	g.Update(time.Millisecond)
	actions.Step()
	if g.Triggered(input.GestureTap) || actions.Pressed("tap") {
		t.Fatal("a tap inside a bound region also raised GestureTap")
	}

	// The region keeps the touch for its whole life, even after it leaves the region.
	start = touchAt(core.TouchStart, 2, 20, 20)
	actions.OnTouch(start)
	g.OnTouch(start)
	move := touchAt(core.TouchMove, 2, 200, 150)
	actions.OnTouch(move)
	g.OnTouch(move)
	g.Update(time.Millisecond)
	end = touchAt(core.TouchEnd, 2, 200, 150)
	actions.OnTouch(end)
	g.OnTouch(end)
	g.Update(time.Millisecond)
	actions.Step()
	if g.Triggered(input.GestureTap) || g.Triggered(input.GestureSwipeRight) {
		t.Fatal("a touch that started in a bound region became a gesture after it left it")
	}

	// A touch that starts elsewhere is a gesture, even though the region covers part of the view.
	start = touchAt(core.TouchStart, 3, 200, 150)
	actions.OnTouch(start)
	g.OnTouch(start)
	g.Update(time.Millisecond)
	end = touchAt(core.TouchEnd, 3, 200, 150)
	actions.OnTouch(end)
	g.OnTouch(end)
	g.Update(time.Millisecond)
	actions.Step()
	if !g.Triggered(input.GestureTap) || !actions.JustPressed("tap") {
		t.Fatal("a tap outside every bound region did not raise GestureTap")
	}
}

func TestGestureIgnoresTouchControlsFlick(t *testing.T) {
	controls := newTestControls(t, `version: 1
reference: {width: 400, height: 200}
controls:
  - {id: move, kind: stick, anchor: bottomLeft, offset: {x: 20, y: 20}, size: {width: 120, height: 120}, axisX: moveX, axisY: moveY}
`)
	controls.Resize(core.Size{Width: 400, Height: 200}, core.Edges{})
	actions := input.NewActions()
	controls.BindActions(actions)
	g := input.NewGestureRecognizer(actions)
	g.BindGesture("swipe", input.GestureSwipeRight)
	g.BindGesture("tap", input.GestureTap)

	// A quick flick on the stick's frame is a stick input, not a swipe or a tap.
	g.OnTouch(touchAt(core.TouchStart, 1, 80, 120))
	controls.Pad().OnTouch(touchAt(core.TouchStart, 1, 80, 120))
	g.Update(time.Millisecond)
	if !controls.Stick("move").Active() {
		t.Fatal("the stick did not take the touch")
	}
	g.OnTouch(touchAt(core.TouchMove, 1, 130, 120))
	controls.Pad().OnTouch(touchAt(core.TouchMove, 1, 130, 120))
	g.Update(time.Millisecond)
	g.OnTouch(touchAt(core.TouchEnd, 1, 130, 120))
	controls.Pad().OnTouch(touchAt(core.TouchEnd, 1, 130, 120))
	g.Update(time.Millisecond)
	actions.Step()
	if g.Triggered(input.GestureSwipeRight) || g.Triggered(input.GestureTap) || actions.Pressed("swipe") {
		t.Fatal("a flick on a TouchControls stick also raised a gesture")
	}
	if controls.Stick("move").Active() {
		t.Fatal("the stick stayed active after the finger lifted")
	}
}

func TestGesturePinchPanDrivesCamera(t *testing.T) {
	var _ tilemap.TwoFingerGesture = (*input.GestureRecognizer)(nil)

	cam := &tilemap.Camera{X: 40, Y: 30, Zoom: 2, Width: 320, Height: 180}
	g := input.NewGestureRecognizer(nil)
	midpoint := core.Point{X: 120, Y: 70}

	g.OnTouch(twoTouches(core.TouchStart, 60, 70, 180, 70))
	g.Update(time.Millisecond)
	if !cam.ApplyPinchPan(g) {
		t.Fatal("ApplyPinchPan reported no two-finger gesture on the touch-down step")
	}

	// Spreading the fingers 1.5 times about their midpoint zooms by 1.5 and keeps its world point fixed.
	before := cam.ViewToWorld(midpoint)
	g.OnTouch(twoTouches(core.TouchMove, 30, 70, 210, 70))
	g.Update(time.Millisecond)
	if got := g.PinchStepScale(); got != 1.5 {
		t.Fatalf("PinchStepScale = %v, want 1.5", got)
	}
	if !cam.ApplyPinchPan(g) {
		t.Fatal("ApplyPinchPan reported no two-finger gesture")
	}
	if cam.Zoom != 3 {
		t.Fatalf("Zoom = %v, want 3", cam.Zoom)
	}
	if after := cam.ViewToWorld(midpoint); !nearPoint(before, after, 0.01) {
		t.Fatalf("world point under the midpoint moved from %#v to %#v", before, after)
	}

	// Moving both fingers by (16, 8) at the same spacing pans the camera so the point under them stays put.
	panAnchor := cam.ViewToWorld(midpoint)
	g.OnTouch(twoTouches(core.TouchMove, 46, 78, 226, 78))
	g.Update(time.Millisecond)
	if delta, ok := g.Pan(); !ok || delta != (core.Point{X: 16, Y: 8}) {
		t.Fatalf("Pan = %#v, %v, want (16, 8)", delta, ok)
	}
	if !cam.ApplyPinchPan(g) {
		t.Fatal("ApplyPinchPan reported no two-finger gesture")
	}
	newMidpoint := core.Point{X: midpoint.X + 16, Y: midpoint.Y + 8}
	if after := cam.ViewToWorld(newMidpoint); !nearPoint(panAnchor, after, 0.01) {
		t.Fatalf("world point under the moving fingers moved from %#v to %#v", panAnchor, after)
	}
	if cam.Zoom != 3 {
		t.Fatalf("Zoom = %v after a pan, want 3", cam.Zoom)
	}
	// The camera follows the fingers, so it moves opposite to them in world points at zoom 3.
	if !nearPoint(core.Point{X: core.Points(cam.X), Y: core.Points(cam.Y)}, core.Point{X: 28, Y: 24}, 0.001) {
		t.Fatalf("camera moved to (%v, %v), want (28, 24)", cam.X, cam.Y)
	}
}
