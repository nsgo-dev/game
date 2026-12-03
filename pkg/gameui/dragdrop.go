package gameui

import (
	"math"
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

// DragSource describes data that a widget can pick up after the pointer moves
// beyond Slop. Preview is optional and is evaluated only when a drag starts.
type DragSource struct {
	Data    any
	Slop    float32
	Preview func() Widget
}

// DropTarget describes a widget that can accept a drag. Accept is called while
// hovering and OnDrop is called once for an accepted release.
type DropTarget struct {
	Accept  func(data any) bool
	OnDrop  func(data any)
	Preview func() Widget
}

// DragState is a small deterministic drag-and-drop state machine. Roots and
// custom widgets can share it for mouse, touch, or gamepad pointer emulation.
type DragState struct {
	source   *DragSource
	start    core.Point
	position core.Point
	preview  Widget
	target   *DropTarget
	active   bool
}

// Begin records a press. The drag remains pending until Move crosses Slop.
func (d *DragState) Begin(source *DragSource, position core.Point) {
	if d == nil {
		return
	}
	if !isFinitePoint(position) {
		*d = DragState{}
		return
	}
	*d = DragState{source: source, start: position, position: position}
}

// Move updates the pointer and reports whether a drag is active.
func (d *DragState) Move(position core.Point) bool {
	if d == nil || d.source == nil {
		return false
	}
	if !isFinitePoint(position) {
		return d.active
	}
	d.position = position
	slop := d.source.Slop
	if !isPositiveFinite32(slop) {
		slop = 6
	}
	if !d.active && math.Hypot(float64(position.X-d.start.X), float64(position.Y-d.start.Y)) >= float64(slop) {
		d.active = true
		if d.source.Preview != nil {
			d.preview = d.source.Preview()
		}
	}
	return d.active
}

// SetTarget updates the hovered drop target and returns whether it accepts the data.
func (d *DragState) SetTarget(target *DropTarget) bool {
	if d == nil || !d.active || d.source == nil {
		return false
	}
	d.target = target
	return target != nil && (target.Accept == nil || target.Accept(d.source.Data))
}

// Preview returns the current drag preview, if one was provided.
func (d *DragState) Preview() Widget {
	if d == nil || !d.active {
		return nil
	}
	return d.preview
}

// End drops the data on the current target when accepted and clears the state.
func (d *DragState) End() bool {
	if d == nil || !d.active || d.source == nil || d.target == nil {
		if d != nil {
			*d = DragState{}
		}
		return false
	}
	ok := d.target.Accept == nil || d.target.Accept(d.source.Data)
	if ok && d.target.OnDrop != nil {
		d.target.OnDrop(d.source.Data)
	}
	*d = DragState{}
	return ok
}

// Cancel abandons a pending or active drag.
func (d *DragState) Cancel() {
	if d != nil {
		*d = DragState{}
	}
}

// Tooltip describes delayed content shown while a widget is hovered or focused.
type Tooltip struct {
	Content func() Widget
	Delay   time.Duration
}

// TooltipState tracks hover time without rendering policy. Tick returns the
// tooltip content once Delay has elapsed and keeps it visible until Reset.
type TooltipState struct {
	tip     *Tooltip
	elapsed time.Duration
	visible Widget
}

// Set starts tracking a tooltip. A nil tooltip clears the state.
func (s *TooltipState) Set(tip *Tooltip) {
	if s == nil {
		return
	}
	s.Reset()
	s.tip = tip
}

// Tick advances the hover timer and returns the visible content, if any.
func (s *TooltipState) Tick(dt time.Duration) Widget {
	if s == nil || s.tip == nil || s.visible != nil || dt <= 0 {
		if s != nil {
			return s.visible
		}
		return nil
	}
	s.elapsed += dt
	delay := s.tip.Delay
	if delay <= 0 {
		delay = 500 * time.Millisecond
	}
	if s.elapsed >= delay && s.tip.Content != nil {
		s.visible = s.tip.Content()
	}
	return s.visible
}

// Visible reports the currently shown tooltip content.
func (s *TooltipState) Visible() Widget {
	if s == nil {
		return nil
	}
	return s.visible
}

// Reset hides the tooltip and clears elapsed hover time.
func (s *TooltipState) Reset() {
	if s != nil {
		s.elapsed, s.visible = 0, nil
	}
}
