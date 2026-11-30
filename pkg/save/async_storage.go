package save

// enqueueAsync keeps core.Storage reads, writes and completions on the
// caller's scope. Other backends use the per-slot worker queue.
func (s *Store) enqueueAsync(slot string, work func() error, done func(error)) {
	if usesScopeStorage(s.backend) {
		err := work()
		if done != nil {
			done(err)
		}
		return
	}
	s.enqueueWorker(slot, work, done)
}

func usesScopeStorage(backend Backend) bool {
	for backend != nil {
		if _, ok := backend.(*storageBackend); ok {
			return true
		}
		wrapper, ok := backend.(interface{ Unwrap() Backend })
		if !ok {
			return false
		}
		backend = wrapper.Unwrap()
	}
	return false
}
