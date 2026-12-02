//go:build !release

package gamedebug_test

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/game/pkg/tooling/gamedebug"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

type testDrawerCategory struct {
	name      string
	fields    map[string][]gamedebug.Field
	drawnFor  []string
	drawnOps  int
}

func (c *testDrawerCategory) Name() string { return c.name }

func (c *testDrawerCategory) Snapshot(entity string) []gamedebug.Field {
	return c.fields[entity]
}

func (c *testDrawerCategory) Draw(entity string, d *core.Drawing) {
	c.drawnFor = append(c.drawnFor, entity)
	d.SetStrokeColor(core.RGB(0x22C55E)).StrokeRect(1, 2, 10, 12)
	c.drawnOps = len(d.Ops)
}

func threeFingerTouch(phase core.TouchPhase, at time.Duration, dx core.Points, changed bool) core.TouchEvent {
	return core.TouchEvent{
		Phase: phase,
		Time:  at,
		Touches: []core.Touch{
			{ID: 1, Position: core.Point{X: 40 + dx, Y: 40}, Changed: changed},
			{ID: 2, Position: core.Point{X: 80 + dx, Y: 40}, Changed: changed},
			{ID: 3, Position: core.Point{X: 120 + dx, Y: 40}, Changed: changed},
		},
	}
}

func TestOverlayThreeFingerTapTogglesVisibility(t *testing.T) {
	dbg := gamedebug.New(gamedebug.Options{})
	if dbg.Visible() {
		t.Fatal("overlay started visible, want hidden")
	}

	// Clean three-finger tap opens overlay.
	if dbg.HandleTouch(threeFingerTouch(core.TouchStart, 100*time.Millisecond, 0, true)) {
		t.Fatal("TouchStart toggled prematurely")
	}
	if !dbg.HandleTouch(threeFingerTouch(core.TouchEnd, 220*time.Millisecond, 2, true)) {
		t.Fatal("clean three-finger tap did not trigger toggle")
	}
	if !dbg.Visible() {
		t.Fatal("overlay did not open after three-finger tap")
	}

	// Dragging beyond move threshold does NOT toggle.
	dbg.HandleTouch(threeFingerTouch(core.TouchStart, 400*time.Millisecond, 0, true))
	dbg.HandleTouch(threeFingerTouch(core.TouchMove, 450*time.Millisecond, 40, true))
	if dbg.HandleTouch(threeFingerTouch(core.TouchEnd, 500*time.Millisecond, 40, true)) {
		t.Fatal("dragged three-finger gesture toggled overlay")
	}
	if !dbg.Visible() {
		t.Fatal("overlay closed on dragged gesture")
	}

	// Two-finger tap does NOT toggle.
	dbg.HandleTouch(core.TouchEvent{
		Phase: core.TouchStart,
		Time:  600 * time.Millisecond,
		Touches: []core.Touch{
			{ID: 1, Position: core.Point{X: 10, Y: 10}, Changed: true},
			{ID: 2, Position: core.Point{X: 30, Y: 10}, Changed: true},
		},
	})
	if dbg.HandleTouch(core.TouchEvent{
		Phase: core.TouchEnd,
		Time:  680 * time.Millisecond,
		Touches: []core.Touch{
			{ID: 1, Position: core.Point{X: 10, Y: 10}, Changed: true},
			{ID: 2, Position: core.Point{X: 30, Y: 10}, Changed: true},
		},
	}) {
		t.Fatal("two-finger tap toggled overlay")
	}

	// Slow hold (> 500ms) does NOT toggle.
	dbg.HandleTouch(threeFingerTouch(core.TouchStart, 1000*time.Millisecond, 0, true))
	if dbg.HandleTouch(threeFingerTouch(core.TouchEnd, 1800*time.Millisecond, 0, true)) {
		t.Fatal("long three-finger hold toggled overlay")
	}

	// Second clean three-finger tap closes overlay.
	dbg.HandleTouch(threeFingerTouch(core.TouchStart, 2000*time.Millisecond, 0, true))
	if !dbg.HandleTouch(threeFingerTouch(core.TouchEnd, 2100*time.Millisecond, 0, true)) {
		t.Fatal("second three-finger tap did not close overlay")
	}
	if dbg.Visible() {
		t.Fatal("overlay remained visible after second three-finger tap")
	}
}

