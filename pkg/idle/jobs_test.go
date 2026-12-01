package idle

import (
	"bytes"
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"time"

	"go.yaml.in/yaml/v3"
)

func TestJobsTableFinishOrderWhileAway(t *testing.T) {
	t0 := time.Date(2026, 3, 14, 10, 0, 0, 0, time.UTC)

	type startSpec struct {
		id     string
		offset time.Duration
		dur    time.Duration
	}
	tests := []struct {
		name          string
		starts        []startSpec
		collectAt     time.Time
		wantCollected []string
		wantRemaining []string
	}{
		{
			name: "jobs finish in completion order regardless of start order",
			starts: []startSpec{
				{id: "castle", offset: 0, dur: 2 * time.Hour},
				{id: "wheat", offset: 5 * time.Minute, dur: 20 * time.Minute}, // 10:25
				{id: "sword", offset: 10 * time.Minute, dur: 5 * time.Minute}, // 10:15
				{id: "potion", offset: 0, dur: 45 * time.Minute},              // 10:45
			},
			collectAt:     t0.Add(time.Hour),
			wantCollected: []string{"sword", "wheat", "potion"},
			wantRemaining: []string{"castle"},
		},
		{
			name: "ties break by start time then id",
			starts: []startSpec{
				{id: "beta", offset: 0, dur: 30 * time.Minute},
				{id: "alpha", offset: 0, dur: 30 * time.Minute},
				{id: "later-start", offset: 10 * time.Minute, dur: 20 * time.Minute},
			},
			collectAt:     t0.Add(30 * time.Minute),
			wantCollected: []string{"alpha", "beta", "later-start"},
			wantRemaining: nil,
		},
		{
			name: "exact finish boundary is collected",
			starts: []startSpec{
				{id: "exact", offset: 0, dur: 15 * time.Minute},
				{id: "one-ns-late", offset: 0, dur: 15*time.Minute + time.Nanosecond},
			},
			collectAt:     t0.Add(15 * time.Minute),
			wantCollected: []string{"exact"},
			wantRemaining: []string{"one-ns-late"},
		},
		{
			name: "zero duration finishes immediately",
			starts: []startSpec{
				{id: "instant", offset: 0, dur: 0},
			},
			collectAt:     t0,
			wantCollected: []string{"instant"},
			wantRemaining: nil,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var jobs Jobs
			for _, s := range tc.starts {
				if err := jobs.Start(s.id, s.dur, t0.Add(s.offset)); err != nil {
					t.Fatalf("Start(%q): %v", s.id, err)
				}
			}
			done := jobs.Collect(tc.collectAt)
			var gotDone []string
			for _, j := range done {
				gotDone = append(gotDone, j.ID)
			}
			if !slices.Equal(gotDone, tc.wantCollected) {
				t.Fatalf("Collect = %v, want %v", gotDone, tc.wantCollected)
			}
			// Second Collect at the same time returns nothing.
			if again := jobs.Collect(tc.collectAt); len(again) != 0 {
				t.Fatalf("second Collect = %v, want empty", again)
			}
			var gotRem []string
			for _, j := range jobs.List() {
				gotRem = append(gotRem, j.ID)
			}
			if !slices.Equal(gotRem, tc.wantRemaining) {
				t.Fatalf("remaining List = %v, want %v", gotRem, tc.wantRemaining)
			}
		})
	}
}

