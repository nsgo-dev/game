// Package gametime is experimental: its API and documented formats may change in a minor release; see https://nsgo.games/docs/stability/.
//
// Package gametime provides deterministic in-game calendar clocks.
package gametime

import (
	"math/bits"
	"time"
)

// Date is the current in-game calendar date and time.
type Date struct {
	// Day is the one-based day within the current season.
	Day int
	// Hour is the in-game hour.
	Hour int
	// Minute is the in-game minute within the hour.
	Minute int
}

// Clock advances a deterministic in-game calendar without reading the device clock.
type Clock struct {
	// DayLength is the real duration of one in-game day.
	DayLength time.Duration
	// DaysPerSeason is the number of days before Season advances. Zero disables rollover.
	DaysPerSeason int
	// Season is the zero-based current season.
	Season int
	// Day is the one-based current day within the season.
	Day int
	// Minute is the current minute within the day, in [0, 1440).
	Minute int
	// Partial is the progress toward the next in-game minute, as the fraction Partial/DayLength of a minute, in [0, DayLength). Step keeps it so that many short steps add up to the same time as one long step, and a saved and restored clock keeps stepping as one that was never saved.
	Partial time.Duration
}

// Now returns the current in-game date and time.
func (c Clock) Now() Date { return Date{Day: c.Day, Hour: c.Minute / 60, Minute: c.Minute % 60} }

// Step advances the clock by dt. Non-positive durations and clocks without a positive DayLength are ignored. Time shorter than an in-game minute is kept in Partial rather than dropped, so many short steps advance the clock as far as one step of their total length.
func (c *Clock) Step(dt time.Duration) {
	if c == nil || c.DayLength <= 0 || dt <= 0 {
		return
	}
	day := uint64(c.DayLength)
	partial := c.Partial % c.DayLength
	if partial < 0 {
		partial += c.DayLength
	}
	days := uint64(dt) / day
	// rest*1440 + partial < day*1441, so the quotient fits and Div64 cannot panic.
	hi, lo := bits.Mul64(uint64(dt)%day, 1440)
	lo, carry := bits.Add64(lo, uint64(partial), 0)
	minutes, rem := bits.Div64(hi+carry, lo, day)
	c.Day += int(days)
	c.Minute += int(minutes)
	c.Partial = time.Duration(rem)
	c.normalize()
}

// SkipTo advances to the next occurrence of hour, or to that hour today when it has not passed yet.
func (c *Clock) SkipTo(hour int) {
	if c == nil || hour < 0 || hour >= 24 {
		return
	}
	if hour*60 <= c.Minute {
		c.Day++
	}
	c.Minute = hour * 60
	c.Partial = 0
	c.normalize()
}
func (c *Clock) normalize() {
	for c.Minute >= 1440 {
		c.Minute -= 1440
		c.Day++
	}
	if c.DayLength <= 0 {
		c.DayLength = 24 * time.Hour
	}
	if c.DaysPerSeason > 0 {
		for c.Day > c.DaysPerSeason {
			c.Day -= c.DaysPerSeason
			c.Season++
		}
	}
}
