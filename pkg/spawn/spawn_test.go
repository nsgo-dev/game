package spawn

import (
	"bytes"
	"math"
	"testing"

	"github.com/nsgo-dev/game/pkg/random"
)

func doc() *Document {
	return &Document{Version: 1, MaxLive: 4, Waves: []Wave{{At: 0, Groups: []Group{{Enemy: "bat", Count: 3, Interval: .5, RingRadius: 2}}}}}
}
func TestDirectorDeterministicAndCapped(t *testing.T) {
	a, b := NewDirector(doc(), random.New(4)), NewDirector(doc(), random.New(4))
	x := a.Step(1, Rect{Min: Vec2{-1, -1}, Max: Vec2{1, 1}}, Vec2{})
	y := b.Step(.5, Rect{Min: Vec2{-1, -1}, Max: Vec2{1, 1}}, Vec2{})
	y = append(y, b.Step(.5, Rect{Min: Vec2{-1, -1}, Max: Vec2{1, 1}}, Vec2{})...)
	if len(x) != len(y) {
		t.Fatalf("events %d %d", len(x), len(y))
	}
	if len(x) > 4 {
		t.Fatal("cap exceeded")
	}
}
func TestRoundTrip(t *testing.T) {
	d := doc()
	raw, e := d.Encode()
	if e != nil {
		t.Fatal(e)
	}
	got, e := Parse(raw)
	if e != nil {
		t.Fatal(e)
	}
	again, _ := got.Encode()
	if string(raw) != string(again) {
		t.Fatalf("not canonical\n%s\n%s", raw, again)
	}
}

func TestDirectorSortsWavesByTime(t *testing.T) {
	d := &Document{Version: 1, MaxLive: 2, Waves: []Wave{{At: 2, Groups: []Group{{Enemy: "late", Count: 1}}}, {At: 0, Groups: []Group{{Enemy: "early", Count: 1}}}}}
	got := NewDirector(d, random.New(1)).Step(0.1, Rect{}, Vec2{})
	if len(got) != 1 || got[0].Enemy != "early" {
		t.Fatalf("events = %#v", got)
	}
}

func TestGroupWithoutIntervalSpawnsItsWholeCount(t *testing.T) {
	d := &Document{Version: 1, MaxLive: 10, Waves: []Wave{{At: 0, Groups: []Group{{Enemy: "bat", Count: 4}}}}}
	dir := NewDirector(d, random.New(1))
	if got := dir.Step(0.1, Rect{}, Vec2{}); len(got) != 4 {
		t.Fatalf("interval 0 emitted %d of 4 spawns", len(got))
	}
	if got := dir.Step(5, Rect{}, Vec2{}); len(got) != 0 {
		t.Fatalf("a finished group emitted %d more spawns", len(got))
	}
}

func TestDirectorCapHoldsAcrossSteps(t *testing.T) {
	d := &Document{Version: 1, MaxLive: 2, Waves: []Wave{{At: 0, Groups: []Group{{Enemy: "bat", Count: 5, Interval: 0.1}}}}}
	dir := NewDirector(d, random.New(1))
	total := 0
	for range 10 {
		total += len(dir.Step(0.1, Rect{}, Vec2{}))
	}
	if total != 2 || dir.Live() != 2 {
		t.Fatalf("without deaths the director emitted %d spawns, Live %d, want 2 and 2", total, dir.Live())
	}
	dir.SetLive(0)
	if got := dir.Step(0.1, Rect{}, Vec2{}); len(got) != 2 {
		t.Fatalf("after deaths the held-back spawns emitted %d, want 2", len(got))
	}
}

func TestSpawnWaveIsTheDocumentIndex(t *testing.T) {
	d := &Document{Version: 1, MaxLive: 4, Waves: []Wave{{At: 1, Groups: []Group{{Enemy: "late", Count: 1}}}, {At: 0, Groups: []Group{{Enemy: "early", Count: 1}}}}}
	got := NewDirector(d, random.New(1)).Step(2, Rect{}, Vec2{})
	if len(got) != 2 || got[0].Enemy != "early" || got[0].Wave != 1 || got[1].Enemy != "late" || got[1].Wave != 0 {
		t.Fatalf("spawns = %+v, want early (wave 1) then late (wave 0)", got)
	}
}