func TestJobsRemainingSpeedUpAndCancel(t *testing.T) {
	t0 := time.Date(2026, 3, 14, 10, 0, 0, 0, time.UTC)
	var jobs Jobs

	if err := jobs.Start("kiln", time.Hour, t0); err != nil {
		t.Fatalf("Start kiln: %v", err)
	}
	if err := jobs.Start("crop", 10*time.Minute, t0.Add(5*time.Minute)); err != nil {
		t.Fatalf("Start crop: %v", err)
	}
	if err := jobs.Start("temp", 30*time.Minute, t0.Add(5*time.Minute)); err != nil {
		t.Fatalf("Start temp: %v", err)
	}

	// Cancel removes a job before collection.
	if !jobs.Cancel("temp") || jobs.Cancel("temp") {
		t.Fatal("Cancel did not remove job once")
	}
	if _, ok := jobs.Get("temp"); ok {
		t.Fatal("cancelled job still present")
	}

	// Check remaining at 10:20 (crop already finished at 10:15, kiln has 40m left).
	t20 := t0.Add(20 * time.Minute)
	if got := jobs.Remaining("kiln", t20); got != 40*time.Minute {
		t.Fatalf("Remaining(kiln) = %v, want 40m", got)
	}
	if got := jobs.Remaining("crop", t20); got != 0 {
		t.Fatalf("Remaining(crop) = %v, want 0", got)
	}
	if got := jobs.Remaining("missing", t20); got != 0 {
		t.Fatalf("Remaining(missing) = %v, want 0", got)
	}

	// SpeedUp on an already-finished job returns false.
	if jobs.SpeedUp("crop", 5*time.Minute) {
		t.Fatal("SpeedUp succeeded on already-finished job")
	}

	// Partial speedup reduces remaining time.
	if !jobs.SpeedUp("kiln", 15*time.Minute) {
		t.Fatal("SpeedUp(kiln, 15m) failed")
	}
	if got := jobs.Remaining("kiln", t20); got != 25*time.Minute {
		t.Fatalf("Remaining after 15m speedup = %v, want 25m", got)
	}

	// Oversized speedup finishes kiln at Seen (10:20), keeping crop (10:15) first.
	if !jobs.SpeedUp("kiln", 5*time.Hour) {
		t.Fatal("SpeedUp(kiln, 5h) failed")
	}
	if got := jobs.Remaining("kiln", t20); got != 0 {
		t.Fatalf("Remaining after instant speedup = %v, want 0", got)
	}
	done := jobs.Collect(t20)
	if len(done) != 2 || done[0].ID != "crop" || done[1].ID != "kiln" {
		t.Fatalf("Collect after speedup = %+v, want [crop, kiln]", done)
	}
}

func TestJobsClockRewindAndSetBackForwardAbuse(t *testing.T) {
	t0 := time.Date(2026, 3, 14, 10, 0, 0, 0, time.UTC)
	var jobs Jobs

	if err := jobs.Start("tower", time.Hour, t0); err != nil {
		t.Fatalf("Start tower: %v", err)
	}
	// Advance high-water mark to 10:20.
	if got := jobs.Remaining("tower", t0.Add(20*time.Minute)); got != 40*time.Minute {
		t.Fatalf("Remaining at 10:20 = %v, want 40m", got)
	}

	// Rewind clock to 09:00: progress is neither credited nor taken away.
	rewound := t0.Add(-time.Hour)
	if got := jobs.Remaining("tower", rewound); got != 40*time.Minute {
		t.Fatalf("Remaining on rewind = %v, want 40m", got)
	}
	if done := jobs.Collect(rewound); len(done) != 0 {
		t.Fatalf("Collect on rewind = %v, want empty", done)
	}

	// Starting a new job on a rewound clock anchors it at Seen (10:20), so
	// setting the clock forward again to 10:20 gives 0 free elapsed time.
	if err := jobs.Start("cheat", 30*time.Minute, rewound); err != nil {
		t.Fatalf("Start cheat on rewind: %v", err)
	}
	if got := jobs.Remaining("cheat", t0.Add(20*time.Minute)); got != 30*time.Minute {
		t.Fatalf("Remaining after setting clock forward = %v, want 30m", got)
	}
	if done := jobs.Collect(t0.Add(49 * time.Minute)); len(done) != 0 {
		t.Fatalf("Collect before 10:50 = %v, want empty", done)
	}

	// Once a job finishes at 10:50 (Seen = 10:50), rewinding the clock to 09:00
	// never revokes the finished job.
	if got := jobs.Remaining("cheat", t0.Add(50*time.Minute)); got != 0 {
		t.Fatalf("Remaining at 10:50 = %v, want 0", got)
	}
	done := jobs.Collect(rewound)
	if len(done) != 1 || done[0].ID != "cheat" {
		t.Fatalf("Collect on rewind after finish = %+v, want [cheat]", done)
	}
}

