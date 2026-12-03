### Fixed

- `game/scenemodel`: `Renderer` can draw into a multisampled target: `RendererOptions.SampleCount` (clamped with `render3d.ClampSampleCount`, reported by `Renderer.SampleCount`) creates the lit, unlit, terrain, foliage, sky and lightmap pipelines with that sample count, where every draw and the sky were silently skipped in a 4x pass before; `NewRenderer` returns an error for a multisampled renderer over a `Built` with local fog volumes (#3083).

### Added

- `game/scenemodel`: `Environment.Antialiasing` resolves the scene's `environment.antialiasing` into a `render3d.AAMode`, whose `SampleCount()` selects the target's and the renderer's sample count (#3083).
- `game/render3d`: `PBRLightmapPipelineOptions.SampleCount` creates the PBR lightmap pipeline for a multisampled pass (#3083).
