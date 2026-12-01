package gameui

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/game/pkg/input"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/gamepad"
)

// LayerClip is a playable animation clip used for optional layer open and close transitions.
// Both *animclip.Player and *tween.Timeline implement LayerClip.
type LayerClip interface {
	Restart()
	Update(dt time.Duration)
	Done() bool
}

// LayerOptions configures a layer pushed onto a Layers stack.
type LayerOptions struct {
	// Modal blocks pointer, touch, keyboard, gamepad, and navigation input from reaching layers below this one.
	Modal bool
	// Dim fills the full draw bounds behind this layer before drawing its Root (for example core.RGBA(0x000000, 0.5)).
	// Zero or core.Transparent disables dimming.
	Dim core.Color
	// CloseOnBack pops this layer when NavBack, Escape, Back, or gamepad East is pressed while it is active.
	CloseOnBack bool
	// CloseOnTapOutside pops this layer when a pointer or touch press lands outside its content bounds.
	CloseOnTapOutside bool
	// OnClose is invoked once after the layer finishes closing (immediately when CloseClip is nil).
	OnClose func()
	// Navigator optionally supplies an existing SpatialNavigator for this layer.
	// When nil, Push creates a new SpatialNavigator attached to the layer's Root.
	Navigator *SpatialNavigator
	// InitialFocus optionally focuses a specific widget when this layer is pushed.
	InitialFocus Widget
	// ContentBounds optionally overrides the window-coordinate rectangle treated as inside the layer
	// for CloseOnTapOutside. When nil, Layers checks the visible widgets of the layer's Root.
	ContentBounds func() core.Bounds
	// OpenClip optionally plays when the layer is pushed. Nil opens immediately.
	OpenClip LayerClip
	// CloseClip optionally plays when the layer closes; the layer stays visible until CloseClip.Done()
	// returns true during Update. Nil closes immediately.
	CloseClip LayerClip
}

// Layer is a handle to a single UI layer inside a Layers stack.
type Layer struct {
	owner    *Layers
	root     *Root
	nav      *SpatialNavigator
	screen   *BuiltScreen
	settings *SettingsMenu
	opts     LayerOptions
	base     bool

	restoreTarget *Layer
	savedFocus    Widget

	opening bool
	closing bool
	closed  bool
}

// Root returns the gameui.Root drawn and interacted with by this layer.
func (layer *Layer) Root() *Root {
	if layer == nil {
		return nil
	}
	return layer.root
}

// Navigator returns the SpatialNavigator attached to this layer.
func (layer *Layer) Navigator() *SpatialNavigator {
	if layer == nil {
		return nil
	}
	return layer.nav
}

// Options returns a copy of the LayerOptions this layer was pushed with.
func (layer *Layer) Options() LayerOptions {
	if layer == nil {
		return LayerOptions{}
	}
	return layer.opts
}

// IsBase reports whether this layer is the base layer passed to NewLayers.
func (layer *Layer) IsBase() bool {
	return layer != nil && layer.base
}

// Closing reports whether this layer is currently playing its CloseClip before removal.
func (layer *Layer) Closing() bool {
	return layer != nil && layer.closing
}

// Closed reports whether this layer has been removed from its Layers stack.
func (layer *Layer) Closed() bool {
	return layer != nil && layer.closed
}

// Close pops this layer from its Layers stack (or begins its CloseClip if configured).
// Base layers cannot be closed. Calling Close on an already closing or closed layer is a no-op.
func (layer *Layer) Close() bool {
	if layer == nil || layer.owner == nil || layer.base || layer.closed || layer.closing {
		return false
	}
	return layer.owner.closeLayer(layer)
}

func (layer *Layer) layout(bounds core.Bounds) {
	if layer == nil {
		return
	}
	if layer.settings != nil {
		layer.settings.Layout(bounds)
		return
	}
	if layer.root != nil {
		layer.root.Layout(bounds)
	}
}

func (layer *Layer) draw(d *core.Drawing, bounds core.Bounds) {
	if layer == nil || d == nil {
		return
	}
	if layer.opts.Dim != 0 && layer.opts.Dim != core.Transparent {
		w := float32(bounds.Size.Width)
		h := float32(bounds.Size.Height)
		if w > 0 && h > 0 {
			d.Save()
			d.SetFillColor(layer.opts.Dim).FillPath(
				rectPath(float32(bounds.Origin.X), float32(bounds.Origin.Y), w, h, 0),
				core.NonZero,
			)
			d.Restore()
		}
	}
	if layer.settings != nil {
		layer.settings.Draw(d, bounds)
		return
	}
	if layer.root != nil {
		layer.root.Draw(d, bounds)
	}
}

func (layer *Layer) onPointerMove(p core.Point) bool {
	if layer.settings != nil {
		return layer.settings.OnPointerMove(p)
	}
	if layer.root != nil {
		return layer.root.OnPointerMove(p)
	}
	return false
}

