//go:build !release

package gamedebug

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

const (
	threeFingerTapMaxMove     = 24.0
	threeFingerTapMaxDuration = 500 * time.Millisecond
	maxOverlayVLogEntries     = 4
)

// threeFingerTapDetector detects a clean three-finger tap gesture (3 simultaneous fingers lifting without dragging or exceeding a short tap duration) to toggle the debug overlay on touch devices.
type threeFingerTapDetector struct {
	active       bool
	disqualified bool
	peakFingers  int
	startTime    time.Duration
	starts       map[int]core.Point
	down         map[int]struct{}
}

func (d *threeFingerTapDetector) handle(ev core.TouchEvent) bool {
	switch ev.Phase {
	case core.TouchStart:
		if len(ev.Touches) == 0 {
			return false
		}
		if !d.active {
			d.active = true
			d.disqualified = false
			d.peakFingers = 0
			d.startTime = ev.Time
			if d.starts == nil {
				d.starts = make(map[int]core.Point, 3)
			} else {
				clear(d.starts)
			}
			if d.down == nil {
				d.down = make(map[int]struct{}, 3)
			} else {
				clear(d.down)
			}
		}
		for _, t := range ev.Touches {
			d.down[t.ID] = struct{}{}
			if _, ok := d.starts[t.ID]; !ok {
				d.starts[t.ID] = t.Position
			}
		}
		if len(d.down) > d.peakFingers {
			d.peakFingers = len(d.down)
		}
		if len(d.down) > 3 || len(d.starts) > 3 {
			d.disqualified = true
		}
		return false

	case core.TouchMove:
		if !d.active || d.disqualified {
			return false
		}
		for _, t := range ev.Touches {
			if start, ok := d.starts[t.ID]; ok {
				dx := float64(t.Position.X - start.X)
				dy := float64(t.Position.Y - start.Y)
				if !(math.Hypot(dx, dy) <= threeFingerTapMaxMove) {
					d.disqualified = true
					return false
				}
			}
		}
		return false

	case core.TouchCancel:
		d.reset()
		return false

	case core.TouchEnd:
		if !d.active {
			return false
		}
		anyChanged := false
		for _, t := range ev.Touches {
			if t.Changed {
				anyChanged = true
				break
			}
		}
		for _, t := range ev.Touches {
			released := t.Changed || !anyChanged
			if start, ok := d.starts[t.ID]; ok {
				dx := float64(t.Position.X - start.X)
				dy := float64(t.Position.Y - start.Y)
				if !(math.Hypot(dx, dy) <= threeFingerTapMaxMove) {
					d.disqualified = true
				}
			}
			if released {
				delete(d.down, t.ID)
			}
		}
		if len(d.down) > 0 {
			return false
		}
		tapped := !d.disqualified && d.peakFingers == 3
		if tapped && ev.Time >= d.startTime && ev.Time-d.startTime > threeFingerTapMaxDuration {
			tapped = false
		}
		d.reset()
		return tapped
	}
	return false
}

func (d *threeFingerTapDetector) reset() {
	d.active = false
	d.disqualified = false
	d.peakFingers = 0
	d.startTime = 0
	clear(d.starts)
	clear(d.down)
}

// HandleTouch feeds a touch event into the overlay's three-finger tap recognizer and toggles the overlay when a clean three-finger tap completes. It returns true when the event triggered a toggle.
func (o *Overlay) HandleTouch(ev core.TouchEvent) bool {
	if o == nil {
		return false
	}
	o.touchMu.Lock()
	triggered := o.threeFingerTap.handle(ev)
	o.touchMu.Unlock()
	if triggered {
		o.Toggle()
		return true
	}
	return false
}

// WrapView wraps child and the overlay's View inside a full-size container whose OnTouch listens for a three-finger tap to toggle the overlay on touch devices without intercepting single-finger game input.
// Under -tags release, WrapView returns child directly.
func (o *Overlay) WrapView(cx *core.Scope, child core.Node) core.Node {
	if o == nil {
		return child
	}
	return core.View{
		TestID: "debug-overlay-host",
		Style:  core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1)},
		OnTouch: func(ev core.TouchEvent) {
			o.HandleTouch(ev)
		},
		Children: []core.Node{
			child,
			o.View(cx),
		},
	}
}

