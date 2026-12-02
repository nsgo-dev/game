package antiaddiction

import "time"

// GuestPolicy configures the unverified guest trial mode (such as the NPPA 1-hour-per-15-days trial with no payments).
type GuestPolicy struct {
	// Duration is the maximum play duration allowed per trial window; 0 disables guest trial play.
	Duration time.Duration
	// Cooldown is how long after a trial window starts before a new trial window may open; 0 means a single lifetime trial per guest account.
	Cooldown time.Duration
}

// DefaultGuestPolicy returns the standard NPPA guest trial limit: 1 hour within any 15-day window (no payments).
func DefaultGuestPolicy() GuestPolicy {
	return GuestPolicy{
		Duration: time.Hour,
		Cooldown: 15 * 24 * time.Hour,
	}
}

// Allowed reports whether an unverified guest whose current trial period opened at firstStarted and who has accumulated elapsed play time may continue playing at now, together with the remaining trial duration.
func (p GuestPolicy) Allowed(firstStarted, now time.Time, elapsed time.Duration) (allowed bool, remaining time.Duration) {
	if p.Duration <= 0 {
		return false, 0
	}
	if firstStarted.IsZero() {
		return true, p.Duration
	}
	if p.Cooldown > 0 && !now.Before(firstStarted.Add(p.Cooldown)) {
		return true, p.Duration
	}
	if elapsed < 0 {
		elapsed = 0
	}
	if elapsed >= p.Duration {
		return false, 0
	}
	return true, p.Duration - elapsed
}

// TrialActive checks a wall-clock guest trial starting at startedAt (such as a guest account's creation timestamp): it allows play until startedAt + Duration (returning the end instant) and refuses once now reaches or passes that instant.
func (p GuestPolicy) TrialActive(startedAt, now time.Time) (allowed bool, until time.Time) {
	if p.Duration <= 0 || startedAt.IsZero() {
		return false, time.Time{}
	}
	end := startedAt.Add(p.Duration)
	if !now.Before(end) {
		return false, end
	}
	return true, end
}
