### Fixed

- `game/scenemodel`: `NewRenderer` compiles through the pipeline cache already attached to the device instead of replacing it with a new one on every renderer (#1661).
- `game/render3d`: `MaterialFeatures.Validate` refuses a NaN rim amount or tint, and `FogVolume.Validate` refuses a transform that cannot be inverted (#1385, #1391).
