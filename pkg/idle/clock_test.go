package idle

import (
	"testing"
	"time"
)

func TestSyncedClockOffsetAndRewindGuard(t *testing.T) {
	local := time.Date(2026, 3, 14, 10, 0, 0, 0, time.UTC)
	server := local.Add(-5 * time.Minute) // device clock is 5m ahead of server

	var clk SyncedClock
	clk.Local = func() time.Time { return local }
	if clk.Synced() {
		t.Fatal("clock reported synced before Sync")
	}

	clk.Sync(server, local)
	if !clk.Synced() {
		t.Fatal("clock did not report synced after Sync")
	}
	if got := clk.Now(); !got.Equal(server) {
		t.Fatalf("Now after Sync = %v, want %v", got, server)
	}

	// Local clock advances 20 minutes -> trusted clock advances 20 minutes.
	local = local.Add(20 * time.Minute)
	want20 := server.Add(20 * time.Minute)
	if got := clk.Now(); !got.Equal(want20) {
		t.Fatalf("Now +20m = %v, want %v", got, want20)
	}

	// Player rewinds device clock by 2 hours -> trusted clock clamps to Seen.
	local = local.Add(-2 * time.Hour)
	if got := clk.Now(); !got.Equal(want20) {
		t.Fatalf("Now after rewind = %v, want high-water %v", got, want20)
	}

	// Plug SyncedClock into Meter and Jobs.
	meter := Meter{Max: 5, Interval: 10 * time.Minute, ValueNow: 1, Anchor: server, Clock: &clk}
	if got := meter.Value(time.Time{}); got != 3 {
		t.Fatalf("Meter via SyncedClock = %d, want 3", got)
	}

	jobs := Jobs{Clock: &clk}
	if err := jobs.Start("craft", 15*time.Minute, time.Time{}); err != nil {
		t.Fatalf("Jobs.Start via SyncedClock: %v", err)
	}
	// Setting device clock back to the pre-rewind time credits nothing.
	local = local.Add(2 * time.Hour)
	if got := jobs.Remaining("craft", time.Time{}); got != 15*time.Minute {
		t.Fatalf("Jobs.Remaining after set-forward = %v, want 15m", got)
	}
	// 15 real minutes later the job finishes.
	local = local.Add(15 * time.Minute)
	done := jobs.Collect(time.Time{})
	if len(done) != 1 || done[0].ID != "craft" {
		t.Fatalf("Jobs.Collect = %+v, want [craft]", done)
	}
}

func TestTimeFuncNilAndMeterComparable(t *testing.T) {
	var fn TimeFunc
	if got := fn.Now(); !got.IsZero() {
		t.Fatalf("nil TimeFunc.Now() = %v, want zero", got)
	}
	var clk SyncedClock
	a := Meter{Max: 5, Interval: time.Minute, ValueNow: 2, Clock: &clk}
	b := Meter{Max: 5, Interval: time.Minute, ValueNow: 2, Clock: &clk}
	if a != b {
		t.Fatal("identical Meters with SyncedClock compared unequal")
	}
}
