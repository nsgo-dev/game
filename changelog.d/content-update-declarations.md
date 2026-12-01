### Added

- `game/inventory`: version 2 item catalogs declare the items a release `renamed` or `retired` (with an optional replacement and refund), and `Container.RestoreContent`, `Equipment.RestoreContent` and `SavePartContent` apply them so a save written before the change still loads, returning a `RestoreReport` for refunds and notices (#1540).
- `game/quest`: version 2 quest books declare `renamed` and `retired` quests and objectives, and `Log.RestoreContent` and `SavePartContent` apply them, clamping progress above a lowered count, completing an active quest they finish and reporting every change (#1540).

### Changed

- `game/inventory`: the catalog format version is now 2 and adds content-update declarations used by the new content-aware restore APIs (#1540).
- `game/quest`: the quest-book format version is now 2 and adds content-update declarations used by the new content-aware restore APIs (#1540).
