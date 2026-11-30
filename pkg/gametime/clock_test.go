package gametime_test

import (
	"github.com/nsgo-dev/game/pkg/gametime"
	"testing"
	"time"
)

func TestClockStepAndSkip(t *testing.T) {
	c := gametime.Clock{DayLength: 24 * time.Second, DaysPerSeason: 2, Day: 1}
	c.Step(time.Second)
	if n := c.Now(); n.Hour != 1 {
		t.Fatal(n)
	}
	c.SkipTo(23)
	c.Step(2 * time.Second)
	if c.Season != 0 || c.Day != 2 {
		t.Fatalf("clock=%+v", c)
	}
}

func TestClockRejectsInvalidSleepHour(t *testing.T) {
	c := gametime.Clock{DayLength: 24 * time.Second, Day: 1, Minute: 120}
	c.SkipTo(-1)
	c.SkipTo(24)
	if got := c.Now(); got.Day != 1 || got.Hour != 2 || got.Minute != 0 {
		t.Fatalf("clock changed for invalid sleep hour: %+v", got)
	}
}

func TestClockFrameStepsAccumulate(t *testing.T) {
	// One in-game minute per real second: a 60 Hz frame is a sixtieth of a minute.
	frame := time.Second / 60
	frames := gametime.Clock{DayLength: 24 * time.Minute, Day: 1}
	for range 60 * 90 {
		frames.Step(frame)
	}
	once := gametime.Clock{DayLength: 24 * time.Minute, Day: 1}
	once.Step(60 * 90 * frame)
	if frames != once {
		t.Fatalf("frame steps = %+v, one step = %+v", frames, once)
	}
	if got := frames.Now(); got.Hour != 1 || got.Minute != 29 {
		t.Fatalf("after 90 s of frames Now = %+v, want 01:29 (the last frame's rounding is still in Partial)", got)
	}
}

func TestClockLongStepRollsDaysAndSeasons(t *testing.T) {
	c := gametime.Clock{DayLength: time.Minute, DaysPerSeason: 3, Day: 1}
	c.Step(7*time.Minute + 30*time.Second)
	if c.Season != 2 || c.Day != 2 || c.Minute != 720 || c.Partial != 0 {
		t.Fatalf("clock = %+v, want season 2 day 2 minute 720", c)
	}
}
