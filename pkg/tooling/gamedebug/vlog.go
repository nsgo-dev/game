//go:build !release

package gamedebug

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"sync"

	"github.com/nsgo-dev/nsgo/core"
)

// VLog is a bounded visual log of entity messages, Category snapshots and debug shapes, each tagged with the fixed step it was recorded at. Once full, recording a new entry drops the oldest entry, and likewise for shapes. A VLog is safe for concurrent use, and every method on a nil *VLog is a no-op.
type VLog struct {
	mu      sync.RWMutex
	max     int
	entries vlogRing[VLogEntry]
	shapes  vlogRing[VLogShape]
}

// vlogRing keeps the newest max values; once full, a push overwrites the oldest at start.
type vlogRing[T any] struct {
	buf   []T
	start int
}

func (r *vlogRing[T]) push(v T, max int) {
	if len(r.buf) < max {
		r.buf = append(r.buf, v)
		return
	}
	r.buf[r.start] = v
	r.start = (r.start + 1) % len(r.buf)
}

// all yields the values oldest first.
func (r *vlogRing[T]) all(yield func(T) bool) {
	for i := range r.buf {
		if !yield(r.buf[(r.start+i)%len(r.buf)]) {
			return
		}
	}
}

// NewVLog returns a VLog keeping at most capacity entries and capacity shapes; DefaultVLogCapacity when capacity is 0 or less.
func NewVLog(capacity int) *VLog {
	if capacity <= 0 {
		capacity = DefaultVLogCapacity
	}
	return &VLog{max: capacity}
}

// Log records a message for entity under category at step.
func (l *VLog) Log(step uint64, entity, category string, level VLogLevel, message string) {
	l.addEntry(VLogEntry{Step: step, Entity: entity, Category: category, Level: level, Message: message})
}

// Logf formats and records a message for entity under category at step. Under -tags release, Logf is a no-op and does not format its arguments.
func (l *VLog) Logf(step uint64, entity, category string, level VLogLevel, format string, args ...any) {
	if l == nil {
		return
	}
	l.addEntry(VLogEntry{Step: step, Entity: entity, Category: category, Level: level, Message: fmt.Sprintf(format, args...)})
}

// Snapshot records what c reports for entity at step as an info entry under c's name.
func (l *VLog) Snapshot(step uint64, entity string, c Category) {
	if l == nil || c == nil {
		return
	}
	l.addEntry(VLogEntry{Step: step, Entity: entity, Category: c.Name(), Level: VLogInfo, Fields: slices.Clone(c.Snapshot(entity))})
}

// Shape records a debug shape of kind for entity at step. The points are copied.
func (l *VLog) Shape(step uint64, entity, kind string, points [][3]float32) {
	if l == nil {
		return
	}
	l.ShapeWith(VLogShape{Step: step, Entity: entity, Kind: kind, Points: points})
}

// ShapeWith records a full VLogShape, copying its points slice.
func (l *VLog) ShapeWith(s VLogShape) {
	if l == nil {
		return
	}
	s.Points = slices.Clone(s.Points)
	l.mu.Lock()
	defer l.mu.Unlock()
	l.shapes.push(s, l.max)
}

// Line records a line segment from a to b for entity at step.
func (l *VLog) Line(step uint64, entity string, a, b [3]float32) {
	l.ShapeWith(VLogShape{Step: step, Entity: entity, Kind: VLogShapeLine, Points: [][3]float32{a, b}})
}

// Arrow records a directed arrow from from to to for entity at step.
func (l *VLog) Arrow(step uint64, entity string, from, to [3]float32) {
	l.ShapeWith(VLogShape{Step: step, Entity: entity, Kind: VLogShapeArrow, Points: [][3]float32{from, to}})
}

// Circle records a circle (or 3D sphere) centered at center with radius for entity at step.
func (l *VLog) Circle(step uint64, entity string, center [3]float32, radius float32) {
	l.ShapeWith(VLogShape{Step: step, Entity: entity, Kind: VLogShapeCircle, Points: [][3]float32{center}, Radius: radius})
}

// Box records an axis-aligned box from minPt to maxPt for entity at step.
func (l *VLog) Box(step uint64, entity string, minPt, maxPt [3]float32) {
	l.ShapeWith(VLogShape{Step: step, Entity: entity, Kind: VLogShapeBox, Points: [][3]float32{minPt, maxPt}})
}

// Path records a waypoint polyline for entity at step. The points are copied.
func (l *VLog) Path(step uint64, entity string, points [][3]float32) {
	l.ShapeWith(VLogShape{Step: step, Entity: entity, Kind: VLogShapePath, Points: points})
}