func (layer *Layer) onPointerDown(p core.Point) bool {
	if layer.settings != nil {
		return layer.settings.OnPointerDown(p)
	}
	if layer.root != nil {
		return layer.root.OnPointerDown(p)
	}
	return false
}

func (layer *Layer) onPointerUp(p core.Point) bool {
	if layer.settings != nil {
		return layer.settings.OnPointerUp(p)
	}
	if layer.root != nil {
		return layer.root.OnPointerUp(p)
	}
	return false
}

func (layer *Layer) onPress(ev core.PressEvent) bool {
	if layer.settings != nil {
		return layer.settings.OnPress(ev)
	}
	if layer.root != nil {
		return layer.root.OnPress(ev)
	}
	return false
}

func (layer *Layer) containsContent(p core.Point) bool {
	if layer == nil {
		return false
	}
	if layer.opts.ContentBounds != nil {
		b := layer.opts.ContentBounds()
		return b.Size.Width > 0 && b.Size.Height > 0 && b.Contains(p)
	}
	if layer.root == nil || layer.root.Child == nil {
		return false
	}
	vp, ok := layer.root.mapPoint(p)
	if !ok {
		return false
	}
	return widgetContainsContent(layer.root.Child, vp)
}

func (layer *Layer) hasFocusables() bool {
	if layer == nil || layer.root == nil {
		return false
	}
	layer.root.syncFocusables()
	return len(layer.root.focusables) > 0
}

func widgetContainsContent(w Widget, p core.Point) bool {
	if w == nil || w.spec().Hidden {
		return false
	}
	for _, c := range w.childWidgets() {
		if widgetContainsContent(c, p) {
			return true
		}
	}
	switch v := w.(type) {
	case *Panel:
		if !panelHasVisibleSurface(v) {
			return false
		}
		return boundsContainsNonEmpty(v.Bounds(), p)
	case *VBox:
		if v.DrawBackground == nil && v.FrameDrawer == nil && v.NineSlice == nil {
			return false
		}
		return boundsContainsNonEmpty(v.Bounds(), p)
	case *HBox:
		if v.DrawBackground == nil && v.FrameDrawer == nil && v.NineSlice == nil {
			return false
		}
		return boundsContainsNonEmpty(v.Bounds(), p)
	case *ScreenCanvas:
		if v.Background == 0 || v.Background == core.Transparent {
			return false
		}
		return boundsContainsNonEmpty(v.Bounds(), p)
	case *Spacer:
		return false
	case *ColorRect:
		if v.Color == 0 || v.Color == core.Transparent {
			return false
		}
		return boundsContainsNonEmpty(v.Bounds(), p)
	default:
		if ht, ok := w.(customHitTestWidget); ok && ht.hitTestPoint(p) {
			return true
		}
		return boundsContainsNonEmpty(w.Bounds(), p)
	}
}

func panelHasVisibleSurface(p *Panel) bool {
	if p == nil {
		return false
	}
	if p.DrawBackground != nil || p.FrameDrawer != nil || p.NineSlice != nil {
		return true
	}
	if p.Background != core.Transparent {
		return true
	}
	return p.Border != core.Transparent
}

func boundsContainsNonEmpty(b core.Bounds, p core.Point) bool {
	return b.Size.Width > 0 && b.Size.Height > 0 && b.Contains(p)
}

// Layers manages a stack of gameui.Root layers drawn bottom-to-top with modal input blocking,
// optional dimming, tap-outside and Back dismissal, per-layer SpatialNavigator instances,
// and automatic focus save and restore across push and pop.
type Layers struct {
	stack  []*Layer
	bounds core.Bounds

	activeTouchID  int
	hasActiveTouch bool

	prevPadButtons map[int]uint32
	prevStickX     int
	prevStickY     int
}

// NewLayers creates a layer stack with base as its bottom non-closable base layer.
// Passing nil starts an empty stack.
func NewLayers(base *Root) *Layers {
	l := &Layers{
		prevPadButtons: make(map[int]uint32),
	}
	if base != nil {
		l.stack = append(l.stack, &Layer{
			owner: l,
			root:  base,
			nav:   NewSpatialNavigator(base),
			base:  true,
		})
	}
	return l
}

// Base returns the base layer passed to NewLayers, or nil if created with nil.
func (l *Layers) Base() *Layer {
	if l == nil || len(l.stack) == 0 || !l.stack[0].base {
		return nil
	}
	return l.stack[0]
}

// Top returns the topmost layer in the stack (including a layer currently playing its CloseClip), or nil when empty.
func (l *Layers) Top() *Layer {
	if l == nil || len(l.stack) == 0 {
		return nil
	}
	return l.stack[len(l.stack)-1]
}

// Len returns the number of layers currently in the stack, including the base layer when present.
func (l *Layers) Len() int {
	if l == nil {
		return 0
	}
	return len(l.stack)
}

