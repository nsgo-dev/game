package render3d

import "time"

// PassTime records a labeled render-pass duration.
type PassTime struct {
	Label    string
	Duration time.Duration
	Frame    uint64
}

// GPUTimer keeps a bounded CPU-side pass timing ledger ready for GPU query integration.
type GPUTimer struct {
	frame   uint64
	passes  []PassTime
	started map[string]time.Time
}

// NewGPUTimer returns a timer with no passes recorded.
func NewGPUTimer() *GPUTimer { return &GPUTimer{started: map[string]time.Time{}} }

// Begin starts timing the pass named label.
func (t *GPUTimer) Begin(label string) {
	if t == nil {
		return
	}
	t.started[label] = time.Now()
}

// End stops timing the pass named label and records its duration in the current frame; a label that was not begun is ignored.
func (t *GPUTimer) End(label string) {
	if t == nil {
		return
	}
	if st, ok := t.started[label]; ok {
		t.passes = append(t.passes, PassTime{Label: label, Duration: time.Since(st), Frame: t.frame})
		delete(t.started, label)
	}
}

// NextFrame advances the frame number recorded with later passes.
func (t *GPUTimer) NextFrame() {
	if t != nil {
		t.frame++
	}
}

// Last returns a copy of the recorded pass times, in the order they ended.
func (t *GPUTimer) Last() []PassTime {
	if t == nil {
		return nil
	}
	return append([]PassTime(nil), t.passes...)
}