// Text records a world-space text label at pos for entity at step.
func (l *VLog) Text(step uint64, entity string, pos [3]float32, text string) {
	l.ShapeWith(VLogShape{Step: step, Entity: entity, Kind: VLogShapeText, Points: [][3]float32{pos}, Text: text})
}

func (l *VLog) addEntry(e VLogEntry) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.entries.push(e, l.max)
}

// Entries returns, in recorded order, the entries whose step is in [from, to] and that match entity and category. An empty entity or category matches any, and a to of 0 means no upper bound.
func (l *VLog) Entries(entity, category string, from, to uint64) []VLogEntry {
	return l.FilterEntries(entity, category, "", from, to)
}

// FilterEntries returns, in recorded order, the entries whose step is in [from, to] and that match entity, category and level. An empty entity, category or level matches any, and a to of 0 means no upper bound.
func (l *VLog) FilterEntries(entity, category string, level VLogLevel, from, to uint64) []VLogEntry {
	if l == nil {
		return nil
	}
	l.mu.RLock()
	defer l.mu.RUnlock()
	var out []VLogEntry
	for e := range l.entries.all {
		if (entity == "" || e.Entity == entity) &&
			(category == "" || e.Category == category) &&
			(level == "" || e.Level == level) &&
			inSteps(e.Step, from, to) {
			out = append(out, e)
		}
	}
	return out
}

// Entities returns the sorted distinct non-empty entity names currently present in entries or shapes.
func (l *VLog) Entities() []string {
	if l == nil {
		return nil
	}
	l.mu.RLock()
	defer l.mu.RUnlock()
	seen := make(map[string]struct{})
	for e := range l.entries.all {
		if e.Entity != "" {
			seen[e.Entity] = struct{}{}
		}
	}
	for s := range l.shapes.all {
		if s.Entity != "" {
			seen[s.Entity] = struct{}{}
		}
	}
	if len(seen) == 0 {
		return nil
	}
	out := make([]string, 0, len(seen))
	for name := range seen {
		out = append(out, name)
	}
	slices.Sort(out)
	return out
}

// Categories returns the sorted distinct non-empty category names currently present in entries or shapes.
func (l *VLog) Categories() []string {
	if l == nil {
		return nil
	}
	l.mu.RLock()
	defer l.mu.RUnlock()
	seen := make(map[string]struct{})
	for e := range l.entries.all {
		if e.Category != "" {
			seen[e.Category] = struct{}{}
		}
	}
	for s := range l.shapes.all {
		if s.Category != "" {
			seen[s.Category] = struct{}{}
		}
	}
	if len(seen) == 0 {
		return nil
	}
	out := make([]string, 0, len(seen))
	for name := range seen {
		out = append(out, name)
	}
	slices.Sort(out)
	return out
}

// StepRange returns the inclusive minimum and maximum fixed step retained in the log, or ok == false when the log is empty.
func (l *VLog) StepRange() (minStep, maxStep uint64, ok bool) {
	if l == nil {
		return 0, 0, false
	}
	l.mu.RLock()
	defer l.mu.RUnlock()
	update := func(step uint64) {
		if !ok {
			minStep, maxStep, ok = step, step, true
			return
		}
		if step < minStep {
			minStep = step
		}
		if step > maxStep {
			maxStep = step
		}
	}
	for e := range l.entries.all {
		update(e.Step)
	}
	for s := range l.shapes.all {
		update(s.Step)
	}
	return minStep, maxStep, ok
}

// Clear removes every recorded entry and shape from the log.
func (l *VLog) Clear() {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.entries = vlogRing[VLogEntry]{}
	l.shapes = vlogRing[VLogShape]{}
}

