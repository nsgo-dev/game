package input_test

import (
	"testing"
	"time"

	"github.com/nsgo-dev/game/pkg/input"
	"github.com/nsgo-dev/nsgo/core"
)

func twoTouches(phase core.TouchPhase, x1, y1, x2, y2 core.Points) core.TouchEvent {
	return core.TouchEvent{Phase: phase, Touches: []core.Touch{{ID: 1, Position: core.Point{X: x1, Y: y1}, Changed: true}, {ID: 2, Position: core.Point{X: x2, Y: y2}, Changed: true}}}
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