// RegisterCategory adds a gameplay debugger Category to the overlay, replacing any existing category with the same Name.
func (o *Overlay) RegisterCategory(c Category) {
	if o == nil || c == nil {
		return
	}
	name := c.Name()
	if strings.TrimSpace(name) == "" {
		return
	}
	o.catMu.Lock()
	replaced := false
	for i, existing := range o.categories {
		if existing.Name() == name {
			o.categories[i] = c
			replaced = true
			break
		}
	}
	if !replaced {
		o.categories = append(o.categories, c)
	}
	o.catTick++
	tick := o.catTick
	o.catMu.Unlock()
	if o.catSig != nil {
		o.catSig.Set(tick)
	}
}

// UnregisterCategory removes the gameplay debugger Category with the given name and reports whether one was removed.
func (o *Overlay) UnregisterCategory(name string) bool {
	if o == nil || strings.TrimSpace(name) == "" {
		return false
	}
	o.catMu.Lock()
	removed := false
	var tick uint64
	for i, existing := range o.categories {
		if existing.Name() == name {
			o.categories = slices.Delete(o.categories, i, i+1)
			o.catTick++
			tick = o.catTick
			removed = true
			break
		}
	}
	o.catMu.Unlock()
	if removed && o.catSig != nil {
		o.catSig.Set(tick)
	}
	return removed
}

// Categories returns a copy of the registered gameplay debugger categories in registration order.
func (o *Overlay) Categories() []Category {
	if o == nil {
		return nil
	}
	o.catMu.RLock()
	defer o.catMu.RUnlock()
	if len(o.categories) == 0 {
		return nil
	}
	return slices.Clone(o.categories)
}

func (o *Overlay) hasCategories() bool {
	o.catMu.RLock()
	n := len(o.categories)
	o.catMu.RUnlock()
	return n > 0
}

// SetPickedEntity sets the entity inspected by the overlay's gameplay debugger when Options.PickedEntity is nil, and immediately refreshes category views.
func (o *Overlay) SetPickedEntity(entity string) {
	if o == nil {
		return
	}
	o.catMu.Lock()
	o.pickedEntity = entity
	o.catTick++
	tick := o.catTick
	o.catMu.Unlock()
	if o.catSig != nil {
		o.catSig.Set(tick)
	}
}

// PickedEntity returns the currently picked entity ID from Options.PickedEntity if set, otherwise the value set via SetPickedEntity.
func (o *Overlay) PickedEntity() string {
	if o == nil {
		return ""
	}
	if o.catSig != nil {
		_ = o.catSig.Get()
	}
	return o.currentPickedEntity()
}

func (o *Overlay) currentPickedEntity() string {
	if o.opts.PickedEntity != nil {
		return o.opts.PickedEntity()
	}
	o.catMu.RLock()
	entity := o.pickedEntity
	o.catMu.RUnlock()
	return entity
}

// RefreshCategories re-reads the picked entity and every registered category immediately.
func (o *Overlay) RefreshCategories() {
	if o == nil {
		return
	}
	entity := o.currentPickedEntity()
	snaps := o.snapshotCategories(entity)
	o.catMu.Lock()
	o.lastCatEntity = entity
	o.lastCatSnaps = snaps
	o.catTick++
	tick := o.catTick
	o.catMu.Unlock()
	if o.catSig != nil {
		o.catSig.Set(tick)
	}
}

// CategorySnapshots evaluates every registered gameplay debugger category for the currently picked entity.
func (o *Overlay) CategorySnapshots() []CategorySnapshot {
	if o == nil {
		return nil
	}
	return o.snapshotCategories(o.currentPickedEntity())
}

func (o *Overlay) snapshotCategories(entity string) []CategorySnapshot {
	if entity == "" {
		return nil
	}
	cats := o.Categories()
	if len(cats) == 0 {
		return nil
	}
	out := make([]CategorySnapshot, 0, len(cats))
	for _, c := range cats {
		out = append(out, CategorySnapshot{
			Name:   c.Name(),
			Fields: slices.Clone(c.Snapshot(entity)),
		})
	}
	return out
}

// DrawCategories invokes Draw(entity, d) on every registered Category that also implements CategoryDrawer while the overlay is visible and a picked entity is active.
func (o *Overlay) DrawCategories(d *core.Drawing) {
	if o == nil || d == nil || !o.Visible() {
		return
	}
	entity := o.currentPickedEntity()
	if entity == "" {
		return
	}
	for _, c := range o.Categories() {
		if cd, ok := c.(CategoryDrawer); ok {
			d.Save()
			cd.Draw(entity, d)
			d.Restore()
		}
	}
}

