//go:build !release

package game_test

import (
	"testing"
	"time"

	"github.com/nsgo-dev/game"
	"github.com/nsgo-dev/game/pkg/tooling/gamedebug"
)

func TestLoopRecordsStartupTimings(t *testing.T) {
	loop := &game.Loop{
		Update: func(time.Duration) {},
		Draw:   func(float64) {},
	}
	app := start(t, loop)
	app.Advance(time.Second / 30)
	timing := gamedebug.StartupTimings()
	if !timing.FirstUpdate.Recorded || !timing.FirstDraw.Recorded {
		t.Fatalf("snapshot after a frame = %+v, want update and draw", timing)
	}
	app.Advance(time.Second / 30)
	if again := gamedebug.StartupTimings(); again != timing {
		t.Fatalf("subsequent frame changed startup timings from %+v to %+v", timing, again)
	}
}