func TestRingPositionIsOutsideAnOffCenterView(t *testing.T) {
	view := Rect{Min: Vec2{0, 0}, Max: Vec2{100, 50}}
	target := Vec2{90, 10} // near the view's top-right corner
	s := random.New(3)
	for range 200 {
		if p := RingPosition(s, target, view, 1); view.Contains(p) {
			t.Fatalf("RingPosition returned %+v inside the view %+v", p, view)
		}
	}
}

func TestParseRefusesBadDocuments(t *testing.T) {
	for name, src := range map[string]string{
		"nan at":            "version: 1\nmaxLive: 1\nwaves:\n  - at: .nan\n",
		"infinite interval": "version: 1\nmaxLive: 1\nwaves:\n  - at: 0\n    groups:\n      - {enemy: bat, count: 1, interval: .inf}\n",
		"unknown field":     "version: 1\nmaxLive: 1\nlives: 2\n",
		"trailing document": "version: 1\nmaxLive: 1\n---\nversion: 1\n",
		"wrong version":     "version: 2\nmaxLive: 1\n",
		"no enemy":          "version: 1\nmaxLive: 1\nwaves:\n  - at: 0\n    groups:\n      - {count: 1}\n",
	} {
		if _, err := Parse([]byte(src)); err == nil {
			t.Errorf("%s: Parse accepted\n%s", name, src)
		}
	}
}

func TestStepIgnoresNonFiniteTime(t *testing.T) {
	dir := NewDirector(doc(), random.New(1))
	if got := dir.Step(math.NaN(), Rect{}, Vec2{}); got != nil {
		t.Fatalf("NaN dt emitted %v", got)
	}
	if got := dir.Step(math.Inf(1), Rect{}, Vec2{}); got != nil {
		t.Fatalf("infinite dt emitted %v", got)
	}
	if got := dir.Step(0.1, Rect{}, Vec2{}); len(got) != 1 {
		t.Fatalf("after ignored steps the first spawn = %v", got)
	}
}

// backlogDoc is a group that comes due every second for a very long time, with room for 200 alive.
func backlogDoc(maxPerStep int) *Document {
	return &Document{Version: 1, MaxLive: 200, MaxPerStep: maxPerStep, Waves: []Wave{{Groups: []Group{{Enemy: "a", Count: 1000000, Interval: 1}}}}}
}

var backlogView = Rect{Min: Vec2{-200, -100}, Max: Vec2{200, 100}}

// fillBacklog steps d for 100.5 s with the cap full, so 101 spawns come due (at 0, 1, ... 100 s) and none can be emitted, then opens the room. Stopping half a second past a whole second keeps the next due spawn (at 101 s) clear of floating-point drift in the accumulated time.
func fillBacklog(d *Director) {
	d.SetLive(200)
	for i := 0; i < 6030; i++ {
		d.Step(1.0/60, backlogView, Vec2{})
	}
	d.SetLive(0)
}

func TestMaxPerStepSpreadsABacklogOverSteps(t *testing.T) {
	unlimited := NewDirector(backlogDoc(0), random.New(1))
	fillBacklog(unlimited)
	if n := len(unlimited.Step(1.0/60, backlogView, Vec2{})); n != 101 {
		t.Fatalf("without maxPerStep the backlog arrives at once: got %d spawns, want 101", n)
	}

	limited := NewDirector(backlogDoc(3), random.New(1))
	fillBacklog(limited)
	// One more second: the 101 held-back spawns plus the one due at 101 s, at most 3 per step.
	total := 0
	for i := 0; i < 60; i++ {
		n := len(limited.Step(1.0/60, backlogView, Vec2{}))
		if n > 3 {
			t.Fatalf("step %d emitted %d spawns, more than maxPerStep 3", i, n)
		}
		total += n
	}
	if total != 102 {
		t.Fatalf("maxPerStep must delay spawns, not drop them: %d spawns in the next second, want 102", total)
	}
}

