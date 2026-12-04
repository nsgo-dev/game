package gameserver

import "time"

// SetAutosaveClock overrides the clock a uses to decide when dirty keys are due, so tests can advance time explicitly instead of racing the wall clock.
func SetAutosaveClock(a *Autosave, now func() time.Time) {
	a.now = now
}

// AutosaveFlushWaiters reports how many Flush calls are waiting on queued or in-flight writes, which a Flush only does once it has snapshotted and queued its keys.
func AutosaveFlushWaiters(a *Autosave) int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.waiters)
}

// HandoffUpgrading reports whether an Upgrade of h is in progress.
func HandoffUpgrading(h *Handoff) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.upgrading
}