func TestJobsTrustedClockAndStartErrors(t *testing.T) {
	now := time.Date(2026, 3, 14, 10, 0, 0, 0, time.UTC)
	jobs := Jobs{Clock: TimeFunc(func() time.Time { return now })}

	if err := jobs.Start("", time.Minute, time.Time{}); !errors.Is(err, ErrInvalidJob) {
		t.Fatalf("empty id err = %v, want ErrInvalidJob", err)
	}
	if err := jobs.Start("bad", -time.Second, time.Time{}); !errors.Is(err, ErrInvalidJob) {
		t.Fatalf("negative duration err = %v, want ErrInvalidJob", err)
	}
	if err := jobs.Start("forge", 15*time.Minute, time.Time{}); err != nil {
		t.Fatalf("Start via Clock: %v", err)
	}
	if err := jobs.Start("forge", 15*time.Minute, time.Time{}); !errors.Is(err, ErrJobExists) {
		t.Fatalf("duplicate id err = %v, want ErrJobExists", err)
	}

	now = now.Add(5 * time.Minute)
	if got := jobs.Remaining("forge", time.Time{}); got != 10*time.Minute {
		t.Fatalf("Remaining via Clock = %v, want 10m", got)
	}
	now = now.Add(10 * time.Minute)
	// SpeedUp consults Clock and rejects a job that has already finished.
	if jobs.SpeedUp("forge", time.Minute) {
		t.Fatal("SpeedUp succeeded on job already finished according to Clock")
	}
	done := jobs.Collect(time.Time{})
	if len(done) != 1 || done[0].ID != "forge" {
		t.Fatalf("Collect via Clock = %+v, want [forge]", done)
	}

	// Without Clock, zero start time is refused.
	var noClock Jobs
	if err := noClock.Start("x", time.Minute, time.Time{}); !errors.Is(err, ErrInvalidJob) {
		t.Fatalf("zero start time without clock err = %v, want ErrInvalidJob", err)
	}
}

func TestJobsStateRoundTripJSONAndYAML(t *testing.T) {
	t0 := time.Date(2026, 3, 14, 10, 0, 0, 0, time.UTC)
	var jobs Jobs
	if err := jobs.Start("z-tower", 2*time.Hour, t0); err != nil {
		t.Fatal(err)
	}
	if err := jobs.Start("a-crop", 30*time.Minute, t0.Add(10*time.Minute)); err != nil {
		t.Fatal(err)
	}
	_ = jobs.Remaining("a-crop", t0.Add(20*time.Minute))

	state := jobs.State()
	if state.Version != JobsStateVersion {
		t.Fatalf("Version = %d, want %d", state.Version, JobsStateVersion)
	}
	// Jobs are persisted sorted by ID for deterministic output.
	if len(state.Jobs) != 2 || state.Jobs[0].ID != "a-crop" || state.Jobs[1].ID != "z-tower" {
		t.Fatalf("State.Jobs order = %+v, want sorted by ID", state.Jobs)
	}

	// JSON round-trip uses human-readable duration strings.
	j1, err := json.Marshal(state)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	if !bytes.Contains(j1, []byte(`"duration":"30m0s"`)) {
		t.Fatalf("expected human-readable duration in JSON, got %s", j1)
	}
	var fromJSON JobsState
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

	// YAML round-trip.
	y1, err := yaml.Marshal(state)
	if err != nil {
		t.Fatalf("yaml.Marshal: %v", err)
	}
	var fromYAML JobsState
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

	// Restored Jobs preserves Seen high-water mark and completes offline jobs in order.
	var restored Jobs
	if err := restored.Restore(fromYAML); err != nil {
		t.Fatalf("Restore: %v", err)
	}
	if got := restored.Remaining("a-crop", t0.Add(5*time.Minute)); got != 20*time.Minute {
		t.Fatalf("restored Remaining on rewind = %v, want 20m", got)
	}
	done := restored.Collect(t0.Add(3 * time.Hour))
	if len(done) != 2 || done[0].ID != "a-crop" || done[1].ID != "z-tower" {
		t.Fatalf("restored Collect = %+v, want [a-crop, z-tower]", done)
	}
}