// Layers returns a bottom-to-top snapshot of all layers currently in the stack.
func (l *Layers) Layers() []*Layer {
	if l == nil || len(l.stack) == 0 {
		return nil
	}
	return slices.Clone(l.stack)
}

// HasModal reports whether any layer currently in the stack is modal.
func (l *Layers) HasModal() bool {
	return l.topModalIndex() >= 0
}

// Active returns the layer that currently receives keyboard, gamepad, and navigation input,
// or nil if the stack is empty. When a modal layer is present, Active returns the topmost
// modal layer (even if non-modal overlays such as toasts sit above it).
func (l *Layers) Active() *Layer {
	if l == nil || len(l.stack) == 0 {
		return nil
	}
	if idx := l.topModalIndex(); idx >= 0 {
		return l.stack[idx]
	}
	for i := len(l.stack) - 1; i >= 0; i-- {
		layer := l.stack[i]
		if layer.closing {
			continue
		}
		if layer.settings != nil || layer.hasFocusables() {
			return layer
		}
	}
	for i := len(l.stack) - 1; i >= 0; i-- {
		if !l.stack[i].closing {
			return l.stack[i]
		}
	}
	return nil
}

func (l *Layers) topModalIndex() int {
	if l == nil {
		return -1
	}
	for i := len(l.stack) - 1; i >= 0; i-- {
		if l.stack[i].opts.Modal {
			return i
		}
	}
	return -1
}

// Push adds root on top of the stack configured by opts and returns its Layer handle.
// Pushing a modal layer saves and clears focus on the previously active layer so popping restores it.
// Returns nil when l or root is nil.
func (l *Layers) Push(root *Root, opts LayerOptions) *Layer {
	if l == nil || root == nil {
		return nil
	}
	nav := opts.Navigator
	if nav == nil {
		nav = NewSpatialNavigator(root)
	}
	return l.pushLayer(&Layer{
		owner: l,
		root:  root,
		nav:   nav,
		opts:  opts,
	})
}

// PushScreen pushes a built *.screen.yaml screen directly onto the stack, reusing built.Navigator
// (and its explicit focus-order overrides) unless opts.Navigator overrides it.
// Returns nil when l, built, or built.Root is nil.
func (l *Layers) PushScreen(built *BuiltScreen, opts LayerOptions) *Layer {
	if l == nil || built == nil || built.Root == nil {
		return nil
	}
	nav := opts.Navigator
	if nav == nil {
		nav = built.Navigator
	}
	if nav == nil {
		nav = NewSpatialNavigator(built.Root)
	}
	return l.pushLayer(&Layer{
		owner:  l,
		root:   built.Root,
		nav:    nav,
		screen: built,
		opts:   opts,
	})
}

// PushSettings pushes a SettingsMenu as a layer without modifying its API, delegating tab switching,
// control-rebinding capture, cycle options, and full-screen synchronization to menu while participating
// in modal input blocking, dimming, tap-outside dismissal, and focus save/restore.
// Returns nil when l, menu, or menu.Root() is nil.
func (l *Layers) PushSettings(menu *SettingsMenu, opts LayerOptions) *Layer {
	if l == nil || menu == nil || menu.Root() == nil {
		return nil
	}
	nav := opts.Navigator
	if nav == nil {
		nav = menu.Navigator()
	}
	if nav == nil {
		nav = NewSpatialNavigator(menu.Root())
	}
	return l.pushLayer(&Layer{
		owner:    l,
		root:     menu.Root(),
		nav:      nav,
		settings: menu,
		opts:     opts,
	})
}

func (l *Layers) pushLayer(layer *Layer) *Layer {
	if layer.opts.Modal {
		prev := l.Active()
		if prev != nil {
			layer.restoreTarget = prev
			if !prev.closing && prev.root != nil {
				if prev.root.oskOpen() {
					prev.root.OnScreenKeyboard.Close(false)
				}
				layer.savedFocus = prev.root.Focused()
				prev.root.ClearFocus()
			}
		}
		for _, below := range l.stack {
			below.root.clearPointerState()
		}
	}

	l.stack = append(l.stack, layer)

	if l.bounds.Size.Width > 0 && l.bounds.Size.Height > 0 {
		layer.layout(l.bounds)
	}

	if layer.opts.InitialFocus != nil {
		layer.nav.SetFocus(layer.opts.InitialFocus)
	} else if layer.opts.Modal && layer.root != nil && layer.root.Focused() == nil {
		layer.root.FocusNext()
	}

	if layer.opts.OpenClip != nil {
		layer.opening = true
		layer.opts.OpenClip.Restart()
		if layer.opts.OpenClip.Done() {
			layer.opening = false
		}
	}
	return layer
}

