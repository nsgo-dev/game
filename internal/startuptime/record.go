//go:build !release

package startuptime

import (
	"sync/atomic"
	"time"
)

var process = newRecorder(time.Now)

type recorder struct {
	clock       func() time.Time
	started     time.Time
	firstUpdate atomic.Pointer[time.Time]
	firstDraw   atomic.Pointer[time.Time]
	playable    atomic.Pointer[time.Time]
}

func newRecorder(clock func() time.Time) *recorder {
	return &recorder{clock: clock, started: clock()}
}

func (r *recorder) mark(dst *atomic.Pointer[time.Time]) {
	if dst.Load() == nil {
		now := r.clock()
		dst.CompareAndSwap(nil, &now)
	}
}

func (r *recorder) elapsed(stamp *time.Time) Mark {
	if stamp == nil {
		return Mark{}
	}
	return Mark{Elapsed: stamp.Sub(r.started), Recorded: true}
}

func (r *recorder) snapshot() Snapshot {
	return Snapshot{
		FirstUpdate: r.elapsed(r.firstUpdate.Load()),
		FirstDraw:   r.elapsed(r.firstDraw.Load()),
		Playable:    r.elapsed(r.playable.Load()),
	}
}

// MarkFirstUpdate records the first completed update callback.
func MarkFirstUpdate() { process.mark(&process.firstUpdate) }

// MarkFirstDraw records the first completed draw callback.
func MarkFirstDraw() { process.mark(&process.firstDraw) }

// MarkPlayable records when the game first accepts play.
func MarkPlayable() { process.mark(&process.playable) }

// Current returns the process's recorded startup milestones.
func Current() Snapshot { return process.snapshot() }
