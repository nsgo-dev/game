// Package farming is experimental: its API and documented formats may change in a minor release; see https://nsgo.games/docs/stability/.
//
// Package farming contains deterministic rules shared by farming and life-sim
// games. Calendar and crop records are deliberately independent of devices,
// rendering, and storage so games can drive them from a fixed-step loop.
package farming

import (
	"errors"
	"fmt"
	"time"
)

// Calendar is a repeating season calendar. Day is one-based and Hour is in
// [0, 24). Advancing past the end of a season starts the next season at day 1.
type Calendar struct {
	Seasons []Season
	Day     int
	Season  int
	Hour    float32
}

// Season describes one calendar season and its length in days.
type Season struct {
	ID   string
	Days int
}

// Validate reports whether the calendar's season, day and hour are valid.
func (c Calendar) Validate() error {
	if len(c.Seasons) == 0 {
		return errors.New("farming: calendar needs a season")
	}
	if c.Season < 0 || c.Season >= len(c.Seasons) {
		return fmt.Errorf("farming: season %d is out of range", c.Season)
	}
	if c.Day < 1 || c.Day > c.Seasons[c.Season].Days {
		return fmt.Errorf("farming: day %d is out of range", c.Day)
	}
	if c.Hour < 0 || c.Hour >= 24 {
		return fmt.Errorf("farming: hour %.2f is out of range", c.Hour)
	}
	for i, s := range c.Seasons {
		if s.ID == "" || s.Days < 1 {
			return fmt.Errorf("farming: invalid season %d", i)
		}
	}
	return nil
}

// Advance moves the clock by elapsed wall/game time and returns the number of
// whole days crossed. It never uses time.Now, so replay and tests stay stable.
func (c *Calendar) Advance(elapsed time.Duration) (days int, err error) {
	if c == nil {
		return 0, errors.New("farming: nil calendar")
	}
	if err := c.Validate(); err != nil {
		return 0, err
	}
	if elapsed < 0 {
		return 0, errors.New("farming: negative elapsed time")
	}
	c.Hour += float32(elapsed) / float32(time.Hour)
	for c.Hour >= 24 {
		c.Hour -= 24
		c.Day++
		days++
		if c.Day > c.Seasons[c.Season].Days {
			c.Day = 1
			c.Season = (c.Season + 1) % len(c.Seasons)
		}
	}
	return days, nil
}

// Crop is the persistent state of one planted crop.
type Crop struct {
	Kind  string
	Stage int
	Days  int
}

// CropKind describes growth stages. A crop advances once for each watered
// day, and is ripe at the final stage.
type CropKind struct {
	ID           string
	Stages       int
	DaysPerStage int
}

// Validate reports whether the crop kind has usable IDs and positive growth values.
func (k CropKind) Validate() error {
	if k.ID == "" || k.Stages < 1 || k.DaysPerStage < 1 {
		return errors.New("farming: invalid crop kind")
	}
	return nil
}

// WateredDay records one day's watering. It returns true when the crop became
// ripe on this day.
func (c *Crop) WateredDay(k CropKind) (bool, error) {
	if c == nil {
		return false, errors.New("farming: nil crop")
	}
	if err := k.Validate(); err != nil {
		return false, err
	}
	if c.Kind != k.ID {
		return false, fmt.Errorf("farming: crop kind %q does not match %q", c.Kind, k.ID)
	}
	if c.Stage < 0 || c.Stage >= k.Stages {
		return false, fmt.Errorf("farming: crop stage %d is out of range", c.Stage)
	}
	if c.Days < 0 || c.Days >= k.DaysPerStage {
		return false, fmt.Errorf("farming: crop days %d is out of range", c.Days)
	}
	if c.Stage >= k.Stages-1 {
		return true, nil
	}
	c.Days++
	if c.Days >= k.DaysPerStage {
		c.Days = 0
		c.Stage++
	}
	return c.Stage >= k.Stages-1, nil
}