// Pop closes the topmost non-base layer and returns it, or nil if no closable layer is open.
// If the topmost non-base layer is already playing its CloseClip, Pop returns nil without
// disturbing layers underneath.
func (l *Layers) Pop() *Layer {
	if l == nil || len(l.stack) == 0 {
		return nil
	}
	top := l.stack[len(l.stack)-1]
	if top.base || top.closing || top.closed {
		return nil
	}
	if l.closeLayer(top) {
		return top
	}
	return nil
}

// PopAll closes every non-base layer from top to bottom and returns how many layers began closing or closed.
func (l *Layers) PopAll() int {
	if l == nil {
		return 0
	}
	snapshot := slices.Clone(l.stack)
	closed := 0
	for i := len(snapshot) - 1; i >= 0; i-- {
		layer := snapshot[i]
		if layer.base || layer.closing || layer.closed {
			continue
		}
		if l.closeLayer(layer) {
			closed++
		}
	}
	return closed
}

func (l *Layers) closeLayer(target *Layer) bool {
	idx := slices.Index(l.stack, target)
	if idx < 0 || target.base || target.closed || target.closing {
		return false
	}
	target.opening = false
	if target.root != nil {
		target.root.DismissKeyboard()
	}
	if target.opts.CloseClip != nil {
		target.closing = true
		target.root.clearPointerState()
		target.opts.CloseClip.Restart()
		if target.opts.CloseClip.Done() {
			l.finishRemove(target)
		}
		return true
	}
	l.finishRemove(target)
	return true
}

func (l *Layers) finishRemove(target *Layer) {
	idx := slices.Index(l.stack, target)
	if idx < 0 {
		return
	}
	target.closing = false
	target.opening = false
	target.closed = true
	if target.root != nil {
		target.root.DismissKeyboard()
		target.root.clearPointerState()
	}

	// If another modal layer above target was going to restore focus to target,
	// hand off target's saved restore state so focus still lands on the right layer
	// when that upper modal eventually closes.
	handedOff := false
	for i := idx + 1; i < len(l.stack); i++ {
		if l.stack[i].restoreTarget == target {
			l.stack[i].restoreTarget = target.restoreTarget
			l.stack[i].savedFocus = target.savedFocus
			handedOff = true
			break
		}
	}

	l.stack = slices.Delete(l.stack, idx, idx+1)

	if !handedOff && target.restoreTarget != nil && !target.restoreTarget.closed && !target.restoreTarget.closing {
		restore := target.restoreTarget
		// Only restore focus immediately if restore is now the active layer (no modal sits above it).
		if l.Active() == restore && restore.root != nil {
			if target.savedFocus != nil {
				if !restore.root.SetFocus(target.savedFocus) {
					restore.root.FocusNext()
				}
			}
		}
	}

	target.restoreTarget = nil
	target.savedFocus = nil

	if target.opts.OnClose != nil {
		target.opts.OnClose()
	}
}

// Update advances any playing OpenClip or CloseClip animations and steps one-switch scanning
// on the active layer's SpatialNavigator. Returns true if any animation finished or focus moved.
func (l *Layers) Update(dt time.Duration) bool {
	if l == nil || dt <= 0 {
		return false
	}
	changed := false
	snapshot := slices.Clone(l.stack)
	for _, layer := range snapshot {
		if layer.closed {
			continue
		}
		if layer.opening && layer.opts.OpenClip != nil {
			layer.opts.OpenClip.Update(dt)
			if layer.opts.OpenClip.Done() {
				layer.opening = false
				changed = true
			}
		}
		if layer.closing && layer.opts.CloseClip != nil {
			layer.opts.CloseClip.Update(dt)
			if layer.opts.CloseClip.Done() {
				l.finishRemove(layer)
				changed = true
			}
		}
	}
	if active := l.Active(); active != nil && !active.closing && active.nav != nil {
		if active.nav.Step(dt) {
			changed = true
		}
	}
	return changed
}

// Layout lays out every layer in the stack into bounds from bottom to top.
func (l *Layers) Layout(bounds core.Bounds) {
	if l == nil {
		return
	}
	l.bounds = bounds
	for _, layer := range l.stack {
		layer.layout(bounds)
	}
}

// Draw lays out and draws every layer in the stack from bottom to top, rendering each layer's
// optional Dim backdrop immediately before its Root. Caller drawing state is preserved.
func (l *Layers) Draw(d *core.Drawing, bounds core.Bounds) {
	if l == nil || d == nil {
		return
	}
	l.bounds = bounds
	for _, layer := range l.stack {
		layer.draw(d, bounds)
	}
}

// DrawFocusRing draws the active layer's SpatialNavigator focus ring into d.
func (l *Layers) DrawFocusRing(d *core.Drawing) {
	if l == nil || d == nil {
		return
	}
	if active := l.Active(); active != nil && !active.closing && active.nav != nil {
		active.nav.DrawFocusRing(d)
	}
}

func clearHoverIn(layers []*Layer) {
	for _, layer := range layers {
		layer.root.clearHover()
	}
}

