### Fixed

- `game/inventory`: `Container.RestoreMigrated` no longer splits a renamed stack into a slot that a later stack in the save holds, which made the restore fail with a slot listed twice (#1540).