// LoadJSONL reads a JSON Lines visual log via ReadVLog and replaces the log's retained entries and shapes with its contents (respecting the log's capacity).
func (l *VLog) LoadJSONL(r io.Reader) error {
	if l == nil {
		return nil
	}
	entries, shapes, err := ReadVLog(r)
	if err != nil {
		return err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.entries = vlogRing[VLogEntry]{}
	l.shapes = vlogRing[VLogShape]{}
	for _, e := range entries {
		e.Fields = slices.Clone(e.Fields)
		l.entries.push(e, l.max)
	}
	for _, s := range shapes {
		s.Points = slices.Clone(s.Points)
		l.shapes.push(s, l.max)
	}
	return nil
}

// Shapes returns, in recorded order, the shapes whose step is in [from, to] and that match entity. An empty entity matches any, and a to of 0 means no upper bound.
func (l *VLog) Shapes(entity string, from, to uint64) []VLogShape {
	if l == nil {
		return nil
	}
	l.mu.RLock()
	defer l.mu.RUnlock()
	var out []VLogShape
	for s := range l.shapes.all {
		if (entity == "" || s.Entity == entity) && inSteps(s.Step, from, to) {
			out = append(out, s)
		}
	}
	return out
}

func inSteps(step, from, to uint64) bool {
	return step >= from && (to == 0 || step <= to)
}

// Len reports how many entries and shapes the log holds.
func (l *VLog) Len() (entries, shapes int) {
	if l == nil {
		return 0, 0
	}
	l.mu.RLock()
	defer l.mu.RUnlock()
	return len(l.entries.buf), len(l.shapes.buf)
}

type vlogHeader struct {
	Format  string `json:"format"`
	Version int    `json:"version"`
}

type vlogEntryLine struct {
	Type string `json:"type"`
	VLogEntry
}

type vlogShapeLine struct {
	Type string `json:"type"`
	VLogShape
}

// WriteJSONL writes the log as JSON Lines: a header line naming VLogFormat and VLogVersion, then every entry and then every shape in recorded order, each tagged with "type": "entry" or "shape".
func (l *VLog) WriteJSONL(w io.Writer) error {
	enc := json.NewEncoder(w)
	if err := enc.Encode(vlogHeader{Format: VLogFormat, Version: VLogVersion}); err != nil {
		return err
	}
	if l == nil {
		return nil
	}
	l.mu.RLock()
	defer l.mu.RUnlock()
	for e := range l.entries.all {
		if err := enc.Encode(vlogEntryLine{Type: "entry", VLogEntry: e}); err != nil {
			return err
		}
	}
	for s := range l.shapes.all {
		if err := enc.Encode(vlogShapeLine{Type: "shape", VLogShape: s}); err != nil {
			return err
		}
	}
	return nil
}

// ReadVLog reads a log written by WriteJSONL. It refuses a missing or unknown header, an unknown record type or level, and unknown fields.
func ReadVLog(r io.Reader) ([]VLogEntry, []VLogShape, error) {
	dec := json.NewDecoder(r)
	var header vlogHeader
	if err := decodeStrict(dec, &header); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, nil, errors.New("gamedebug: visual log has no header")
		}
		return nil, nil, fmt.Errorf("gamedebug: visual log header: %w", err)
	}
	if header.Format != VLogFormat || header.Version != VLogVersion {
		return nil, nil, fmt.Errorf("gamedebug: visual log header is %q version %d, want %q version %d", header.Format, header.Version, VLogFormat, VLogVersion)
	}
	var entries []VLogEntry
	var shapes []VLogShape
	for n := 2; ; n++ {
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			if errors.Is(err, io.EOF) {
				return entries, shapes, nil
			}
			return nil, nil, fmt.Errorf("gamedebug: visual log record %d: %w", n, err)
		}
		var kind struct {
			Type string `json:"type"`
		}
		if err := json.Unmarshal(raw, &kind); err != nil {
			return nil, nil, fmt.Errorf("gamedebug: visual log record %d: %w", n, err)
		}
		rec := json.NewDecoder(bytes.NewReader(raw))
		switch kind.Type {
		case "entry":
			var line vlogEntryLine
			if err := decodeStrict(rec, &line); err != nil {
				return nil, nil, fmt.Errorf("gamedebug: visual log record %d: %w", n, err)
			}
			switch line.Level {
			case VLogInfo, VLogWarn, VLogError:
			default:
				return nil, nil, fmt.Errorf("gamedebug: visual log record %d: unknown level %q", n, line.Level)
			}
			entries = append(entries, line.VLogEntry)
		case "shape":
			var line vlogShapeLine
			if err := decodeStrict(rec, &line); err != nil {
				return nil, nil, fmt.Errorf("gamedebug: visual log record %d: %w", n, err)
			}
			shapes = append(shapes, line.VLogShape)
		default:
			return nil, nil, fmt.Errorf("gamedebug: visual log record %d: unknown type %q", n, kind.Type)
		}
	}
}

