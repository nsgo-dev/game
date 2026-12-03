package gameui_test

import (
	"math"
	"testing"
	"time"

	"github.com/nsgo-dev/game/pkg/gameui"
	"github.com/nsgo-dev/nsgo/core"
)

func TestDragStateSlopAcceptAndCancel(t *testing.T) {
	var dropped any
	state := &gameui.DragState{}
	state.Begin(&gameui.DragSource{Data: "sword", Slop: 4, Preview: func() gameui.Widget { return &gameui.Custom{} }}, core.Point{X: 10, Y: 10})
	if state.Move(core.Point{X: 12, Y: 12}) || state.Preview() != nil {
		t.Fatal("drag started inside slop")
	}
	if !state.Move(core.Point{X: 15, Y: 10}) || state.Preview() == nil {
		t.Fatal("drag did not start after slop")
	}
	rejected := &gameui.DropTarget{Accept: func(v any) bool { return v == "bow" }, OnDrop: func(v any) { dropped = v }}
	if state.SetTarget(rejected) {
		t.Fatal("rejected target returned true")
	}
	if state.End() || dropped != nil {
		t.Fatal("rejected target accepted drop")
	}

	state.Begin(&gameui.DragSource{Data: "sword", Slop: 4}, core.Point{X: 10, Y: 10})
	state.Move(core.Point{X: 15, Y: 10})
	target := &gameui.DropTarget{Accept: func(v any) bool { return v == "sword" }, OnDrop: func(v any) { dropped = v }}
	if !state.SetTarget(target) || !state.End() || dropped != "sword" {
		t.Fatalf("drop failed: accepted=%v data=%v", state.SetTarget(target), dropped)
	}
	state.Begin(&gameui.DragSource{Data: "shield"}, core.Point{})
	state.Cancel()
	if state.End() {
		t.Fatal("cancelled drag ended")
	}
}

func TestDragAndTooltipNilAndNonFiniteSafety(t *testing.T) {
	var nilDrag *gameui.DragState
	nilDrag.Begin(&gameui.DragSource{Data: "x"}, core.Point{})
	if nilDrag.Move(core.Point{X: 100}) || nilDrag.SetTarget(&gameui.DropTarget{}) || nilDrag.Preview() != nil || nilDrag.End() {
		t.Fatal("nil DragState should be inert")
	}
	nilDrag.Cancel()

	var drag gameui.DragState
	drag.Begin(&gameui.DragSource{Data: "x", Slop: float32(math.NaN())}, core.Point{X: 0, Y: 0})
	if drag.Move(core.Point{X: core.Points(math.NaN()), Y: 0}) {
		t.Fatal("NaN move should not activate drag")
	}
	if !drag.Move(core.Point{X: 10, Y: 0}) {
		t.Fatal("NaN slop should fall back to default slop")
	}
	drag.Begin(&gameui.DragSource{Data: "x"}, core.Point{X: core.Points(math.Inf(1)), Y: 0})
	if drag.Move(core.Point{X: 10, Y: 0}) {
		t.Fatal("Inf begin point should be ignored")
	}

	var nilTip *gameui.TooltipState
	nilTip.Set(&gameui.Tooltip{})
	if nilTip.Tick(time.Second) != nil || nilTip.Visible() != nil {
		t.Fatal("nil TooltipState should be inert")
	}
	nilTip.Reset()
}

func TestTooltipStateDelayAndReset(t *testing.T) {
	tip := &gameui.Tooltip{Delay: 100 * time.Millisecond, Content: func() gameui.Widget { return &gameui.Custom{} }}
	var state gameui.TooltipState
	state.Set(tip)
	if state.Tick(99*time.Millisecond) != nil {
		t.Fatal("tooltip shown before delay")
	}
	if state.Tick(time.Millisecond) == nil {
		t.Fatal("tooltip not shown at delay")
	}
	state.Set(nil)
	if state.Visible() != nil || state.Tick(time.Second) != nil {
		t.Fatal("Set(nil) did not clear tooltip")
	}
	state.Set(tip)
	state.Tick(100 * time.Millisecond)
	state.Reset()
	if state.Visible() != nil {
		t.Fatal("tooltip remained visible after reset")
	}
}