func TestOverlayWrapViewAndGameplayDebuggerCategories(t *testing.T) {
	cat := &testDrawerCategory{
		name: "combat",
		fields: map[string][]gamedebug.Field{
			"enemy-1": {{Name: "hp", Value: "42/100"}, {Name: "state", Value: "chase"}},
		},
	}
	vlog := gamedebug.NewVLog(16)
	vlog.Logf(10, "enemy-1", "ai", gamedebug.VLogWarn, "repath attempt %d", 2)
	vlog.Path(10, "enemy-1", [][3]float32{{0, 0, 0}, {10, 15, 0}})

	dbg := gamedebug.New(gamedebug.Options{
		Visible:    true,
		Categories: []gamedebug.Category{cat},
		VLog:       vlog,
	})
	dbg.SetPickedEntity("enemy-1")

	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return dbg.WrapView(cx, core.View{
			TestID: "game-content",
			Style:  core.Style{Width: core.Pt(320), Height: core.Pt(240)},
		})
	}, nsgotest.Size(400, 320))

	if !app.Exists("id:debug-gameplay-debugger") {
		t.Fatal("expected gameplay debugger section in visible overlay")
	}
	if got := app.Find("id:debug-picked-entity").Text; got != "Picked: enemy-1" {
		t.Fatalf("picked entity label = %q, want %q", got, "Picked: enemy-1")
	}
	if !app.Exists("id:debug-category-combat") {
		t.Fatal("expected combat category header")
	}
	if !app.Exists("id:debug-vlog-recent") {
		t.Fatal("expected recent VLog section for picked entity")
	}

	var d core.Drawing
	dbg.DrawCategories(&d)
	if len(cat.drawnFor) != 1 || cat.drawnFor[0] != "enemy-1" || len(d.Ops) == 0 {
		t.Fatalf("DrawCategories drew %v ops=%d, want [enemy-1] ops>0", cat.drawnFor, len(d.Ops))
	}

	var vd core.Drawing
	dbg.DrawVLog(&vd, "enemy-1", 10, core.RGB(0x38BDF8))
	if len(vd.Ops) == 0 {
		t.Fatal("DrawVLog produced no drawing ops")
	}

	if !dbg.UnregisterCategory("combat") || len(dbg.Categories()) != 0 {
		t.Fatalf("UnregisterCategory failed, remaining=%d", len(dbg.Categories()))
	}
}

func TestVLogHelpersAndJSONLRoundTrip(t *testing.T) {
	l := gamedebug.NewVLog(16)
	l.Logf(5, "guard", "ai", gamedebug.VLogInfo, "target=%s dist=%.1f", "player", 12.5)
	l.Logf(6, "guard", "ai", gamedebug.VLogError, "stuck at (%d,%d)", 4, 8)
	l.Line(5, "guard", [3]float32{0, 0, 0}, [3]float32{10, 20, 0})
	l.Arrow(5, "guard", [3]float32{10, 20, 0}, [3]float32{30, 20, 0})
	l.Circle(5, "guard", [3]float32{10, 20, 0}, 25)
	l.Box(5, "guard", [3]float32{0, 0, 0}, [3]float32{16, 16, 0})
	l.Path(6, "guard", [][3]float32{{0, 0, 0}, {5, 5, 0}, {10, 0, 0}})
	l.Text(6, "guard", [3]float32{10, 0, 0}, "blocked")

	if got := l.FilterEntries("guard", "ai", gamedebug.VLogError, 0, 0); len(got) != 1 || got[0].Message != "stuck at (4,8)" {
		t.Fatalf("FilterEntries error = %+v", got)
	}
	if ents := l.Entities(); len(ents) != 1 || ents[0] != "guard" {
		t.Fatalf("Entities = %v, want [guard]", ents)
	}
	if cats := l.Categories(); len(cats) != 1 || cats[0] != "ai" {
		t.Fatalf("Categories = %v, want [ai]", cats)
	}
	minStep, maxStep, ok := l.StepRange()
	if !ok || minStep != 5 || maxStep != 6 {
		t.Fatalf("StepRange = (%d, %d, %v), want (5, 6, true)", minStep, maxStep, ok)
	}

	var buf bytes.Buffer
	if err := l.WriteJSONL(&buf); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), `"kind":"circle"`) || !strings.Contains(buf.String(), `"radius":25`) || !strings.Contains(buf.String(), `"text":"blocked"`) {
		t.Fatalf("unexpected JSONL output:\n%s", buf.String())
	}

	loaded := gamedebug.NewVLog(16)
	if err := loaded.LoadJSONL(bytes.NewReader(buf.Bytes())); err != nil {
		t.Fatal(err)
	}
	var buf2 bytes.Buffer
	if err := loaded.WriteJSONL(&buf2); err != nil {
		t.Fatal(err)
	}
	if buf2.String() != buf.String() {
		t.Fatalf("round-trip mismatch:\n%s\nvs\n%s", buf2.String(), buf.String())
	}

	// Verify ShapeOverlay.DrawVLogShapes draws every shape kind cleanly.
	var d core.Drawing
	so := gamedebug.ShapeOverlay{LineWidth: 1.5}
	so.DrawVLogShapes(&d, loaded.Shapes("guard", 0, 0), core.RGB(0x38BDF8))
	if len(d.Ops) == 0 {
		t.Fatal("DrawVLogShapes produced no ops")
	}

	loaded.Clear()
	if e, s := loaded.Len(); e != 0 || s != 0 {
		t.Fatalf("Len after Clear = %d, %d, want 0, 0", e, s)
	}
}
