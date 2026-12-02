package render3d

import (
	"errors"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/gpu"
)

// PassTime reports the measured GPU execution duration of one labeled render pass.
type PassTime struct {
	Label    string
	Duration time.Duration
	Frame    uint64
}

// Ms returns p.Duration in milliseconds.
func (p PassTime) Ms() float64 {
	return float64(p.Duration) / float64(time.Millisecond)
}

const (
	// maxGPUTimerLabels caps distinct pass labels pooled by a single GPUTimer so
	// dynamic/high-cardinality labels cannot leak unbounded timestamp queries.
	maxGPUTimerLabels = 128
	// maxGPUTimerQueriesPerLabel caps repeated occurrences of one label per frame.
	maxGPUTimerQueriesPerLabel = 64
)

type gpuTimerSlot struct {
	label   string
	queries []*gpu.TimestampQuery
	uses    int
	seen    bool
}

// GPUTimer manages per-pass GPU timestamp queries on a [*gpu.Device] and
// aggregates completed pass durations per label with zero heap allocations per
// frame in steady state.
//
// Pass labels are bound to render passes via [GPUTimer.Pass] inside
// [gpu.RenderPassDesc.TimestampQuery]. When the same label is used more than
// once in a single frame (for example directional, spot, and point shadow
// passes all labeled "shadows"), GPUTimer allocates a reusable query per
// occurrence on warm-up and sums their durations under that label.
//
// Call [GPUTimer.Last] to read the most recently completed GPU frame's pass
// times. On synchronous software devices results are available immediately
// after Submit; on asynchronous hardware GPUs results arrive one or more frames
// later when the device delivers pass timings.
type GPUTimer struct {
	cx                *core.Scope
	dev               *gpu.Device
	supported         bool
	closed            bool
	frame             uint64
	completedFrame    uint64
	collectedForFrame bool

	slots       []gpuTimerSlot
	slotIndex   map[string]int
	activeOrder []int
	prevOrder   []int
	last        []PassTime
	lastTotal   time.Duration
}

// NewGPUTimer creates a GPUTimer scoped to cx on dev. When dev does not support
// GPU timestamp queries (dev.Capabilities().TimestampQueries == false), it
// returns an error wrapping [gpu.ErrUnsupported].
func NewGPUTimer(cx *core.Scope, dev *gpu.Device) (*GPUTimer, error) {
	if dev == nil {
		return nil, gpu.Error{Code: gpu.ErrDeviceLost, Message: "render3d: nil gpu device"}
	}
	probe, err := dev.CreateTimestampQuery(cx, "render3d.gpu_timer")
	if err != nil {
		return nil, err
	}
	_ = probe.Close()
	return &GPUTimer{
		cx:          cx,
		dev:         dev,
		supported:   true,
		slotIndex:   make(map[string]int, 8),
		slots:       make([]gpuTimerSlot, 0, 8),
		activeOrder: make([]int, 0, 8),
		prevOrder:   make([]int, 0, 8),
		last:        make([]PassTime, 0, 8),
	}, nil
}

// Supported reports whether t is active on a device that supports GPU timestamp queries.
func (t *GPUTimer) Supported() bool {
	return t != nil && !t.closed && t.supported && t.dev != nil && t.dev.Capabilities().TimestampQueries
}

// BeginFrame harvests any completed timings from earlier frames and prepares t
// to record a new frame's render passes. Calling BeginFrame is optional when
// callers read [GPUTimer.Last] after each frame's Submit, and recommended for
// asynchronous GPUs so pass occurrence counters reset cleanly every frame.
func (t *GPUTimer) BeginFrame() {
	if t == nil || t.closed {
		return
	}
	t.collect()
	t.rollFrame()
}

func (t *GPUTimer) rollFrame() {
	if len(t.activeOrder) > 0 {
		t.prevOrder = append(t.prevOrder[:0], t.activeOrder...)
	}
	for i := range t.slots {
		t.slots[i].uses = 0
	}
	t.activeOrder = t.activeOrder[:0]
	t.collectedForFrame = false
	t.frame++
}

// Pass returns a [*gpu.TimestampQuery] bound to label for use in
// [gpu.RenderPassDesc.TimestampQuery]. It returns nil when t is nil, closed, or
// unsupported, so callers can pass it unconditionally.
//
// Once every distinct pass label and occurrence count has been seen on warm-up
// frames, Pass performs zero heap allocations.
func (t *GPUTimer) Pass(label string) *gpu.TimestampQuery {
	if t == nil || t.closed || !t.supported || t.dev == nil {
		return nil
	}
	if label == "" {
		label = "pass"
	}
	if t.collectedForFrame {
		t.rollFrame()
	} else if t.frame == 0 {
		t.frame = 1
	}

	idx, ok := t.slotIndex[label]
	if !ok {
		if len(t.slots) >= maxGPUTimerLabels {
			return nil
		}
		q, err := t.dev.CreateTimestampQuery(t.cx, label)
		if err != nil {
			return nil
		}
		idx = len(t.slots)
		t.slotIndex[label] = idx
		t.slots = append(t.slots, gpuTimerSlot{
			label:   label,
			queries: []*gpu.TimestampQuery{q},
			uses:    1,
		})
		t.activeOrder = append(t.activeOrder, idx)
		return q
	}
	slot := &t.slots[idx]
	occ := slot.uses
	if occ >= maxGPUTimerQueriesPerLabel {
		return nil
	}
	if occ >= len(slot.queries) {
		q, err := t.dev.CreateTimestampQuery(t.cx, label)
		if err != nil {
			return nil
		}
		slot.queries = append(slot.queries, q)
	}
	if occ == 0 {
		t.activeOrder = append(t.activeOrder, idx)
	}
	slot.uses++
	return slot.queries[occ]
}

