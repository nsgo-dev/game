//go:build !release

package startuptime

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestRecorderKeepsFirstCompletedMilestones(t *testing.T) {
	now := time.Unix(120, 0)
	var logs []string
	var hostMarks []string
	r := newRecorder(
		func() time.Time { return now },
		0,
		false,
		func(format string, args ...any) { logs = append(logs, fmt.Sprintf(format, args...)) },
		func(name string) { hostMarks = append(hostMarks, name) },
	)
	if got := r.snapshot(); got != (Snapshot{}) {
		t.Fatalf("initial snapshot = %+v", got)
	}
	r.mark(&r.firstDraw, "first-draw")
	now = now.Add(10 * time.Millisecond)
	r.mark(&r.firstUpdate, "first-update")
	r.markFirstGroup("title", 7*time.Millisecond)
	r.markFirstGroup("level1", 99*time.Millisecond)
	now = now.Add(5 * time.Millisecond)
	r.mark(&r.playable, "playable")
	r.mark(&r.firstDraw, "first-draw")
	r.mark(&r.firstUpdate, "first-update")
	now = now.Add(time.Second)
	r.mark(&r.playable, "playable")

	want := Snapshot{
		FirstDraw:      Mark{Recorded: true},
		FirstUpdate:    Mark{Elapsed: 10 * time.Millisecond, Recorded: true},
		Playable:       Mark{Elapsed: 15 * time.Millisecond, Recorded: true},
		FirstGroup:     Mark{Elapsed: 7 * time.Millisecond, Recorded: true},
		FirstGroupName: "title",
	}
	if got := r.snapshot(); got != want {
		t.Fatalf("snapshot = %+v, want %+v", got, want)
	}
	wantMarks := []string{"first-draw", "first-update", "first-group", "playable"}
	if !slices.Equal(hostMarks, wantMarks) {
		t.Fatalf("host marks = %v, want %v", hostMarks, wantMarks)
	}
	if len(logs) != 1 {
		t.Fatalf("logged %d times (%v), want exactly 1", len(logs), logs)
	}
	for _, wantSub := range []string{"game startup:", "update 10.00 ms", "draw 0.00 ms", "group(title) 7.00 ms", "playable 15.00 ms"} {
		if !strings.Contains(logs[0], wantSub) {
			t.Fatalf("startup log = %q, missing %q", logs[0], wantSub)
		}
	}
}

func TestRecorderNavigationOriginOrdering(t *testing.T) {
	now := time.Unix(200, 0)
	navOffset := 850 * time.Millisecond
	var logs []string
	var hostMarks []string
	r := newRecorder(
		func() time.Time { return now },
		navOffset,
		true,
		func(format string, args ...any) { logs = append(logs, fmt.Sprintf(format, args...)) },
		func(name string) { hostMarks = append(hostMarks, name) },
	)

	// Immediately after init, GoInit is recorded from navigation start.
	initSnap := r.snapshot()
	if !initSnap.GoInit.Recorded || initSnap.GoInit.Elapsed != navOffset {
		t.Fatalf("initial GoInit = %+v, want %v recorded", initSnap.GoInit, navOffset)
	}
	if !initSnap.HasMarks() {
		t.Fatal("HasMarks() = false after GoInit recorded")
	}

	now = now.Add(20 * time.Millisecond)
	r.mark(&r.firstUpdate, "first-update")
	now = now.Add(15 * time.Millisecond)
	r.mark(&r.firstDraw, "first-draw")
	now = now.Add(40 * time.Millisecond)
	r.markFirstGroup("boot", 30*time.Millisecond)
	r.mark(&r.playable, "playable")

	got := r.snapshot()
	if !(got.GoInit.Elapsed <= got.FirstUpdate.Elapsed &&
		got.FirstUpdate.Elapsed <= got.FirstDraw.Elapsed &&
		got.FirstDraw.Elapsed <= got.Playable.Elapsed) {
		t.Fatalf("milestones out of order: %+v", got)
	}
	if got.FirstUpdate.Elapsed != 870*time.Millisecond ||
		got.FirstDraw.Elapsed != 885*time.Millisecond ||
		got.Playable.Elapsed != 925*time.Millisecond {
		t.Fatalf("unexpected navigation-relative timings: %+v", got)
	}
	wantMarks := []string{"go-init", "first-update", "first-draw", "first-group", "playable"}
	if !slices.Equal(hostMarks, wantMarks) {
		t.Fatalf("host marks = %v, want %v", hostMarks, wantMarks)
	}
	if len(logs) != 1 || !strings.Contains(logs[0], "go-init 850.00 ms") {
		t.Fatalf("startup log = %v, want go-init 850.00 ms", logs)
	}
}

func TestRecorderLogsOnceWhenPlayablePrecedesFirstDraw(t *testing.T) {
	now := time.Unix(300, 0)
	var logs []string
	r := newRecorder(
		func() time.Time { return now },
		0,
		false,
		func(format string, args ...any) { logs = append(logs, fmt.Sprintf(format, args...)) },
		nil,
	)

	now = now.Add(5 * time.Millisecond)
	r.mark(&r.playable, "playable")
	if len(logs) != 0 {
		t.Fatalf("logged before firstDraw: %v", logs)
	}

	now = now.Add(12 * time.Millisecond)
	r.mark(&r.firstDraw, "first-draw")
	if len(logs) != 1 {
		t.Fatalf("logs after firstDraw = %v, want 1", logs)
	}
	if !strings.Contains(logs[0], "draw 17.00 ms") || !strings.Contains(logs[0], "playable 5.00 ms") {
		t.Fatalf("unexpected startup log: %q", logs[0])
	}
}

func TestRecorderClampsNegativeDurations(t *testing.T) {
	now := time.Unix(400, 0)
	r := newRecorder(func() time.Time { return now }, -5*time.Millisecond, true, nil, nil)
	now = now.Add(-10 * time.Millisecond)
	r.mark(&r.firstDraw, "first-draw")
	r.markFirstGroup("g", -3*time.Millisecond)
	got := r.snapshot()
	if got.GoInit.Elapsed != 0 || got.FirstDraw.Elapsed != 0 || got.FirstGroup.Elapsed != 0 {
		t.Fatalf("negative durations were not clamped to 0: %+v", got)
	}
}
