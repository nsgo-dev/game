package gameui_test

import (
	"testing"
	"time"

	"github.com/nsgo-dev/game/pkg/gameui"
	"github.com/nsgo-dev/nsgo/core"
)

func TestDragStateSlopAcceptAndCancel(t *testing.T) {
	var dropped any
	state := &gameui.DragState{}
	state.Begin(&gameui.DragSource{Data: "sword", Slop: 4}, core.Point{X: 10, Y: 10})
	if state.Move(core.Point{X: 12, Y: 12}) {
		t.Fatal("drag started inside slop")
	}
	if !state.Move(core.Point{X: 15, Y: 10}) {
		t.Fatal("drag did not start after slop")
	}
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
	state.Reset()
	if state.Visible() != nil {
		t.Fatal("tooltip remained visible after reset")
	}
}
