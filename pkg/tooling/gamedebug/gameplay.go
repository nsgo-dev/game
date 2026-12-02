//go:build !release

package gamedebug

import (
	"fmt"
	"math"
	"slices"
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
}

func (d *threeFingerTapDetector) handle(ev core.TouchEvent) bool {
	switch ev.Phase {
	case core.TouchStart:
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
		}
		if len(ev.Touches) > d.peakFingers {
			d.peakFingers = len(ev.Touches)
		}
		if len(ev.Touches) > 3 {
			d.disqualified = true
		}
		for _, t := range ev.Touches {
			if _, ok := d.starts[t.ID]; !ok {
				d.starts[t.ID] = t.Position
			}
		}
		return false

	case core.TouchMove:
		if !d.active || d.disqualified {
			return false
		}
		if len(ev.Touches) > 3 {
			d.disqualified = true
			return false
		}
		for _, t := range ev.Touches {
			if start, ok := d.starts[t.ID]; ok {
				dx := float64(t.Position.X - start.X)
				dy := float64(t.Position.Y - start.Y)
				if math.Hypot(dx, dy) > threeFingerTapMaxMove {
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
		remaining := 0
		for _, t := range ev.Touches {
			if t.Changed {
				anyChanged = true
				if start, ok := d.starts[t.ID]; ok {
					dx := float64(t.Position.X - start.X)
					dy := float64(t.Position.Y - start.Y)
					if math.Hypot(dx, dy) > threeFingerTapMaxMove {
						d.disqualified = true
					}
				}
			} else {
				remaining++
			}
		}
		// If a synthetic event did not mark Changed on any touch, treat all listed touches as lifted.
		if !anyChanged {
			remaining = 0
		}
		if remaining > 0 {
			return false
		}
		tapped := !d.disqualified && d.peakFingers == 3
		if tapped && d.startTime > 0 && ev.Time > d.startTime && ev.Time-d.startTime > threeFingerTapMaxDuration {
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
}

// HandleTouch feeds a touch event into the overlay's three-finger tap recognizer and toggles the overlay when a clean three-finger tap completes. It returns true when the event triggered a toggle.
func (o *Overlay) HandleTouch(ev core.TouchEvent) bool {
	if o == nil {
		return false
	}
	if o.threeFingerTap.handle(ev) {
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
	if o == nil || c == nil || c.Name() == "" {
		return
	}
	name := c.Name()
	for i, existing := range o.categories {
		if existing.Name() == name {
			o.categories[i] = c
			o.bumpCategories()
			return
		}
	}
	o.categories = append(o.categories, c)
	o.bumpCategories()
}

// UnregisterCategory removes the gameplay debugger Category with the given name and reports whether one was removed.
func (o *Overlay) UnregisterCategory(name string) bool {
	if o == nil || name == "" {
		return false
	}
	for i, existing := range o.categories {
		if existing.Name() == name {
			o.categories = slices.Delete(o.categories, i, i+1)
			o.bumpCategories()
			return true
		}
	}
	return false
}

// Categories returns a copy of the registered gameplay debugger categories in registration order.
func (o *Overlay) Categories() []Category {
	if o == nil || len(o.categories) == 0 {
		return nil
	}
	return slices.Clone(o.categories)
}

// SetPickedEntity sets the entity inspected by the overlay's gameplay debugger when Options.PickedEntity is nil, and immediately refreshes category views.
func (o *Overlay) SetPickedEntity(entity string) {
	if o == nil {
		return
	}
	o.pickedEntity = entity
	o.bumpCategories()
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
	return o.pickedEntity
}

// RefreshCategories re-reads the picked entity and every registered category immediately.
func (o *Overlay) RefreshCategories() {
	if o == nil {
		return
	}
	o.lastCatEntity = o.currentPickedEntity()
	o.lastCatSnaps = o.snapshotCategories(o.lastCatEntity)
	o.bumpCategories()
}

func (o *Overlay) bumpCategories() {
	o.catTick++
	if o.catSig != nil {
		o.catSig.Set(o.catTick)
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
	if len(o.categories) == 0 || entity == "" {
		return nil
	}
	out := make([]CategorySnapshot, 0, len(o.categories))
	for _, c := range o.categories {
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
	for _, c := range o.categories {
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
			return len(o.categories) > 0 || o.currentPickedEntity() != ""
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
