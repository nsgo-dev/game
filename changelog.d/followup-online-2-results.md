### Fixed

- `game/pkg/online/gameserver`: `ResultsBackend.Commit` rejects a retry whose grants differ from the committed result instead of treating any result with the same number of grants as a no-op, stores a committed record at its version plus one so a second match holding the same version conflicts, and keeps a first score below zero (#1678).
