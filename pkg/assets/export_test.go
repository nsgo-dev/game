package assets

import "time"

// SetClock overrides m's clock used to time group loads in tests.
func SetClock(m *Manager, fn func() time.Time) {
	if m != nil {
		m.now = fn
	}
}

// RemoteWaiters reports how many loads are waiting on m's in-flight remote fetch of the content with the given SHA-256, or 0 when none is in flight, so tests can wait for every load to join a shared fetch before acting on it.
func RemoteWaiters(m *Manager, sha256 string) int {
	if m == nil || m.remote == nil {
		return 0
	}
	m.remote.mu.Lock()
	defer m.remote.mu.Unlock()
	if call := m.remote.inFlight[sha256]; call != nil {
		return call.waiters
	}
	return 0
}
