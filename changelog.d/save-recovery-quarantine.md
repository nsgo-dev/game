### Added

- `game/save`: `Store.LoadInfo` reports backup recovery and its timestamp when available. The built-in backends preserve malformed primary saves before replacement when no structurally valid backup exists (#1569).
