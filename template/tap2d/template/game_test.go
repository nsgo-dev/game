package main

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

func startTapApp(t *testing.T, opts ...nsgotest.Option) *nsgotest.App {
	t.Helper()
	configureTapResources(t)
	app := nsgotest.Start(t, Root, opts...)
	app.WaitFor("game-canvas", 5*time.Second)
	return app
}

func TestLoadingScreenLoadsDifficultyFromResources(t *testing.T) {
	configureTapResources(t)
	app := nsgotest.Start(t, Root)
	app.WaitFor("game-canvas", 5*time.Second)
	if app.Exists("id:loading-screen") {
		t.Fatal("loading screen remained mounted after gameplay group loaded")
	}
	app.Find("text:Score: 0")
	app.Press("game-canvas")
	app.Find("text:Score: 1")
}

func TestTapScoresAndRetryStartsFreshRun(t *testing.T) {
	app := startTapApp(t)
	app.Find("text:Score: 0")
	app.Press("game-canvas")
	app.Find("text:Score: 1")
	app.Press("game-canvas")
	app.Find("text:Score: 2")
	app.Press("role:button Retry")
	app.Find("text:Score: 0")
}

func TestTapAfterGameOverStartsTheNextRun(t *testing.T) {
	app := startTapApp(t)
	app.Press("game-canvas")
	app.Find("text:Score: 1")
	app.Advance(5 * time.Second)
	app.Press("game-canvas")
	app.Find("text:Score: 0")
	app.Press("game-canvas")
	app.Find("text:Score: 1")
}

func TestRunDifficultyRampsAndRetryIsImmediate(t *testing.T) {
	r := newRun(defaultDifficulty())
	for range 5 {
		r.Tap()
	}
	if r.Score != 5 {
		t.Fatalf("score = %d, want 5", r.Score)
	}
	if r.speed() <= r.Difficulty.StartSpeed {
		t.Fatal("speed did not ramp")
	}
	r.GameOver = true
	if r.Tap() {
		t.Fatal("game-over run accepted a tap")
	}
	r.Reset()
	if r.GameOver || r.Score != 0 {
		t.Fatalf("reset = %+v", r)
	}
}

func TestRunAdvancesObstacles(t *testing.T) {
	r := newRun(defaultDifficulty())
	before := r.Obstacles[0].X
	r.Step(time.Second)
	if r.Obstacles[0].X >= before {
		t.Fatalf("obstacle did not move: %v >= %v", r.Obstacles[0].X, before)
	}
}

func TestRunEndsWhenObstacleReachesPlayer(t *testing.T) {
	r := newRun(defaultDifficulty())
	r.Step(3 * time.Second)
	if !r.GameOver {
		t.Fatalf("run remained active after obstacle reached player: %+v", r)
	}
}

func TestCanvasDrawsArena(t *testing.T) {
	app := startTapApp(t)
	ops := app.Find("game-canvas").Ops
	for _, op := range ops {
		if op.Kind == core.DrawRect {
			return
		}
	}
	t.Fatal("expected canvas rectangles")
}

func TestCanvasResolutionScaleFollowsDeviceQuality(t *testing.T) {
	lowApp := nsgotest.Start(t, Root, nsgotest.Environment(core.Environment{
		OS:          core.OSAndroid,
		Idiom:       core.IdiomPhone,
		DeviceModel: "Samsung SM-A045F",
		OSVersion:   core.OSVersion{Major: 33},
	}))
	if got := lowApp.Find("game-canvas").ResolutionScale; got != 0.5 {
		t.Fatalf("low-end Android canvas resolution scale = %v, want 0.5", got)
	}

	highApp := nsgotest.Start(t, Root, nsgotest.Environment(core.Environment{
		OS:          core.OSIOS,
		Idiom:       core.IdiomPhone,
		DeviceModel: "iPhone15,2",
	}))
	if got := highApp.Find("game-canvas").ResolutionScale; got != 1 {
		t.Fatalf("recent iPhone canvas resolution scale = %v, want 1", got)
	}
}