// VLog returns the visual log attached to the overlay via Options.VLog, or nil.
func (o *Overlay) VLog() *VLog {
	if o == nil {
		return nil
	}
	return o.opts.VLog
}

// DrawVLog draws recorded visual-log shapes from Options.VLog for entity at step (or at the latest recorded step when step == 0) into d while the overlay is visible.
func (o *Overlay) DrawVLog(d *core.Drawing, entity string, step uint64, col core.Color) {
	if o == nil || d == nil || o.opts.VLog == nil || !o.Visible() {
		return
	}
	if step == 0 {
		_, maxStep, ok := o.opts.VLog.StepRange()
		if !ok {
			return
		}
		step = maxStep
	}
	shapes := o.opts.VLog.Shapes(entity, step, step)
	if len(shapes) == 0 {
		return
	}
	o.shapes.DrawVLogShapes(d, shapes, col)
}

func (o *Overlay) gameplayDebuggerView() core.Node {
	return core.Show{
		When: func() bool {
			if o.catSig != nil {
				_ = o.catSig.Get()
			}
			return o.hasCategories() || o.currentPickedEntity() != ""
		},
		Then: func(cx *core.Scope) core.Node {
			return core.View{
				TestID: "debug-gameplay-debugger",
				Style:  sectionDividerStyle,
				Children: []core.Node{
					core.Dynamic(func(cx *core.Scope) core.Node {
						if o.catSig != nil {
							_ = o.catSig.Get()
						}
						if o.frameSig != nil {
							_ = o.frameSig.Get()
						}
						entity := o.currentPickedEntity()
						if entity == "" {
							return core.Text{
								TestID:  "debug-picked-entity",
								Content: "Picked: none",
								Style:   mutedTextStyle,
							}
						}
						nodes := []core.Node{
							core.Text{
								TestID:  "debug-picked-entity",
								Content: "Picked: " + entity,
								Style:   sectionHeaderStyle,
							},
						}
						for _, snap := range o.snapshotCategories(entity) {
							nodes = append(nodes, core.Text{
								TestID:  "debug-category-" + snap.Name,
								Content: snap.Name,
								Style:   sceneNameStyle,
							})
							if len(snap.Fields) == 0 {
								nodes = append(nodes, core.Text{
									Content: "  (empty)",
									Style:   mutedTextStyle,
								})
								continue
							}
							for _, f := range snap.Fields {
								nodes = append(nodes, core.View{
									Style: core.Style{
										Direction:      core.Row,
										JustifyContent: core.JustifySpaceBetween,
										Gap:            8,
										Padding:        core.Edges{Left: 8},
									},
									Children: []core.Node{
										core.Text{Content: f.Name, Style: layerLabelStyle},
										core.Text{Content: f.Value, Style: layerCountStyle},
									},
								})
							}
						}
						if o.opts.VLog != nil {
							entries := o.opts.VLog.Entries(entity, "", 0, 0)
							if len(entries) > 0 {
								start := max(0, len(entries)-maxOverlayVLogEntries)
								nodes = append(nodes, core.Text{
									TestID:  "debug-vlog-recent",
									Content: fmt.Sprintf("VLog (%d)", len(entries)),
									Style:   sectionHeaderStyle,
								})
								for _, e := range entries[start:] {
									line := fmt.Sprintf("#%d [%s] %s", e.Step, e.Category, e.Message)
									if e.Message == "" && len(e.Fields) > 0 {
										line = fmt.Sprintf("#%d [%s] %s=%s", e.Step, e.Category, e.Fields[0].Name, e.Fields[0].Value)
									}
									st := layerLabelStyle
									switch e.Level {
									case VLogWarn:
										st = breakTextStyle
									case VLogError:
										st = alertTextStyle
									}
									nodes = append(nodes, core.Text{Content: line, Style: st})
								}
							}
						}
						return core.Group(nodes)
					}),
				},
			}
		},
	}
}

func categorySnapshotsEqual(a, b []CategorySnapshot) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Name != b[i].Name || !slices.Equal(a[i].Fields, b[i].Fields) {
			return false
		}
	}
	return true
}
