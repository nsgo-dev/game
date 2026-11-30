### Added

- `game/save`: `Store.LoadInfo` reports backup recovery and its timestamp when available. The built-in backends preserve malformed primary saves before replacement when no structurally valid backup exists (#1569).
- `game/save`: use an optional game-defined payload validator during loads and backup rotation so structurally valid but damaged progress cannot replace a usable backup.
