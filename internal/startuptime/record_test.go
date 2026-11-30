//go:build !release

package startuptime

import (
	"testing"
	"time"
)

func TestRecorderKeepsFirstCompletedMilestones(t *testing.T) {
	now := time.Unix(120, 0)
	r := newRecorder(func() time.Time { return now })
	if got := r.snapshot(); got != (Snapshot{}) {
		t.Fatalf("initial snapshot = %+v", got)
	}
	r.mark(&r.firstDraw)
	now = now.Add(10 * time.Millisecond)
	r.mark(&r.firstUpdate)
	now = now.Add(5 * time.Millisecond)
	r.mark(&r.playable)
	r.mark(&r.firstDraw)
	r.mark(&r.firstUpdate)
	now = now.Add(time.Second)
	r.mark(&r.playable)

	want := Snapshot{
		FirstDraw:   Mark{Recorded: true},
		FirstUpdate: Mark{Elapsed: 10 * time.Millisecond, Recorded: true},
		Playable:    Mark{Elapsed: 15 * time.Millisecond, Recorded: true},
	}
	if got := r.snapshot(); got != want {
		t.Fatalf("snapshot = %+v, want %+v", got, want)
	}
}
