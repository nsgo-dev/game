### Changed

- `game.Loop` can pause once on focus loss or backgrounding and notify a save callback. All gameplay templates and the tutorial ship now use `input.Actions.WatchLifecycle` so held input is released on every inactive lifecycle transition (#1703).
