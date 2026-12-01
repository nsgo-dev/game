package gameui

import "github.com/nsgo-dev/nsgo/core"

// CustomWidget is the drawing and measurement contract implemented by a game-owned widget.
type CustomWidget interface {
	// Measure returns the preferred size using the current theme.
	Measure(MeasureContext) core.Size
	// Draw renders the widget inside bounds with its current interaction state.
	Draw(*core.Drawing, core.Bounds, WidgetState, *Theme)
}

// MeasureContext describes theme information available while measuring a custom widget.
type MeasureContext struct {
	// Theme is the active game UI theme.
	Theme *Theme
}

type customPointer interface{ OnPointer(core.Point, string) bool }
type customFocusable interface{ Focusable() bool }
type customHitTester interface{ HitTest(core.Point) bool }

// Custom adapts a game-owned CustomWidget into the gameui layout and focus tree.
type Custom struct {
	// Impl supplies measurement and drawing for the widget.
	Impl CustomWidget
	// Width and Height override the measured size when positive.
	Width, Height float32
	// MinWidth and MinHeight constrain the measured size.
	MinWidth, MinHeight float32
	// Flex receives extra space in its parent box layout.
	Flex float32
	// Align controls cross-axis placement in its parent box layout.
	Align Align
	// Hidden excludes the widget from layout, drawing, focus, and hit testing.
	Hidden bool
	// FocusOrder controls explicit keyboard/gamepad focus ordering.
	FocusOrder int
	// Transform holds per-node translation, scale, rotation, pivot, and opacity.
	Transform Transform
	// OnContextMenu runs on right-click or touch long-press over this widget.
	OnContextMenu func(core.Point)
	bounds        core.Bounds
}

// Bounds returns the rectangle assigned by the last layout pass.
func (c *Custom) Bounds() core.Bounds { return c.bounds }
func (c *Custom) spec() layoutSpec {
	return layoutSpec{Width: c.Width, Height: c.Height, MinWidth: c.MinWidth, MinHeight: c.MinHeight, Flex: c.Flex, Align: c.Align, Hidden: c.Hidden}
}
func (c *Custom) measure(t *Theme) core.Size {
	if c.Impl == nil {
		return core.Size{Width: core.Points(c.Width), Height: core.Points(c.Height)}
	}
	s := c.Impl.Measure(MeasureContext{Theme: t})
	if c.Width > 0 {
		s.Width = core.Points(c.Width)
	}
	if c.Height > 0 {
		s.Height = core.Points(c.Height)
	}
	if float32(s.Width) < c.MinWidth {
		s.Width = core.Points(c.MinWidth)
	}
	if float32(s.Height) < c.MinHeight {
		s.Height = core.Points(c.MinHeight)
	}
	return s
}
func (c *Custom) layout(b core.Bounds, t *Theme) { c.bounds = b }
func (c *Custom) draw(d *core.Drawing, t *Theme, st WidgetState) {
	if c.Impl != nil {
		c.Impl.Draw(d, c.bounds, st, t)
	}
}
func (c *Custom) focusable() bool {
	if c.Impl == nil {
		return false
	}
	if f, ok := c.Impl.(customFocusable); ok {
		return f.Focusable()
	}
	return true
}
func (c *Custom) childWidgets() []Widget            { return nil }
func (c *Custom) setBounds(b core.Bounds)           { c.bounds = b }
func (c *Custom) focusOrder() int                   { return c.FocusOrder }
func (c *Custom) widgetTransform() *Transform       { return &c.Transform }
func (c *Custom) contextMenuFunc() func(core.Point) { return c.OnContextMenu }
func (c *Custom) hitTestPoint(p core.Point) bool {
	if h, ok := c.Impl.(customHitTester); ok {
		return h.HitTest(p)
	}
	return c.bounds.Contains(p)
}
