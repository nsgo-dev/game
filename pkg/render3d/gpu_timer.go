package render3d

import "time"

// PassTime records a labeled render-pass duration.
type PassTime struct {
	Label    string
	Duration time.Duration
	Frame    uint64
}

// GPUTimer keeps a CPU-side ledger of the render passes timed in the current frame, ready for GPU query integration. NextFrame clears the ledger, so it holds one frame's passes and stops growing once its storage covers a frame. The zero value is ready to use.
type GPUTimer struct {
	frame   uint64
	passes  []PassTime
	started map[string]time.Time
}

// NewGPUTimer returns a timer with no passes recorded.
func NewGPUTimer() *GPUTimer { return &GPUTimer{started: map[string]time.Time{}} }

// Begin starts timing the pass named label, restarting it if it is already running.
func (t *GPUTimer) Begin(label string) {
	if t == nil {
		return
	}
	if t.started == nil {
		t.started = map[string]time.Time{}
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

// NextFrame advances the frame number recorded with later passes and clears the passes recorded so far, keeping their storage. Read Last before calling it.
func (t *GPUTimer) NextFrame() {
	if t != nil {
		t.frame++
		t.passes = t.passes[:0]
	}
}

// Last returns a copy of the passes recorded since the last NextFrame, in the order they ended.
func (t *GPUTimer) Last() []PassTime {
	if t == nil {
		return nil
	}
	return append([]PassTime(nil), t.passes...)
}
