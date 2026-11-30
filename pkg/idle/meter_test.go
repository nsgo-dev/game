package idle

import (
	"testing"
	"time"
)

func TestMeterRefillsSpendAndOverCap(t *testing.T) {
	t0 := time.Unix(100, 0)
	m := Meter{Max: 5, Interval: time.Minute, ValueNow: 2, Anchor: t0}
	if got := m.Value(t0.Add(3*time.Minute + 20*time.Second)); got != 5 {
		t.Fatalf("Value = %d, want 5", got)
	}
	if got := m.Add(3, t0.Add(3*time.Minute+20*time.Second)); got != 8 {
		t.Fatalf("Add = %d, want 8", got)
	}
	if got := m.Value(t0.Add(20 * time.Minute)); got != 8 {
		t.Fatalf("over-cap Value = %d, want 8", got)
	}
	if !m.Spend(5, t0.Add(20*time.Minute)) || m.ValueNow != 3 {
		t.Fatalf("Spend left value %d, want 3", m.ValueNow)
	}
	if got := m.Value(t0.Add(21 * time.Minute)); got != 4 {
		t.Fatalf("post-spend refill = %d, want 4", got)
	}
}

func TestMeterClockRewindDoesNotCredit(t *testing.T) {
	t0 := time.Unix(100, 0)
	m := Meter{Max: 5, Interval: time.Minute, ValueNow: 1, Anchor: t0}
	if got := m.Value(t0.Add(-time.Hour)); got != 1 {
		t.Fatalf("rewound Value = %d, want 1", got)
	}
	if got := m.Value(t0.Add(30 * time.Second)); got != 1 {
		t.Fatalf("set-forward Value = %d, want 1", got)
	}
}

func TestMeterSpendWhilePartlyRefilledKeepsProgress(t *testing.T) {
	t0 := time.Unix(100, 0)
	m := Meter{Max: 5, Interval: 30 * time.Minute, ValueNow: 3, Anchor: t0}
	now := t0.Add(29 * time.Minute)
	if !m.Spend(1, now) || m.ValueNow != 2 {
		t.Fatalf("Spend left value %d, want 2", m.ValueNow)
	}
	if got := m.NextIn(now); got != time.Minute {
		t.Fatalf("NextIn after spend = %v, want 1m", got)
	}
	if got := m.FullIn(now); got != 61*time.Minute {
		t.Fatalf("FullIn after spend = %v, want 1h1m", got)
	}
	if got := m.Value(t0.Add(30 * time.Minute)); got != 3 {
		t.Fatalf("Value one minute later = %d, want 3", got)
	}
}

func TestMeterSpendFromFullStartsRefillThen(t *testing.T) {
	t0 := time.Unix(100, 0)
	m := Meter{Max: 5, Interval: time.Minute, ValueNow: 5, Anchor: t0}
	spent := t0.Add(time.Hour)
	if !m.Spend(2, spent) {
		t.Fatal("Spend refused")
	}
	if got := m.Value(spent.Add(59 * time.Second)); got != 3 {
		t.Fatalf("Value before one interval = %d, want 3", got)
	}
	if got := m.Value(spent.Add(time.Minute)); got != 4 {
		t.Fatalf("Value after one interval = %d, want 4", got)
	}
}

func TestMeterSetBackSpendAndForwardCreditsNothing(t *testing.T) {
	t0 := time.Unix(100_000, 0)
	m := Meter{Max: 5, Interval: time.Minute, ValueNow: 5, Anchor: t0}
	if got := m.Value(t0.Add(10 * time.Minute)); got != 5 {
		t.Fatalf("Value = %d, want 5", got)
	}
	if !m.Spend(3, t0.Add(-5*time.Hour)) || m.ValueNow != 2 {
		t.Fatalf("Spend on a rewound clock left %d, want 2", m.ValueNow)
	}
	if got := m.Value(t0.Add(10*time.Minute + 30*time.Second)); got != 2 {
		t.Fatalf("Value after setting the clock forward again = %d, want 2", got)
	}
	if got := m.Add(1, t0.Add(-5*time.Hour)); got != 3 {
		t.Fatalf("Add on a rewound clock = %d, want 3", got)
	}
	if got := m.Value(t0.Add(11 * time.Minute)); got != 4 {
		t.Fatalf("Value one interval after the high-water anchor = %d, want 4", got)
	}
}

func TestMeterNil(t *testing.T) {
	var m *Meter
	if m.Value(time.Unix(0, 0)) != 0 || m.Spend(1, time.Unix(0, 0)) || m.Add(1, time.Unix(0, 0)) != 0 {
		t.Fatal("nil meter did not report zero")
	}
}