func TestSkipDueDropsTheBacklog(t *testing.T) {
	d := NewDirector(backlogDoc(0), random.New(1))
	fillBacklog(d)
	before := d.State().Random
	d.SkipDue()
	if d.State().Random != before {
		t.Fatal("SkipDue must not draw from the stream")
	}
	if d.Live() != 0 {
		t.Fatalf("SkipDue changed Live to %d", d.Live())
	}
	if n := len(d.Step(1.0/60, backlogView, Vec2{})); n != 0 {
		t.Fatalf("skipped spawns arrived anyway: %d", n)
	}
	got := 0
	for i := 0; i < 60; i++ {
		got += len(d.Step(1.0/60, backlogView, Vec2{}))
	}
	if got != 1 {
		t.Fatalf("spawns that come due after SkipDue must still arrive: got %d in the next second, want 1", got)
	}
}

func TestSkipDueLeavesWavesThatHaveNotStarted(t *testing.T) {
	d := NewDirector(&Document{Version: 1, MaxLive: 10, Waves: []Wave{{At: 5, Groups: []Group{{Enemy: "late", Count: 2}}}}}, random.New(1))
	d.Step(1, backlogView, Vec2{})
	d.SkipDue()
	if n := len(d.Step(5, backlogView, Vec2{})); n != 2 {
		t.Fatalf("a wave that starts after SkipDue must spawn in full: got %d, want 2", n)
	}
}

func TestAppendStepReusesTheBuffer(t *testing.T) {
	d := NewDirector(&Document{Version: 1, MaxLive: 1 << 30, Waves: []Wave{{Groups: []Group{{Enemy: "a", Count: 1 << 30, Interval: 1.0 / 120}}}}}, random.New(1))
	buf := make([]Spawn, 0, 8)
	allocs := testing.AllocsPerRun(200, func() {
		buf = d.AppendStep(buf[:0], 1.0/60, backlogView, Vec2{})
		if len(buf) == 0 {
			t.Fatal("expected spawns every step")
		}
	})
	if allocs != 0 {
		t.Fatalf("AppendStep with a reused buffer allocated %v times per step", allocs)
	}
	if got := d.AppendStep(buf[:0], math.NaN(), backlogView, Vec2{}); len(got) != 0 {
		t.Fatalf("a NaN dt must emit nothing, got %d", len(got))
	}
}

func TestStepAndAppendStepAgree(t *testing.T) {
	a, b := NewDirector(backlogDoc(2), random.New(9)), NewDirector(backlogDoc(2), random.New(9))
	var buf []Spawn
	for i := 0; i < 300; i++ {
		x := a.Step(1.0/60, backlogView, Vec2{X: float64(i)})
		buf = b.AppendStep(buf[:0], 1.0/60, backlogView, Vec2{X: float64(i)})
		if len(x) != len(buf) {
			t.Fatalf("step %d: Step emitted %d, AppendStep %d", i, len(x), len(buf))
		}
		for j := range x {
			if x[j] != buf[j] {
				t.Fatalf("step %d spawn %d differs: %+v vs %+v", i, j, x[j], buf[j])
			}
		}
	}
	if a.State().Elapsed != b.State().Elapsed || a.Live() != b.Live() {
		t.Fatal("Step and AppendStep left different state")
	}
}

func TestMaxPerStepRoundTripsAndIsValidated(t *testing.T) {
	d := backlogDoc(3)
	out, err := d.Encode()
	if err != nil {
		t.Fatal(err)
	}
	back, err := Parse(out)
	if err != nil {
		t.Fatal(err)
	}
	if back.MaxPerStep != 3 {
		t.Fatalf("maxPerStep did not round-trip: %d", back.MaxPerStep)
	}
	zero := backlogDoc(0)
	if out, _ := zero.Encode(); bytes.Contains(out, []byte("maxPerStep")) {
		t.Fatalf("maxPerStep 0 must be omitted so existing files keep their bytes:\n%s", out)
	}
	if _, err := Parse([]byte("version: 1\nmaxLive: 4\nmaxPerStep: -1\nwaves: []\n")); err == nil {
		t.Fatal("a negative maxPerStep must be refused")
	}
}
