### Added

- `game/assets`: `Manager.AcquireAtlas`, `AcquireSound`, `AcquireBytes` and `assets.AcquireCustom` return a reference-counted `*Handle[T]`, so systems that use the same file share one load and one value, closed when the last handle is released (#1630).
