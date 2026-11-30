package gametime_test

import (
	"fmt"
	"time"

	"github.com/nsgo-dev/game/pkg/gametime"
)

func ExampleClock() {
	// One in-game day lasts 24 real minutes, so one real second is one in-game minute.
	c := gametime.Clock{DayLength: 24 * time.Minute, DaysPerSeason: 28, Day: 1, Minute: 6 * 60}
	show := func() {
		now := c.Now()
		fmt.Printf("season %d day %d %02d:%02d\n", c.Season, now.Day, now.Hour, now.Minute)
	}
	show()

	// Ninety real seconds advance the clock by ninety in-game minutes.
	c.Step(90 * time.Second)
	show()

	// Sleeping skips to six o'clock on the next day, because six has already passed today.
	c.SkipTo(6)
	show()

	// Stepping 27 whole days rolls past day 28 into the next season.
	c.Step(27 * c.DayLength)
	show()
	// Output:
	// season 0 day 1 06:00
	// season 0 day 1 07:30
	// season 0 day 2 06:00
	// season 1 day 1 06:00
}
