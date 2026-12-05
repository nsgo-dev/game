### Changed

- The game layer, the tools module, every project template and the sample games build against NSGo main at 93838ce (v0.5.1-nightly.20261204.0.20261204145036-93838ced2df3), so a project that needs NSGo main, such as for `miniprogram.MenuButton` (nsgo-dev/nsgo#3202), can use the game layer. The templates keep requiring the same game commit; the release step repins them to the released game version.

### Added

- `modding`: `Manager.ProvideMod` makes a loaded mod the caller host module functions see in what renders under a scope, for a view a mod returns that core renders after `Manager.Run` returns.

### Fixed

- `game/editor`: the command palette builds with NSGo main, which renamed `ui.Command`'s `Empty` text to `EmptyText` and gave `Empty` to a node shown in its place.
- `game/editor`: a script plugin's panel whose view calls `selection`, `object` or `component` shows again. NSGo main runs a TSX function that returns a node as the node renders, after `Manager.Run` returns, so those calls failed with "game API called outside a managed mod" and turned the plugin off (nsgo-dev/nsgo#3203).
