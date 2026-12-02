### Added

- `game/gameui`: add `ScrollList`, a virtualized scrolling list, grid, and looping carousel widget with a bounded widget recycling pool, pointer/touch drag inertia and edge bounce, wheel scrolling (`Root.OnWheel`, `Layers.OnWheel`), viewport clipping, `ScrollTo` alignment, and `SpatialNavigator` keyboard/gamepad focus navigation (#1341).
- `game/gameui`, `game/tooling/refs`, `game/tooling/assetcheck`, `game/editor`: add the `list` screen node (`type: list`, `item`, `direction`, `columns`, `itemHeight`, `itemWidth`, `loop`) backed by screen fragments (`BuiltScreen.Instance`, `ScreenCanvas.Widget`), tracked by `refs`/`game mv` and validated by `assetcheck` (#1341).
