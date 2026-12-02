package assets

import "time"

// SetClock overrides m's clock used to time group loads in tests.
func SetClock(m *Manager, fn func() time.Time) {
	if m != nil {
		m.now = fn
	}
}
