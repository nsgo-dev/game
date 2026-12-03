package gameui

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
)

func TestScreenPointerFilterBuildAndHitSemantics(t *testing.T) {
	doc := &ScreenDoc{Version: 1, DesignWidth: 100, DesignHeight: 100, Nodes: []ScreenNodeDoc{
		{ID: "pass", Type: NodeContainer, PointerFilter: "pass", Width: 40, Height: 40},
		{ID: "ignore", Type: NodeContainer, PointerFilter: "ignore", Width: 40, Height: 40, Offset: &ScreenOffsetDoc{X: 50}},
	}}
	built, err := BuildScreen(doc, ScreenBuildOptions{})
	if err != nil {
		t.Fatal(err)
	}
	built.Root.Layout(core.Bounds{Size: core.Size{Width: 100, Height: 100}})
	if got := built.Widget("pass").(*ScreenCanvas).PointerFilter; got != PointerPass {
		t.Fatalf("pass filter = %v", got)
	}
	if built.Root.OnPointerDown(core.Point{X: 60, Y: 10}) {
		t.Fatal("ignore container consumed a pointer")
	}
	if !built.Root.OnPointerDown(core.Point{X: 10, Y: 10}) {
		t.Fatal("pass container did not report its hit")
	}
}

func TestScreenPointerFilterRejectsUnknownValue(t *testing.T) {
	doc := &ScreenDoc{Version: 1, DesignWidth: 100, DesignHeight: 100, Nodes: []ScreenNodeDoc{{ID: "bad", Type: NodeContainer, PointerFilter: "bubble"}}}
	if _, err := BuildScreen(doc, ScreenBuildOptions{}); err == nil {
		t.Fatal("BuildScreen accepted unknown pointerFilter")
	}
}