func TestJobsStateRejectsInvalidInputs(t *testing.T) {
	badJSON := []struct {
		name string
		data string
	}{
		{"wrong version", `{"version":2}`},
		{"unknown field", `{"version":1,"extra":true}`},
		{"unknown job field", `{"version":1,"jobs":[{"id":"a","start":"2026-03-14T10:00:00Z","duration":"5m","extra":1}]}`},
		{"empty job id", `{"version":1,"jobs":[{"id":"","start":"2026-03-14T10:00:00Z","duration":"5m"}]}`},
		{"negative duration", `{"version":1,"jobs":[{"id":"a","start":"2026-03-14T10:00:00Z","duration":"-5m"}]}`},
		{"bad duration", `{"version":1,"jobs":[{"id":"a","start":"2026-03-14T10:00:00Z","duration":"forever"}]}`},
		{"duplicate id", `{"version":1,"jobs":[{"id":"a","start":"2026-03-14T10:00:00Z","duration":"5m"},{"id":"a","start":"2026-03-14T10:00:00Z","duration":"10m"}]}`},
		{"start after seen", `{"version":1,"seen":"2026-03-14T10:00:00Z","jobs":[{"id":"a","start":"2026-03-14T10:05:00Z","duration":"5m"}]}`},
		{"null", `null`},
	}
	for _, tc := range badJSON {
		t.Run("json/"+tc.name, func(t *testing.T) {
			var s JobsState
			err := json.Unmarshal([]byte(tc.data), &s)
			if !errors.Is(err, ErrInvalidState) {
				t.Fatalf("Unmarshal(%s) err = %v, want ErrInvalidState", tc.data, err)
			}
		})
	}
	t.Run("json/trailing data", func(t *testing.T) {
		var s JobsState
		if err := s.UnmarshalJSON([]byte(`{"version":1}{"version":1}`)); !errors.Is(err, ErrInvalidState) {
			t.Fatalf("UnmarshalJSON trailing data err = %v, want ErrInvalidState", err)
		}
	})

	badYAML := []struct {
		name string
		data string
	}{
		{"wrong version", "version: 2\n"},
		{"unknown field", "version: 1\nextra: true\n"},
		{"unknown job field", "version: 1\njobs:\n  - id: a\n    start: 2026-03-14T10:00:00Z\n    duration: 5m\n    extra: 1\n"},
		{"missing duration", "version: 1\njobs:\n  - id: a\n    start: 2026-03-14T10:00:00Z\n"},
		{"null duration", "version: 1\njobs:\n  - id: a\n    start: 2026-03-14T10:00:00Z\n    duration: null\n"},
		{"duplicate id", "version: 1\njobs:\n  - id: a\n    start: 2026-03-14T10:00:00Z\n    duration: 5m\n  - id: a\n    start: 2026-03-14T10:00:00Z\n    duration: 10m\n"},
	}
	for _, tc := range badYAML {
		t.Run("yaml/"+tc.name, func(t *testing.T) {
			var s JobsState
			err := yaml.Unmarshal([]byte(tc.data), &s)
			if !errors.Is(err, ErrInvalidState) {
				t.Fatalf("yaml.Unmarshal err = %v, want ErrInvalidState", err)
			}
		})
	}
	t.Run("yaml/null fails validation", func(t *testing.T) {
		var s JobsState
		if err := yaml.Unmarshal([]byte("null\n"), &s); err != nil {
			t.Fatalf("yaml.Unmarshal(null) unexpected error: %v", err)
		}
		if err := s.Validate(); !errors.Is(err, ErrInvalidState) {
			t.Fatalf("Validate after yaml null err = %v, want ErrInvalidState", err)
		}
	})

	// Failed Restore leaves Jobs unchanged.
	t0 := time.Date(2026, 3, 14, 10, 0, 0, 0, time.UTC)
	var jobs Jobs
	if err := jobs.Start("keep", time.Hour, t0); err != nil {
		t.Fatal(err)
	}
	if err := jobs.Restore(JobsState{Version: 99}); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("Restore wrong version err = %v, want ErrInvalidState", err)
	}
	if jobs.Len() != 1 {
		t.Fatalf("failed Restore mutated Jobs: Len = %d", jobs.Len())
	}
}

func TestJobsNil(t *testing.T) {
	var j *Jobs
	t0 := time.Date(2026, 3, 14, 10, 0, 0, 0, time.UTC)
	if err := j.Start("a", time.Minute, t0); !errors.Is(err, ErrInvalidJob) {
		t.Fatalf("nil Start err = %v, want ErrInvalidJob", err)
	}
	if _, ok := j.Get("a"); ok || j.Len() != 0 || len(j.List()) != 0 {
		t.Fatal("nil Jobs read methods did not return zero")
	}
	if j.Remaining("a", t0) != 0 || j.SpeedUp("a", time.Minute) || j.Cancel("a") || len(j.Collect(t0)) != 0 {
		t.Fatal("nil Jobs mutation methods did not return zero")
	}
	if s := j.State(); s.Version != JobsStateVersion {
		t.Fatalf("nil State version = %d, want %d", s.Version, JobsStateVersion)
	}
	if err := j.Restore(JobsState{Version: JobsStateVersion}); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("nil Restore err = %v, want ErrInvalidState", err)
	}
}
