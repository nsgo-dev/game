package liveops

// TokenWaiters reports how many Token callers are waiting on a's in-flight refresh or guest creation, or 0 when none is in flight, so tests can wait for every caller to join the shared request before acting on it.
func TokenWaiters(a *Account) int {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.flight == nil {
		return 0
	}
	return a.flight.waiters
}
