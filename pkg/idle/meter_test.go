package idle

import (
	"bytes"
	"encoding/json"
	"errors"
	"math"
	"testing"
	"time"

	"go.yaml.in/yaml/v3"
)

func TestMeterTableRefillAcrossAbsences(t *testing.T) {
	t0 := time.Date(2026, 3, 14, 10, 0, 0, 0, time.UTC)

	tests := []struct {
		name       string
		meter      Meter
		at         time.Time
		wantValue  int
		wantNextIn time.Duration
		wantFullIn time.Duration
	}{
		{
			name:       "no elapsed time",
			meter:      Meter{Max: 5, Interval: 30 * time.Minute, ValueNow: 2, Anchor: t0},
			at:         t0,
			wantValue:  2,
			wantNextIn: 30 * time.Minute,
			wantFullIn: 90 * time.Minute,
		},
		{
			name:       "partial interval keeps value and shortens timers",
			meter:      Meter{Max: 5, Interval: 30 * time.Minute, ValueNow: 2, Anchor: t0},
			at:         t0.Add(17*time.Minute + 26*time.Second),
			wantValue:  2,
			wantNextIn: 12*time.Minute + 34*time.Second,
			wantFullIn: 72*time.Minute + 34*time.Second,
		},
		{
			name:       "exact interval grants one unit",
			meter:      Meter{Max: 5, Interval: 30 * time.Minute, ValueNow: 2, Anchor: t0},
			at:         t0.Add(30 * time.Minute),
			wantValue:  3,
			wantNextIn: 30 * time.Minute,
			wantFullIn: 60 * time.Minute,
		},
		{
			name:       "multiple intervals with remainder across absence",
			meter:      Meter{Max: 5, Interval: 30 * time.Minute, ValueNow: 1, Anchor: t0},
			at:         t0.Add(75 * time.Minute),
			wantValue:  3,
			wantNextIn: 15 * time.Minute,
			wantFullIn: 45 * time.Minute,
		},
		{
			name:       "long absence caps at max",
			meter:      Meter{Max: 5, Interval: 30 * time.Minute, ValueNow: 0, Anchor: t0},
			at:         t0.Add(10 * time.Hour),
			wantValue:  5,
			wantNextIn: 0,
			wantFullIn: 0,
		},
		{
			name:       "over-cap pauses refill and reports zero timers",
			meter:      Meter{Max: 5, Interval: 30 * time.Minute, ValueNow: 8, Anchor: t0},
			at:         t0.Add(5 * time.Hour),
			wantValue:  8,
			wantNextIn: 0,
			wantFullIn: 0,
		},
		{
			name:       "different timezone same instant",
			meter:      Meter{Max: 5, Interval: 30 * time.Minute, ValueNow: 2, Anchor: t0},
			at:         t0.Add(45 * time.Minute).In(time.FixedZone("JST", 9*3600)),
			wantValue:  3,
			wantNextIn: 15 * time.Minute,
			wantFullIn: 45 * time.Minute,
		},
		{
			name:       "rewound before anchor credits nothing",
			meter:      Meter{Max: 5, Interval: 30 * time.Minute, ValueNow: 2, Anchor: t0},
			at:         t0.Add(-time.Hour),
			wantValue:  2,
			wantNextIn: 30 * time.Minute,
			wantFullIn: 90 * time.Minute,
		},
		{
			name:       "rewound before seen preserves partial progress without crediting",
			meter:      Meter{Max: 5, Interval: 30 * time.Minute, ValueNow: 2, Anchor: t0, Seen: t0.Add(20 * time.Minute)},
			at:         t0.Add(5 * time.Minute),
			wantValue:  2,
			wantNextIn: 10 * time.Minute,
			wantFullIn: 70 * time.Minute,
		},
		{
			name:       "non-positive interval disables refill",
			meter:      Meter{Max: 5, Interval: 0, ValueNow: 2, Anchor: t0},
			at:         t0.Add(2 * time.Hour),
			wantValue:  2,
			wantNextIn: 0,
			wantFullIn: 0,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m := tc.meter
			if got := m.Value(tc.at); got != tc.wantValue {
				t.Fatalf("Value = %d, want %d", got, tc.wantValue)
			}
			if got := m.NextIn(tc.at); got != tc.wantNextIn {
				t.Fatalf("NextIn = %v, want %v", got, tc.wantNextIn)
			}
			if got := m.FullIn(tc.at); got != tc.wantFullIn {
				t.Fatalf("FullIn = %v, want %v", got, tc.wantFullIn)
			}
		})
	}
}

