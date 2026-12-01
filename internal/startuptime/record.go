//go:build !release

package startuptime

import (
	"log"
	"sync/atomic"
	"time"
)

var process = func() *recorder {
	offset, hasNav := navigationOffset()
	return newRecorder(time.Now, offset, hasNav, log.Printf, markHost)
}()

type groupMark struct {
	name     string
	duration time.Duration
}

type recorder struct {
	clock        func() time.Time
	started      time.Time
	navOffset    time.Duration
	hasNavOrigin bool
	logf         func(string, ...any)
	markFn       func(string)

	firstUpdate atomic.Pointer[time.Time]
	firstDraw   atomic.Pointer[time.Time]
	playable    atomic.Pointer[time.Time]
	firstGroup  atomic.Pointer[groupMark]
	logged      atomic.Bool
}

func newRecorder(clock func() time.Time, navOffset time.Duration, hasNavOrigin bool, logf func(string, ...any), markFn func(string)) *recorder {
	if navOffset < 0 {
		navOffset = 0
	}
	r := &recorder{
		clock:        clock,
		started:      clock(),
		navOffset:    navOffset,
		hasNavOrigin: hasNavOrigin,
		logf:         logf,
		markFn:       markFn,
	}
	if hasNavOrigin && markFn != nil {
		markFn("go-init")
	}
	return r
}

func (r *recorder) mark(dst *atomic.Pointer[time.Time], hostName string) {
	if dst.Load() == nil {
		now := r.clock()
		if dst.CompareAndSwap(nil, &now) {
			if r.markFn != nil && hostName != "" {
				r.markFn(hostName)
			}
			r.maybeLog()
		}
	}
}

func (r *recorder) markFirstGroup(name string, d time.Duration) {
	if r.firstGroup.Load() == nil {
		if d < 0 {
			d = 0
		}
		gm := &groupMark{name: name, duration: d}
		if r.firstGroup.CompareAndSwap(nil, gm) && r.markFn != nil {
			r.markFn("first-group")
		}
	}
}

func (r *recorder) maybeLog() {
	if r.logf == nil {
		return
	}
	if r.firstDraw.Load() == nil || r.playable.Load() == nil {
		return
	}
	if !r.logged.CompareAndSwap(false, true) {
		return
	}
	if summary := r.snapshot().Format(); summary != "" {
		r.logf("game startup: %s", summary)
	}
}

func (r *recorder) elapsed(stamp *time.Time) Mark {
	if stamp == nil {
		return Mark{}
	}
	d := stamp.Sub(r.started)
	if d < 0 {
		d = 0
	}
	if r.hasNavOrigin {
		d += r.navOffset
	}
	return Mark{Elapsed: d, Recorded: true}
}

func (r *recorder) snapshot() Snapshot {
	snap := Snapshot{
		FirstUpdate: r.elapsed(r.firstUpdate.Load()),
		FirstDraw:   r.elapsed(r.firstDraw.Load()),
		Playable:    r.elapsed(r.playable.Load()),
	}
	if r.hasNavOrigin {
		snap.GoInit = Mark{Elapsed: r.navOffset, Recorded: true}
	}
	if gm := r.firstGroup.Load(); gm != nil {
		snap.FirstGroup = Mark{Elapsed: gm.duration, Recorded: true}
		snap.FirstGroupName = gm.name
	}
	return snap
}

// MarkFirstUpdate records the first completed update callback.
func MarkFirstUpdate() { process.mark(&process.firstUpdate, "first-update") }

// MarkFirstDraw records the first completed draw callback.
func MarkFirstDraw() { process.mark(&process.firstDraw, "first-draw") }

// MarkPlayable records when the game first accepts play.
func MarkPlayable() { process.mark(&process.playable, "playable") }

// MarkFirstGroup records the load duration of the first assets.Group that finishes loading.
func MarkFirstGroup(name string, d time.Duration) { process.markFirstGroup(name, d) }

// Current returns the process's recorded startup milestones.
func Current() Snapshot { return process.snapshot() }