func clearPointerIn(layers []*Layer) {
	for _, layer := range layers {
		layer.root.clearPointerState()
	}
}

// OnPointerMove updates hover state and drags any active slider, stopping at the topmost modal layer.
// Returns true if the pointer hit an interactive widget, dragged a slider, or was blocked by a modal layer.
func (l *Layers) OnPointerMove(p core.Point) bool {
	if l == nil || len(l.stack) == 0 {
		return false
	}
	snapshot := slices.Clone(l.stack)
	stopIdx := max(0, l.topModalIndex())

	// Keep an active slider drag smooth even if the pointer passes over a non-modal overlay.
	for i := len(snapshot) - 1; i >= stopIdx; i-- {
		layer := snapshot[i]
		if !layer.closed && !layer.closing && layer.root != nil && layer.root.dragging != nil {
			clearHoverIn(snapshot[:i])
			return layer.onPointerMove(p)
		}
	}

	for i := len(snapshot) - 1; i >= 0; i-- {
		layer := snapshot[i]
		if layer.closed {
			continue
		}
		if layer.closing {
			if layer.opts.Modal {
				clearHoverIn(snapshot[:i])
				return true
			}
			continue
		}
		if layer.onPointerMove(p) {
			clearHoverIn(snapshot[:i])
			return true
		}
		if layer.opts.Modal {
			clearHoverIn(snapshot[:i])
			return true
		}
	}
	return false
}

// OnPointerDown routes a pointer press start from top to bottom, stopping at the topmost modal layer.
// If the press lands outside a layer with CloseOnTapOutside set, that layer is closed.
// Returns true if an interactive widget was hit or a modal layer blocked the press.
func (l *Layers) OnPointerDown(p core.Point) bool {
	if l == nil || len(l.stack) == 0 {
		return false
	}
	snapshot := slices.Clone(l.stack)
	dismissedTapOutside := false
	for i := len(snapshot) - 1; i >= 0; i-- {
		layer := snapshot[i]
		if layer.closed {
			continue
		}
		if layer.closing {
			if layer.opts.Modal {
				return true
			}
			continue
		}
		if layer.onPointerDown(p) {
			clearPointerIn(snapshot[:i])
			return true
		}
		if layer.opts.Modal {
			if !dismissedTapOutside && layer.opts.CloseOnTapOutside && !layer.containsContent(p) {
				l.closeLayer(layer)
			}
			return true
		}
		if !dismissedTapOutside && layer.opts.CloseOnTapOutside && !layer.containsContent(p) {
			l.closeLayer(layer)
			dismissedTapOutside = true
		}
	}
	return false
}

// OnPointerUp finishes any active press or slider drag, stopping at the topmost modal layer.
// Returns true if a press/drag was handled or blocked by a modal layer.
func (l *Layers) OnPointerUp(p core.Point) bool {
	if l == nil || len(l.stack) == 0 {
		return false
	}
	snapshot := slices.Clone(l.stack)
	stopIdx := max(0, l.topModalIndex())

	// Finish an active press or drag on an unblocked layer even if the pointer moved over a non-modal overlay.
	for i := len(snapshot) - 1; i >= stopIdx; i-- {
		layer := snapshot[i]
		if !layer.closed && !layer.closing && layer.root != nil && (layer.root.pressed != nil || layer.root.dragging != nil) {
			return layer.onPointerUp(p)
		}
	}

	for i := len(snapshot) - 1; i >= 0; i-- {
		layer := snapshot[i]
		if layer.closed {
			continue
		}
		if layer.closing {
			if layer.opts.Modal {
				return true
			}
			continue
		}
		if layer.onPointerUp(p) {
			return true
		}
		if layer.opts.Modal {
			return true
		}
	}
	return false
}

// OnPress routes a core.Canvas PressEvent to the active layer (for keyboard presses) or top-to-bottom
// (for pointer/touch presses), respecting Modal blocking and CloseOnTapOutside.
func (l *Layers) OnPress(ev core.PressEvent) bool {
	if l == nil || len(l.stack) == 0 {
		return false
	}
	if ev.Keyboard {
		return l.HandleAction(NavConfirm)
	}
	snapshot := slices.Clone(l.stack)
	dismissedTapOutside := false
	for i := len(snapshot) - 1; i >= 0; i-- {
		layer := snapshot[i]
		if layer.closed {
			continue
		}
		if layer.closing {
			if layer.opts.Modal {
				return true
			}
			continue
		}
		if layer.onPress(ev) {
			clearPointerIn(snapshot[:i])
			return true
		}
		if layer.opts.Modal {
			if !dismissedTapOutside && layer.opts.CloseOnTapOutside && !layer.containsContent(ev.Position) {
				l.closeLayer(layer)
			}
			return true
		}
		if !dismissedTapOutside && layer.opts.CloseOnTapOutside && !layer.containsContent(ev.Position) {
			l.closeLayer(layer)
			dismissedTapOutside = true
		}
	}
	return false
}