func decodeStrict(dec *json.Decoder, v any) error {
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

// String summarizes the log's size.
func (l *VLog) String() string {
	entries, shapes := l.Len()
	return fmt.Sprintf("gamedebug.VLog entries=%d shapes=%d", entries, shapes)
}

// DrawVLogShapes draws recorded VLogShape wireframes into d under its active transform, using col when a shape does not specify its own Color.
func (s *ShapeOverlay) DrawVLogShapes(d *core.Drawing, shapes []VLogShape, col core.Color) {
	if d == nil || len(shapes) == 0 {
		return
	}
	lw := s.strokeWidth(d)
	for _, sh := range shapes {
		c := col
		if sh.Color != 0 {
			c = core.RGB(sh.Color)
		}
		drawVLogShape(d, sh, c, lw)
	}
}

func drawVLogShape(d *core.Drawing, sh VLogShape, col core.Color, lw float32) {
	switch sh.Kind {
	case VLogShapeLine:
		if len(sh.Points) < 2 {
			return
		}
		d.Save().SetStrokeColor(col).SetLineWidth(lw).
			BeginPath().MoveTo(sh.Points[0][0], sh.Points[0][1]).
			LineTo(sh.Points[1][0], sh.Points[1][1]).Stroke().Restore()
	case VLogShapeArrow:
		if len(sh.Points) < 2 {
			return
		}
		ax, ay := sh.Points[0][0], sh.Points[0][1]
		bx, by := sh.Points[1][0], sh.Points[1][1]
		dx, dy := bx-ax, by-ay
		dist := float32(math.Hypot(float64(dx), float64(dy)))
		d.Save().SetStrokeColor(col).SetLineWidth(lw).
			BeginPath().MoveTo(ax, ay).LineTo(bx, by)
		if dist > 1e-4 {
			head := min(dist*0.28, max(lw*5, 6))
			ux, uy := dx/dist, dy/dist
			px, py := -uy, ux
			d.MoveTo(bx-ux*head+px*head*0.5, by-uy*head+py*head*0.5).
				LineTo(bx, by).
				LineTo(bx-ux*head-px*head*0.5, by-uy*head-py*head*0.5)
		}
		d.Stroke().Restore()
	case VLogShapeCircle:
		if len(sh.Points) == 0 {
			return
		}
		r := sh.Radius
		if r <= 0 && len(sh.Points) >= 2 {
			r = float32(math.Hypot(float64(sh.Points[1][0]-sh.Points[0][0]), float64(sh.Points[1][1]-sh.Points[0][1])))
		}
		if r <= 0 {
			r = max(lw*4, 4)
		}
		d.Save().SetStrokeColor(col).SetLineWidth(lw).
			BeginPath().Arc(sh.Points[0][0], sh.Points[0][1], r, 0, 2*math.Pi, false).Stroke().Restore()
	case VLogShapeBox:
		if len(sh.Points) < 2 {
			return
		}
		minX := min(sh.Points[0][0], sh.Points[1][0])
		minY := min(sh.Points[0][1], sh.Points[1][1])
		w := max(sh.Points[0][0], sh.Points[1][0]) - minX
		h := max(sh.Points[0][1], sh.Points[1][1]) - minY
		if w <= 0 || h <= 0 {
			return
		}
		d.Save().SetStrokeColor(col).SetLineWidth(lw).
			StrokeRect(minX, minY, w, h).Restore()
	case VLogShapePath:
		if len(sh.Points) == 0 {
			return
		}
		d.Save().SetStrokeColor(col).SetLineWidth(lw).BeginPath()
		d.MoveTo(sh.Points[0][0], sh.Points[0][1])
		for _, pt := range sh.Points[1:] {
			d.LineTo(pt[0], pt[1])
		}
		d.Stroke()
		dotR := max(lw*2, 2)
		d.SetFillColor(col)
		for _, pt := range sh.Points {
			d.BeginPath().Arc(pt[0], pt[1], dotR, 0, 2*math.Pi, false).Fill()
		}
		d.Restore()
	case VLogShapeText:
		if len(sh.Points) == 0 || sh.Text == "" {
			return
		}
		x, y := sh.Points[0][0], sh.Points[0][1]
		d.Save().SetFillColor(col).
			FillText(sh.Text, x, y, core.Font{Family: core.FontMonospace, Size: core.Points(max(lw*10, 10))}).
			Restore()
	default:
		if len(sh.Points) == 0 {
			return
		}
		r := max(lw*3, 3)
		d.Save().SetStrokeColor(col).SetLineWidth(lw)
		for _, pt := range sh.Points {
			d.BeginPath().MoveTo(pt[0]-r, pt[1]).LineTo(pt[0]+r, pt[1]).
				MoveTo(pt[0], pt[1]-r).LineTo(pt[0], pt[1]+r).Stroke()
		}
		d.Restore()
	}
}
