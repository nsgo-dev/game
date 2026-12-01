package gameui

import (
	"slices"

	"github.com/nsgo-dev/nsgo/core"
)

// CanvasNodes returns the visible, screen-reader nodes in a built screen. Nodes use the widget ID as their stable CanvasNode ID and are ordered from top to bottom, then left to right. Call it after Layout or Draw and add each node to the canvas drawing with Drawing.Node.
func (s *BuiltScreen) CanvasNodes() []core.CanvasNode {
	if s == nil {
		return nil
	}
	nodes := make([]core.CanvasNode, 0, len(s.records))
	for _, rec := range s.records {
		if rec.widget == nil || widgetHidden(rec.widget) {
			continue
		}
		n, ok := canvasNodeForWidget(rec.widget)
		if !ok {
			continue
		}
		n.ID = rec.doc.ID
		nodes = append(nodes, n)
	}
	slices.SortStableFunc(nodes, func(a, b core.CanvasNode) int {
		ay, by := float32(a.Bounds.Origin.Y), float32(b.Bounds.Origin.Y)
		if ay != by {
			if ay < by {
				return -1
			}
			return 1
		}
		ax, bx := float32(a.Bounds.Origin.X), float32(b.Bounds.Origin.X)
		if ax < bx {
			return -1
		}
		if ax > bx {
			return 1
		}
		return 0
	})
	return nodes
}

// HandleCanvasAccessibilityAction dispatches an assistive-technology action received from a Canvas to the matching widget. It returns false when the node is unknown, hidden, disabled, or does not support the action.
func (s *BuiltScreen) HandleCanvasAccessibilityAction(ev core.CanvasActionEvent) bool {
	if s == nil || s.Root == nil || ev.NodeID == "" {
		return false
	}
	for _, rec := range s.records {
		if rec.doc.ID != ev.NodeID || rec.widget == nil || widgetHidden(rec.widget) {
			continue
		}
		if !s.Root.SetFocus(rec.widget) {
			return false
		}
		switch ev.Action {
		case core.ActionActivate:
			return s.Root.Activate()
		case core.ActionIncrement:
			if ev.HasValue {
				if slider, ok := rec.widget.(*Slider); ok && !slider.Disabled {
					return slider.SetValue(ev.Value)
				}
			}
			return s.Root.Adjust(1)
		case core.ActionDecrement:
			if ev.HasValue {
				if slider, ok := rec.widget.(*Slider); ok && !slider.Disabled {
					return slider.SetValue(ev.Value)
				}
			}
			return s.Root.Adjust(-1)
		default:
			return false
		}
	}
	return false
}

func canvasNodeForWidget(w Widget) (core.CanvasNode, bool) {
	if w == nil || w.spec().Hidden {
		return core.CanvasNode{}, false
	}
	n := core.CanvasNode{Bounds: w.Bounds()}
	switch v := w.(type) {
	case *Label:
		n.Role, n.Label = core.RoleText, v.Text
	case *Button:
		n.Role, n.Label, n.Disabled = core.RoleButton, v.Text, v.Disabled
	case *TouchButton:
		n.Role, n.Label, n.Disabled = core.RoleButton, v.Text, v.Disabled
	case *Toggle:
		n.Role, n.Label, n.Disabled = core.RoleCheckbox, v.Label, v.Disabled
		if v.Checked {
			n.Checked = core.CheckedTrue
		} else {
			n.Checked = core.CheckedFalse
		}
	case *Slider:
		n.Role, n.Label, n.Disabled = core.RoleAdjustable, v.Label, v.Disabled
		min, max := v.boundsRange()
		n.Value, n.Min, n.Max, n.Step = v.Value, min, max, v.effectiveStep()
	case *ProgressBar:
		n.Role, n.Label = core.RoleProgressBar, v.Label
		n.Min, n.Max = progressBounds(v.Min, v.Max)
		n.Value = v.Value
	case *ImageProgress:
		n.Role = core.RoleProgressBar
		n.Min, n.Max = progressBounds(v.Min, v.Max)
		n.Value = v.Value
	default:
		return core.CanvasNode{}, false
	}
	if n.Label == "" && n.Role == core.RoleText {
		return core.CanvasNode{}, false
	}
	return n, true
}

func progressBounds(min, max float32) (float32, float32) {
	if min == 0 && max == 0 {
		return 0, 1
	}
	if max < min {
		return max, min
	}
	return min, max
}