// Last returns the per-pass GPU durations from the most recently completed GPU
// frame in pass order. The returned slice is backed by internal reusable
// storage to avoid per-frame allocations; copy it if you retain it across frames.
func (t *GPUTimer) Last() []PassTime {
	if t == nil || t.closed {
		return nil
	}
	t.collect()
	return t.last
}

// TotalDuration returns the sum of all pass durations from the most recently
// completed GPU frame.
func (t *GPUTimer) TotalDuration() time.Duration {
	if t == nil || t.closed {
		return 0
	}
	t.collect()
	return t.lastTotal
}

// TotalMs returns [GPUTimer.TotalDuration] in milliseconds.
func (t *GPUTimer) TotalMs() float64 {
	return float64(t.TotalDuration()) / float64(time.Millisecond)
}

// Reset clears accumulated pass timings and frame counters while retaining
// allocated timestamp queries for reuse.
func (t *GPUTimer) Reset() {
	if t == nil {
		return
	}
	for i := range t.slots {
		t.slots[i].uses = 0
		t.slots[i].seen = false
		for _, q := range t.slots[i].queries {
			if q != nil {
				q.Reset()
			}
		}
	}
	t.activeOrder = t.activeOrder[:0]
	t.prevOrder = t.prevOrder[:0]
	t.last = t.last[:0]
	t.lastTotal = 0
	t.frame = 0
	t.completedFrame = 0
	t.collectedForFrame = false
}

// Close releases all timestamp queries created by t. Safe to call on nil or more than once.
func (t *GPUTimer) Close() error {
	if t == nil || t.closed {
		return nil
	}
	t.closed = true
	var err error
	for i := range t.slots {
		for _, q := range t.slots[i].queries {
			if q != nil {
				err = errors.Join(err, q.Close())
			}
		}
		t.slots[i].queries = nil
	}
	t.last = nil
	t.lastTotal = 0
	return err
}

func (t *GPUTimer) collect() {
	if len(t.slots) == 0 {
		return
	}
	primary := t.activeOrder
	if len(primary) == 0 {
		primary = t.prevOrder
	}
	if len(primary) == 0 {
		return
	}

	hasData := false
	for _, idx := range primary {
		for _, q := range t.slots[idx].queries {
			if q != nil && q.LastDuration() > 0 {
				hasData = true
				break
			}
		}
		if hasData {
			break
		}
	}
	if !hasData && len(t.prevOrder) > 0 {
		for _, idx := range t.prevOrder {
			for _, q := range t.slots[idx].queries {
				if q != nil && q.LastDuration() > 0 {
					hasData = true
					break
				}
			}
			if hasData {
				break
			}
		}
	}
	if !hasData {
		// Fallback for frames where every pass completed in 0 ns (for example on a
		// coarse software timer). Checking Timings() on an empty query allocates 0 bytes.
		for _, idx := range primary {
			s := &t.slots[idx]
			if len(s.queries) > 0 && s.queries[0] != nil && len(s.queries[0].Timings()) > 0 {
				hasData = true
				break
			}
		}
	}
	if !hasData {
		return
	}

	for i := range t.slots {
		t.slots[i].seen = false
	}

	t.completedFrame++
	t.last = t.last[:0]
	var total time.Duration

	harvestSlot := func(idx int, requirePositive bool) {
		slot := &t.slots[idx]
		if slot.seen {
			return
		}
		slot.seen = true
		var dur time.Duration
		for _, q := range slot.queries {
			if q == nil {
				continue
			}
			if d := q.LastDuration(); d > 0 {
				dur += d
			}
			q.Reset()
		}
		if requirePositive && dur == 0 {
			return
		}
		total += dur
		t.last = append(t.last, PassTime{
			Label:    slot.label,
			Duration: dur,
			Frame:    t.completedFrame,
		})
	}

	for _, idx := range primary {
		harvestSlot(idx, false)
	}
	for _, idx := range t.prevOrder {
		harvestSlot(idx, true)
	}
	// Reset any remaining inactive slot queries so they never accumulate unboundedly.
	for i := range t.slots {
		if t.slots[i].seen {
			continue
		}
		for _, q := range t.slots[i].queries {
			if q != nil {
				q.Reset()
			}
		}
	}

	t.lastTotal = total
	t.collectedForFrame = true
}

type timedPassRecorder struct {
	rec   RenderPassRecorder
	timer *GPUTimer
	label string
}

func (r *timedPassRecorder) BeginRenderPass(desc gpu.RenderPassDesc) *gpu.RenderPass {
	if r.timer != nil && desc.TimestampQuery == nil {
		desc.TimestampQuery = r.timer.Pass(r.label)
		if desc.TimingLabel == "" {
			desc.TimingLabel = r.label
		}
	}
	return r.rec.BeginRenderPass(desc)
}

func (r *timedPassRecorder) PushDebugGroup(label string) {
	pushDebugGroup(r.rec, label)
}

func (r *timedPassRecorder) PopDebugGroup() {
	popDebugGroup(r.rec)
}

func (r *timedPassRecorder) InsertDebugMarker(label string) {
	insertDebugMarker(r.rec, label)
}