// OnTouch routes touch start, move, end, and cancel events through the layer stack.
func (l *Layers) OnTouch(ev core.TouchEvent) bool {
	if l == nil || len(l.stack) == 0 {
		return false
	}
	switch ev.Phase {
	case core.TouchStart:
		if l.hasActiveTouch || len(ev.Touches) == 0 {
			return l.HasModal()
		}
		picked := ev.Touches[0]
		for _, t := range ev.Touches {
			if t.Changed {
				picked = t
				break
			}
		}
		l.activeTouchID = picked.ID
		l.hasActiveTouch = true
		return l.OnPointerDown(picked.Position)

	case core.TouchMove:
		if !l.hasActiveTouch {
			return l.HasModal()
		}
		for _, t := range ev.Touches {
			if t.ID == l.activeTouchID {
				return l.OnPointerMove(t.Position)
			}
		}
		return l.HasModal()

	case core.TouchEnd:
		if !l.hasActiveTouch {
			return l.HasModal()
		}
		hasChanged := false
		for _, t := range ev.Touches {
			if t.Changed {
				hasChanged = true
				break
			}
		}
		for _, t := range ev.Touches {
			if t.ID == l.activeTouchID && (t.Changed || !hasChanged) {
				l.hasActiveTouch = false
				return l.OnPointerUp(t.Position)
			}
		}
		return l.HasModal()

	case core.TouchCancel:
		if !l.hasActiveTouch {
			return l.HasModal()
		}
		l.hasActiveTouch = false
		for _, layer := range l.stack {
			layer.root.clearPointerState()
		}
		return true

	default:
		return false
	}
}

func (l *Layers) handleBack() bool {
	if l == nil || len(l.stack) == 0 {
		return false
	}
	modalIdx := l.topModalIndex()
	// Check non-modal layers above the topmost modal (if any) for CloseOnBack.
	for i := len(l.stack) - 1; i > modalIdx; i-- {
		layer := l.stack[i]
		if layer.closing {
			continue
		}
		if layer.opts.CloseOnBack && !layer.base {
			l.closeLayer(layer)
			return true
		}
	}

	target := l.Active()
	if target == nil {
		return false
	}
	if target.closing {
		return target.opts.Modal
	}
	if target.root != nil && target.root.oskOpen() {
		target.root.OnScreenKeyboard.Close(false)
		return true
	}
	if target.settings != nil {
		if target.settings.CapturingAction() != "" {
			target.settings.CancelCapture()
			return true
		}
		if target.opts.CloseOnBack && !target.base {
			l.closeLayer(target)
			return true
		}
		target.settings.HandleAction(NavBack)
		return true
	}
	if target.opts.CloseOnBack && !target.base {
		l.closeLayer(target)
		return true
	}
	if target.nav != nil && target.nav.Back() {
		return true
	}
	return target.opts.Modal
}

// OnKeyDown routes keyboard navigation, confirmation, and Escape/Back dismissal to the active layer.
// When a modal layer is present, keys never reach layers underneath and OnKeyDown returns true.
func (l *Layers) OnKeyDown(ev core.KeyEvent) bool {
	if l == nil || len(l.stack) == 0 {
		return false
	}
	key := strings.ToLower(strings.TrimSpace(ev.Key))
	active := l.Active()
	if active == nil {
		return false
	}
	if active.closing {
		return active.opts.Modal
	}

	// SettingsMenu control-rebinding capture consumes Escape (to cancel) and any other key (to bind)
	// before CloseOnBack can pop the settings layer.
	if active.settings != nil && active.settings.CapturingAction() != "" {
		handled := active.settings.OnKeyDown(ev)
		return handled || active.opts.Modal
	}

	switch key {
	case "escape", "esc", "back":
		return l.handleBack()
	}

	if active.settings != nil {
		handled := active.settings.OnKeyDown(ev)
		return handled || active.opts.Modal
	}

	if active.root != nil && (active.root.oskOpen() || active.root.hasFocusedTextInput()) {
		prev := active.root.Focused()
		if active.root.OnKeyDown(ev) {
			if active.nav != nil && active.nav.OnFocusChange != nil {
				if next := active.root.Focused(); next != prev {
					active.nav.OnFocusChange(prev, next)
				}
			}
			return true
		}
	}

	var handled bool
	switch key {
	case "up", "arrowup":
		handled = active.nav.HandleAction(NavUp)
	case "down", "arrowdown":
		handled = active.nav.HandleAction(NavDown)
	case "left", "arrowleft":
		handled = active.nav.HandleAction(NavLeft)
	case "right", "arrowright":
		handled = active.nav.HandleAction(NavRight)
	case "enter", "return", "space", " ":
		handled = active.nav.HandleAction(NavConfirm)
	default:
		if active.root != nil {
			prev := active.root.Focused()
			handled = active.root.OnKeyDown(ev)
			if handled && active.nav != nil && active.nav.OnFocusChange != nil {
				if next := active.root.Focused(); next != prev {
					active.nav.OnFocusChange(prev, next)
				}
			}
		}
	}
	return handled || active.opts.Modal
}