func TestMeterRefillsSpendAndOverCap(t *testing.T) {
	t0 := time.Unix(100, 0).UTC()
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

func TestMeterAddCrossingMaxResetsPartialProgress(t *testing.T) {
	t0 := time.Date(2026, 3, 14, 10, 0, 0, 0, time.UTC)
	m := Meter{Max: 5, Interval: 30 * time.Minute, ValueNow: 3, Anchor: t0}

	// 29 minutes into a refill, adding 2 reaches Max (5) and pauses refill at 10:29.
	t1 := t0.Add(29 * time.Minute)
	if got := m.Add(2, t1); got != 5 {
		t.Fatalf("Add(2) = %d, want 5", got)
	}
	if !m.Anchor.Equal(t1) {
		t.Fatalf("Anchor = %v, want %v", m.Anchor, t1)
	}
	// Spending immediately starts a fresh 30m interval, not a 1m leftover.
	if !m.Spend(1, t1) {
		t.Fatal("Spend failed")
	}
	if got := m.NextIn(t1); got != 30*time.Minute {
		t.Fatalf("NextIn = %v, want 30m", got)
	}
	if got := m.Value(t0.Add(30 * time.Minute)); got != 4 {
		t.Fatalf("Value 1m later = %d, want 4", got)
	}
}

func TestMeterAddNonPositiveIgnored(t *testing.T) {
	t0 := time.Date(2026, 3, 14, 10, 0, 0, 0, time.UTC)
	m := Meter{Max: 5, Interval: time.Minute, ValueNow: 2, Anchor: t0}
	if got := m.Add(-3, t0); got != 2 {
		t.Fatalf("Add(-3) = %d, want 2", got)
	}
	if got := m.Add(0, t0.Add(time.Minute)); got != 3 {
		t.Fatalf("Add(0) after 1m = %d, want 3", got)
	}
}

func TestMeterClockRewindDoesNotCredit(t *testing.T) {
	t0 := time.Unix(100, 0).UTC()
	m := Meter{Max: 5, Interval: time.Minute, ValueNow: 1, Anchor: t0}
	if got := m.Value(t0.Add(-time.Hour)); got != 1 {
		t.Fatalf("rewound Value = %d, want 1", got)
	}
	if got := m.Value(t0.Add(30 * time.Second)); got != 1 {
		t.Fatalf("set-forward Value = %d, want 1", got)
	}
}

func TestMeterSpendWhilePartlyRefilledKeepsProgress(t *testing.T) {
	t0 := time.Unix(100, 0).UTC()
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
	t0 := time.Unix(100, 0).UTC()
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
	t0 := time.Unix(100_000, 0).UTC()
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

func TestMeterTrustedClockAndMonotonicDrop(t *testing.T) {
	now := time.Date(2026, 3, 14, 10, 0, 0, 0, time.UTC)
	m := Meter{
		Max:      5,
		Interval: 10 * time.Minute,
		ValueNow: 1,
		Anchor:   now,
		Clock:    TimeFunc(func() time.Time { return now }),
	}
	// Passing zero time uses Clock.
	now = now.Add(25 * time.Minute)
	if got := m.Value(time.Time{}); got != 3 {
		t.Fatalf("Value via Clock = %d, want 3", got)
	}
	if got := m.NextIn(time.Time{}); got != 5*time.Minute {
		t.Fatalf("NextIn via Clock = %v, want 5m", got)
	}
	if !m.Spend(1, time.Time{}) || m.ValueNow != 2 {
		t.Fatalf("Spend via Clock left %d, want 2", m.ValueNow)
	}
	// Explicit non-zero now overrides Clock.
	if got := m.Value(now.Add(5 * time.Minute)); got != 3 {
		t.Fatalf("Value with explicit now = %d, want 3", got)
	}

	// FullIn reads Clock only once so an advancing clock cannot tear value and remainder.
	calls := 0
	t0 := time.Date(2026, 3, 14, 10, 0, 0, 0, time.UTC)
	mClock := Meter{
		Max:      5,
		Interval: 10 * time.Minute,
		ValueNow: 2,
		Anchor:   t0,
		Clock: TimeFunc(func() time.Time {
			calls++
			if calls == 1 {
				return t0.Add(9*time.Minute + 59*time.Second)
			}
			return t0.Add(10*time.Minute + time.Second)
		}),
	}
	if got, want := mClock.FullIn(time.Time{}), 20*time.Minute+time.Second; got != want {
		t.Fatalf("FullIn with advancing Clock = %v, want %v (calls=%d)", got, want, calls)
	}
	if calls != 1 {
		t.Fatalf("FullIn called Clock %d times, want 1", calls)
	}

	// Monotonic readings are dropped when comparing against saved timestamps.
	realNow := time.Now()
	saved := realNow.UTC().Round(0).Add(-2 * time.Minute)
	m2 := Meter{Max: 5, Interval: time.Minute, ValueNow: 1, Anchor: saved}
	if got := m2.Value(realNow); got != 3 {
		t.Fatalf("Value with monotonic reading = %d, want 3", got)
	}
}

func TestMeterRewindConsistencyAfterIntervalShortenAndOverflowGuards(t *testing.T) {
	t0 := time.Date(2026, 3, 14, 10, 0, 0, 0, time.UTC)
	// State saved when Interval was 1h (Anchor 10:00, Seen 10:45), restored after
	// Interval was shortened to 30m, then queried on a rewound clock (10:05).
	m := Meter{Max: 5, Interval: 30 * time.Minute, ValueNow: 2, Anchor: t0, Seen: t0.Add(45 * time.Minute)}
	rewound := t0.Add(5 * time.Minute)
	if got := m.Value(rewound); got != 3 {
		t.Fatalf("Value on rewind with Seen-Anchor >= Interval = %d, want 3", got)
	}
	if got := m.NextIn(rewound); got != 15*time.Minute {
		t.Fatalf("NextIn = %v, want 15m", got)
	}
	if got := m.FullIn(rewound); got != 45*time.Minute {
		t.Fatalf("FullIn = %v, want 45m", got)
	}

	// FullIn saturates at math.MaxInt64 instead of overflowing negative.
	huge := Meter{Max: 1_000_000_000, Interval: 24 * time.Hour, ValueNow: 0, Anchor: t0}
	if got := huge.FullIn(t0); got != math.MaxInt64 {
		t.Fatalf("FullIn overflow = %v, want MaxInt64", got)
	}

	// Add saturates at math.MaxInt instead of wrapping negative.
	maxed := Meter{Max: 5, Interval: time.Minute, ValueNow: math.MaxInt - 1, Anchor: t0}
	if got := maxed.Add(10, t0); got != math.MaxInt {
		t.Fatalf("Add overflow = %d, want MaxInt", got)
	}
}

func TestMeterStateRoundTripJSONAndYAML(t *testing.T) {
	t0 := time.Date(2026, 3, 14, 10, 0, 0, 0, time.UTC)
	m := Meter{Max: 5, Interval: 30 * time.Minute, ValueNow: 2, Anchor: t0}
	// Observe 20m later so Seen > Anchor.
	if got := m.Value(t0.Add(20 * time.Minute)); got != 2 {
		t.Fatalf("Value = %d, want 2", got)
	}

	state := m.State()
	if state.Version != MeterStateVersion {
		t.Fatalf("Version = %d, want %d", state.Version, MeterStateVersion)
	}

	// JSON deterministic round-trip.
	j1, err := json.Marshal(state)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	var fromJSON MeterState
	if err := json.Unmarshal(j1, &fromJSON); err != nil {
		t.Fatalf("json.Unmarshal: %v", err)
	}
	j2, err := json.Marshal(fromJSON)
	if err != nil {
		t.Fatalf("json.Marshal round-trip: %v", err)
	}
	if !bytes.Equal(j1, j2) {
		t.Fatalf("JSON round-trip mismatch:\n%s\nvs\n%s", j1, j2)
	}

	// YAML deterministic round-trip.
	y1, err := yaml.Marshal(state)
	if err != nil {
		t.Fatalf("yaml.Marshal: %v", err)
	}
	var fromYAML MeterState
	if err := yaml.Unmarshal(y1, &fromYAML); err != nil {
		t.Fatalf("yaml.Unmarshal: %v", err)
	}
	y2, err := yaml.Marshal(fromYAML)
	if err != nil {
		t.Fatalf("yaml.Marshal round-trip: %v", err)
	}
	if !bytes.Equal(y1, y2) {
		t.Fatalf("YAML round-trip mismatch:\n%s\nvs\n%s", y1, y2)
	}

	// Restored meter preserves partial refill progress and high-water Seen mark.
	restored := Meter{Max: 5, Interval: 30 * time.Minute}
	if err := restored.Restore(fromJSON); err != nil {
		t.Fatalf("Restore: %v", err)
	}
	// Clock rewound to 10:05 after relaunch still remembers Seen (10:20).
	if got := restored.NextIn(t0.Add(5 * time.Minute)); got != 10*time.Minute {
		t.Fatalf("restored NextIn on rewind = %v, want 10m", got)
	}
	if got := restored.Value(t0.Add(30 * time.Minute)); got != 3 {
		t.Fatalf("restored Value at 10:30 = %d, want 3", got)
	}

	// When Seen == Anchor, Seen is omitted from serialized state.
	full := Meter{Max: 5, Interval: 30 * time.Minute, ValueNow: 5, Anchor: t0}
	full.Value(t0)
	fullJSON, err := json.Marshal(full.State())
	if err != nil {
		t.Fatalf("json.Marshal full: %v", err)
	}
	if bytes.Contains(fullJSON, []byte(`"seen"`)) {
		t.Fatalf("expected seen omitted when equal to anchor, got %s", fullJSON)
	}
}

func TestMeterStateRejectsInvalidInputs(t *testing.T) {
	badJSON := []struct {
		name string
		data string
	}{
		{"wrong version", `{"version":2,"value":1}`},
		{"missing version", `{"value":1}`},
		{"unknown field", `{"version":1,"value":1,"extra":true}`},
		{"negative value", `{"version":1,"value":-1}`},
		{"seen before anchor", `{"version":1,"value":1,"anchor":"2026-03-14T10:10:00Z","seen":"2026-03-14T10:00:00Z"}`},
		{"null", `null`},
	}
	for _, tc := range badJSON {
		t.Run("json/"+tc.name, func(t *testing.T) {
			var s MeterState
			err := json.Unmarshal([]byte(tc.data), &s)
			if !errors.Is(err, ErrInvalidState) {
				t.Fatalf("Unmarshal(%s) err = %v, want ErrInvalidState", tc.data, err)
			}
		})
	}
	t.Run("json/trailing data", func(t *testing.T) {
		var s MeterState
		if err := s.UnmarshalJSON([]byte(`{"version":1,"value":1}{"version":1,"value":2}`)); !errors.Is(err, ErrInvalidState) {
			t.Fatalf("UnmarshalJSON trailing data err = %v, want ErrInvalidState", err)
		}
	})

	badYAML := []struct {
		name string
		data string
	}{
		{"wrong version", "version: 2\nvalue: 1\n"},
		{"unknown field", "version: 1\nvalue: 1\nextra: true\n"},
		{"negative value", "version: 1\nvalue: -2\n"},
		{"seen before anchor", "version: 1\nvalue: 1\nanchor: 2026-03-14T10:10:00Z\nseen: 2026-03-14T10:00:00Z\n"},
	}
	for _, tc := range badYAML {
		t.Run("yaml/"+tc.name, func(t *testing.T) {
			var s MeterState
			err := yaml.Unmarshal([]byte(tc.data), &s)
			if !errors.Is(err, ErrInvalidState) {
				t.Fatalf("yaml.Unmarshal err = %v, want ErrInvalidState", err)
			}
		})
	}
	t.Run("yaml/null fails validation", func(t *testing.T) {
		var s MeterState
		if err := yaml.Unmarshal([]byte("null\n"), &s); err != nil {
			t.Fatalf("yaml.Unmarshal(null) unexpected error: %v", err)
		}
		if err := s.Validate(); !errors.Is(err, ErrInvalidState) {
			t.Fatalf("Validate after yaml null err = %v, want ErrInvalidState", err)
		}
	})

	// Failed Restore leaves meter unchanged.
	t0 := time.Date(2026, 3, 14, 10, 0, 0, 0, time.UTC)
	m := Meter{Max: 5, Interval: time.Minute, ValueNow: 4, Anchor: t0}
	if err := m.Restore(MeterState{Version: 99, Value: 1}); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("Restore wrong version err = %v, want ErrInvalidState", err)
	}
	if m.ValueNow != 4 || !m.Anchor.Equal(t0) {
		t.Fatalf("failed Restore mutated meter: %+v", m)
	}
}

func TestMeterNil(t *testing.T) {
	var m *Meter
	if m.Value(time.Unix(0, 0)) != 0 || m.Spend(1, time.Unix(0, 0)) || m.Add(1, time.Unix(0, 0)) != 0 {
		t.Fatal("nil meter did not report zero")
	}
	if s := m.State(); s.Version != MeterStateVersion {
		t.Fatalf("nil meter State version = %d, want %d", s.Version, MeterStateVersion)
	}
	if err := m.Restore(MeterState{Version: MeterStateVersion}); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("nil meter Restore err = %v, want ErrInvalidState", err)
	}
}
