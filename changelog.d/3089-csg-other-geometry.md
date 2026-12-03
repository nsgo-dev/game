### Fixed

- `game/sceneformat`: an object that sets `csg` together with `mesh`, `model`, `gridMap` or `terrain` now fails validation with an error at its `csg` field, instead of loading and having `scenemodel.Build` drop the other geometry without a word (#3089).