// HandleAction dispatches a logical NavAction to the active layer.
// NavBack closes the top layer when CloseOnBack is set; modal layers block navigation from reaching layers below.
func (l *Layers) HandleAction(action NavAction) bool {
	if l == nil || len(l.stack) == 0 || action == NavNone {
		return false
	}
	if action == NavBack {
		return l.handleBack()
	}
	active := l.Active()
	if active == nil {
		return false
	}
	if active.closing {
		return active.opts.Modal
	}
	var handled bool
	if active.settings != nil {
		handled = active.settings.HandleAction(action)
	} else if active.nav != nil {
		handled = active.nav.HandleAction(action)
	}
	return handled || active.opts.Modal
}

// StepActions polls logical UI navigation actions using pressed (for example wrapping input.Actions.JustPressed)
// and dispatches triggered actions in deterministic order to the active layer. If an action pushes or pops
// a layer, remaining actions in the same tick are skipped so input does not leak into the newly active layer.
func (l *Layers) StepActions(pressed func(NavAction) bool) bool {
	if l == nil || pressed == nil || len(l.stack) == 0 {
		return false
	}
	order := [6]NavAction{NavUp, NavDown, NavLeft, NavRight, NavConfirm, NavBack}
	handled := false
	startActive := l.Active()
	for _, act := range order {
		if l.Active() != startActive {
			break
		}
		if pressed(act) && l.HandleAction(act) {
			handled = true
		}
	}
	if startActive != nil && l.Active() == startActive && !startActive.closing && startActive.nav != nil {
		scan := startActive.nav.Scan
		if scan.Enabled && scan.Select != NavNone && scan.Select != NavConfirm && pressed(scan.Select) {
			if startActive.nav.ScanSelect() {
				handled = true
			}
		}
	}
	return handled
}

// OnGamepadButton processes a single rising-edge gamepad button press on the active layer.
// When the active layer is a SettingsMenu, LB/RB switch tabs and capture mode binds any button.
func (l *Layers) OnGamepadButton(btn gamepad.Button) bool {
	if l == nil || len(l.stack) == 0 || int(btn) >= gamepad.ButtonCount {
		return false
	}
	active := l.Active()
	if active == nil {
		return false
	}
	if active.closing {
		return active.opts.Modal
	}
	if active.settings != nil {
		if active.settings.CapturingAction() != "" {
			return active.settings.OnGamepadButton(btn) || active.opts.Modal
		}
		if btn == gamepad.ButtonEast {
			return l.handleBack()
		}
		return active.settings.OnGamepadButton(btn) || active.opts.Modal
	}
	if active.root != nil && active.root.oskOpen() {
		return active.root.HandleGamepadButton(btn) || active.opts.Modal
	}
	switch btn {
	case gamepad.ButtonDPadUp:
		return l.HandleAction(NavUp)
	case gamepad.ButtonDPadDown:
		return l.HandleAction(NavDown)
	case gamepad.ButtonDPadLeft:
		return l.HandleAction(NavLeft)
	case gamepad.ButtonDPadRight:
		return l.HandleAction(NavRight)
	case gamepad.ButtonSouth:
		return l.HandleAction(NavConfirm)
	case gamepad.ButtonEast:
		return l.HandleAction(NavBack)
	default:
		return active.opts.Modal
	}
}

// SyncGamepad records the currently held gamepad buttons and left-stick position as the baseline
// without triggering any actions, so buttons held when opening a layer do not fire immediately.
func (l *Layers) SyncGamepad(pads []gamepad.Pad) {
	if l == nil {
		return
	}
	if l.prevPadButtons == nil {
		l.prevPadButtons = make(map[int]uint32)
	}
	clear(l.prevPadButtons)
	var stickX, stickY float32
	for i := range pads {
		p := &pads[i]
		var mask uint32
		for b := range gamepad.ButtonCount {
			if p.Pressed(gamepad.Button(b)) {
				mask |= 1 << uint(b)
			}
		}
		l.prevPadButtons[p.ID] = mask
		if ax := p.Axes[gamepad.AxisLeftX]; absf(ax) > absf(stickX) {
			stickX = ax
		}
		if ay := p.Axes[gamepad.AxisLeftY]; absf(ay) > absf(stickY) {
			stickY = ay
		}
	}
	l.prevStickX = stickDir(stickX, 0)
	l.prevStickY = stickDir(stickY, 0)
}

