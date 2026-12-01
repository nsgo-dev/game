package gameui

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
)

func TestBuiltScreenCanvasNodesExposeWidgetsAndDispatchActions(t *testing.T) {
	clicks := 0
	button := &Button{Text: "Play", OnClick: func() { clicks++ }, Width: 100, Height: 30}
	toggle := &Toggle{Label: "Music", Width: 100, Height: 30}
	slider := &Slider{Label: "Volume", Min: 0, Max: 1, Value: .5, Step: .1, Width: 100, Height: 30}
	progress := &ProgressBar{Label: "Loading", Min: 0, Max: 100, Value: 25, Width: 100, Height: 20}
	label := &Label{Text: "Status", Width: 100, Height: 20}
	root := NewRoot(&VBox{Children: []Widget{label, button, toggle, slider, progress}, Spacing: 4})
	screen := &BuiltScreen{Root: root, records: []builtNodeRecord{
		{doc: ScreenNodeDoc{ID: "label"}, widget: label},
		{doc: ScreenNodeDoc{ID: "button"}, widget: button},
		{doc: ScreenNodeDoc{ID: "toggle"}, widget: toggle},
		{doc: ScreenNodeDoc{ID: "slider"}, widget: slider},
		{doc: ScreenNodeDoc{ID: "progress"}, widget: progress},
	}}
	root.Layout(core.Bounds{Size: core.Size{Width: 320, Height: 240}})

	nodes := screen.CanvasNodes()
	if len(nodes) != 5 {
		t.Fatalf("CanvasNodes len = %d, want 5", len(nodes))
	}
	for i := 1; i < len(nodes); i++ {
		if nodes[i-1].Bounds.Origin.Y > nodes[i].Bounds.Origin.Y {
			t.Fatalf("nodes are not ordered top-to-bottom: %#v", nodes)
		}
	}
	byID := make(map[string]core.CanvasNode, len(nodes))
	for _, node := range nodes {
		byID[node.ID] = node
	}
	if byID["label"].Role != core.RoleText || byID["label"].Label != "Status" {
		t.Fatalf("label node = %#v", byID["label"])
	}
	if byID["button"].Role != core.RoleButton || !byID["button"].HasAction(core.ActionActivate) {
		t.Fatalf("button node = %#v", byID["button"])
	}
	if byID["toggle"].Role != core.RoleCheckbox || byID["toggle"].Checked != core.CheckedFalse {
		t.Fatalf("toggle node = %#v", byID["toggle"])
	}
	if byID["slider"].Role != core.RoleAdjustable || byID["slider"].Value != .5 || byID["slider"].Min != 0 || byID["slider"].Max != 1 {
		t.Fatalf("slider node = %#v", byID["slider"])
	}
	if byID["progress"].Role != core.RoleProgressBar || byID["progress"].Value != 25 {
		t.Fatalf("progress node = %#v", byID["progress"])
	}

	if !screen.HandleCanvasAccessibilityAction(core.CanvasActionEvent{NodeID: "button", Action: core.ActionActivate}) || clicks != 1 {
		t.Fatalf("button activation: handled=%v clicks=%d", clicks != 0, clicks)
	}
	if !screen.HandleCanvasAccessibilityAction(core.CanvasActionEvent{NodeID: "toggle", Action: core.ActionActivate}) || !toggle.Checked {
		t.Fatalf("toggle activation: checked=%v", toggle.Checked)
	}
	if !screen.HandleCanvasAccessibilityAction(core.CanvasActionEvent{NodeID: "slider", Action: core.ActionIncrement}) || slider.Value != .6 {
		t.Fatalf("slider increment: value=%v", slider.Value)
	}
	if !screen.HandleCanvasAccessibilityAction(core.CanvasActionEvent{NodeID: "slider", Action: core.ActionDecrement, Value: .2, HasValue: true}) || slider.Value != .2 {
		t.Fatalf("slider set value: value=%v", slider.Value)
	}
	if screen.HandleCanvasAccessibilityAction(core.CanvasActionEvent{NodeID: "missing", Action: core.ActionActivate}) {
		t.Fatal("missing node was handled")
	}
}
