### Added

- `game/tween`: multi-segment cubic Bézier paths (`BezierPoint`, `BezierPath`, `NewBezierPath`, `NewBezierPathWithInterval`) with baked arc-length parameterization, `Normal`/`NormalAtDistance`, zero-allocation `ClosestDistance` and `ClosestPoint` queries, `EvenPoints` tessellation, `FollowerOptions.HOffset`/`VOffset`, and `PathFollower.SeekDistance` (#1372).
- `game/sceneformat`: built-in `path2d` and `path_follow2d` components (`Path2DComponentVersion = 1`, `FieldBezierPoints`, `PathPoint2D`, `RegisterPath2DComponents`, `ExtractPath2D`, `ExtractPath2DWorld`) with deterministic flow YAML round-trip and automatic runtime stepping in `BuiltScene.Update` (`BuiltScene.Paths2D`, `BuiltScene.PathFollowers`) (#1372).
