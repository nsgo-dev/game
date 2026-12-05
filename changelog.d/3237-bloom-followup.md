### Added

- `scenemodel`: `PostTarget` applies `environment.glow` with `render3d.BloomPass` on the linear HDR color before the tone map (`RecordBloom`), and `RenderImage` (and so `game render`) uses it for lit scenes with glow (#3237).
