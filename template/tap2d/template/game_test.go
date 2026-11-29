package main

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

func TestTapScoresAndRetryStartsFreshRun(t *testing.T) {
	app := nsgotest.Start(t, Root)
	app.Find("text:Score: 0")
	app.Press("game-canvas")
	app.Find("text:Score: 1")
	app.Press("game-canvas")
	app.Find("text:Score: 2")
	app.Press("role:button Retry")
	app.Find("text:Score: 0")
}

func TestTapAfterGameOverStartsTheNextRun(t *testing.T) {
	app := nsgotest.Start(t, Root)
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
	app := nsgotest.Start(t, Root)
	ops := app.Find("game-canvas").Ops
	for _, op := range ops {
		if op.Kind == core.DrawRect {
			return
		}
	}
	t.Fatal("expected canvas rectangles")
}
