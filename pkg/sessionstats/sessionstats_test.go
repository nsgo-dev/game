package sessionstats

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	yaml "go.yaml.in/yaml/v3"
)

func TestSummaryPercentilesAndJank(t *testing.T) {
	r := New(time.Millisecond)
	for i := 1; i <= 100; i++ {
		r.Observe(time.Duration(i) * time.Millisecond)
	}
	s := r.Summary()
	if s.Version != 1 || s.Frames != 100 || s.P50 != 50*time.Millisecond || s.P95 != 95*time.Millisecond || s.P99 != 99*time.Millisecond || s.Jank2x != 99 || s.Longest != 100*time.Millisecond {
		t.Fatalf("summary=%+v", s)
	}
}

func TestSummaryEncodingIsStable(t *testing.T) {
	s := Summary{Version: 1, Frames: 3, P50: 2 * time.Millisecond, P95: 3 * time.Millisecond, P99: 3 * time.Millisecond, Longest: 3 * time.Millisecond, Jank2x: 1, HeapPeak: 12, TotalMemory: 34, GCCycles: 5, MaxPause: 6 * time.Millisecond}
	got, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"version":1,"frames":3,"p50":2000000,"p95":3000000,"p99":3000000,"longest":3000000,"jank2x":1,"heapPeak":12,"totalMemory":34,"gcCycles":5,"maxPause":6000000}`
	if string(got) != want {
		t.Fatalf("json=%s, want %s", got, want)
	}
	y, err := yaml.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(y), "version: 1\n") || !strings.Contains(string(y), "frames: 3\n") {
		t.Fatalf("yaml=%s", y)
	}
}

func TestBackgroundFramesAreExcluded(t *testing.T) {
	r := New(time.Millisecond)
	r.SetPaused(true)
	r.Observe(100 * time.Millisecond)
	r.SetPaused(false)
	r.Observe(time.Millisecond)
	if got := r.Summary(); got.Frames != 1 || got.Jank2x != 0 || got.Longest != time.Millisecond {
		t.Fatalf("summary=%+v", got)
	}
}

func TestObserveHasNoAllocations(t *testing.T) {
	r := New(16 * time.Millisecond)
	for i := 0; i < 100; i++ {
		r.Observe(time.Millisecond)
	}
	if allocs := testing.AllocsPerRun(100, func() { r.Observe(time.Millisecond) }); allocs != 0 {
		t.Fatalf("Observe allocated %f times", allocs)
	}
}