// StepGamepad polls connected gamepads once per frame, driving navigation, confirmation, Back dismissal,
// and SettingsMenu tab switching / control capture on button and left-stick rising edges.
func (l *Layers) StepGamepad(pads []gamepad.Pad) bool {
	if l == nil || len(l.stack) == 0 {
		return false
	}
	if l.prevPadButtons == nil {
		l.prevPadButtons = make(map[int]uint32)
	}
	if len(pads) == 0 {
		clear(l.prevPadButtons)
		l.prevStickX = 0
		l.prevStickY = 0
		return false
	}

	sorted := slices.Clone(pads)
	slices.SortStableFunc(sorted, func(a, b gamepad.Pad) int { return cmp.Compare(a.ID, b.ID) })
	for id := range l.prevPadButtons {
		stillConnected := false
		for i := range sorted {
			if sorted[i].ID == id {
				stillConnected = true
				break
			}
		}
		if !stillConnected {
			delete(l.prevPadButtons, id)
		}
	}

	var risingMask uint32
	var stickX, stickY float32
	activeDevice := input.DeviceUnknown
	for i := range sorted {
		p := &sorted[i]
		var mask uint32
		for b := range gamepad.ButtonCount {
			if p.Pressed(gamepad.Button(b)) {
				mask |= 1 << uint(b)
			}
		}
		prev := l.prevPadButtons[p.ID]
		rising := mask &^ prev
		risingMask |= rising
		l.prevPadButtons[p.ID] = mask
		if activeDevice == input.DeviceUnknown && (rising != 0 || absf(p.Axes[gamepad.AxisLeftX]) >= 0.5 || absf(p.Axes[gamepad.AxisLeftY]) >= 0.5) {
			activeDevice = gamepadDeviceKind(*p)
		}
		if ax := p.Axes[gamepad.AxisLeftX]; absf(ax) > absf(stickX) {
			stickX = ax
		}
		if ay := p.Axes[gamepad.AxisLeftY]; absf(ay) > absf(stickY) {
			stickY = ay
		}
	}

	startActive := l.Active()
	if startActive == nil {
		l.prevStickX = stickDir(stickX, l.prevStickX)
		l.prevStickY = stickDir(stickY, l.prevStickY)
		return false
	}
	if startActive.settings != nil && startActive.settings.deviceTracker != nil && activeDevice != input.DeviceUnknown {
		startActive.settings.deviceTracker.OnGamepad(activeDevice)
	}
	if startActive.root != nil && startActive.root.DeviceTracker != nil && activeDevice != input.DeviceUnknown {
		startActive.root.DeviceTracker.OnGamepad(activeDevice)
	}
	if startActive.closing {
		l.prevStickX = stickDir(stickX, l.prevStickX)
		l.prevStickY = stickDir(stickY, l.prevStickY)
		return startActive.opts.Modal && (risingMask != 0)
	}

	// SettingsMenu capture mode consumes the first newly pressed button and ignores stick drift.
	if startActive.settings != nil && startActive.settings.CapturingAction() != "" {
		l.prevStickX = stickDir(stickX, l.prevStickX)
		l.prevStickY = stickDir(stickY, l.prevStickY)
		if risingMask != 0 {
			for b := range gamepad.ButtonCount {
				if risingMask&(1<<uint(b)) != 0 {
					return startActive.settings.CaptureBinding(GamepadButtonToken(gamepad.Button(b))) || startActive.opts.Modal
				}
			}
		}
		return false
	}

	handled := false

	nextSX := stickDir(stickX, l.prevStickX)
	nextSY := stickDir(stickY, l.prevStickY)
	if nextSY != l.prevStickY && l.Active() == startActive {
		if nextSY < 0 && l.HandleAction(NavUp) {
			handled = true
		} else if nextSY > 0 && l.HandleAction(NavDown) {
			handled = true
		}
	}
	if nextSX != l.prevStickX && l.Active() == startActive {
		if nextSX < 0 && l.HandleAction(NavLeft) {
			handled = true
		} else if nextSX > 0 && l.HandleAction(NavRight) {
			handled = true
		}
	}
	l.prevStickX = nextSX
	l.prevStickY = nextSY

	btnOrder := []gamepad.Button{
		gamepad.ButtonLB,
		gamepad.ButtonRB,
		gamepad.ButtonDPadUp,
		gamepad.ButtonDPadDown,
		gamepad.ButtonDPadLeft,
		gamepad.ButtonDPadRight,
		gamepad.ButtonSouth,
		gamepad.ButtonEast,
	}
	if startActive.root != nil && startActive.root.oskOpen() {
		btnOrder = append(btnOrder,
			gamepad.ButtonWest,
			gamepad.ButtonNorth,
			gamepad.ButtonLeftStick,
			gamepad.ButtonStart,
		)
	}
	for _, btn := range btnOrder {
		if l.Active() != startActive {
			break
		}
		if risingMask&(1<<uint(btn)) != 0 {
			if l.OnGamepadButton(btn) {
				handled = true
				if startActive.settings != nil && startActive.settings.CapturingAction() != "" {
					break
				}
			}
		}
	}
	return handled
}
