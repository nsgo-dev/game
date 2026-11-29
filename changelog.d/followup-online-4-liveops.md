### Fixed

- `game/online/liveops`: `Analytics.SetConsent(ConsentDenied)` now purges a `ConsentRevoker` provider's queue even when saving the denial fails, since the stored grant is removed either way (#2136).
- `game/online/liveops`: `BatchProvider.Send` no longer drops one extra event when trimming the queue lands on an event boundary, and returns the error instead of panicking or silently ignoring it when the queue file cannot be inspected or rewritten (#2138).
