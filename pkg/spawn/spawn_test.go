package spawn

import (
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
