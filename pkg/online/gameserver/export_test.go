package gameserver

import "time"

// SetAutosaveClock overrides the clock a uses to decide when dirty keys are due, so tests can advance time explicitly instead of racing the wall clock.
func SetAutosaveClock(a *Autosave, now func() time.Time) {
	a.now = now
}
