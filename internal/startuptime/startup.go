// Package startuptime shares startup milestones between the game loop and development tools.
package startuptime

import "time"

// Mark is the time from Go package initialization to a recorded milestone.
type Mark struct {
	Elapsed  time.Duration
	Recorded bool
}

// Snapshot contains the first occurrence of each startup milestone.
type Snapshot struct {
	FirstUpdate Mark
	FirstDraw   Mark
	Playable    Mark
}
