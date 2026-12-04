//go:build !release

package hotreload

import "time"

// WithClock sets the clock a Watcher reads when it polls, so tests can advance debounce time explicitly instead of racing the wall clock.
func WithClock(now func() time.Time) Option {
	return func(c *config) { c.now = now }
}
