### Changed

- `game/sceneformat`: a CSG combiner no longer requires `op`; it defaults to `union` and, as `scenemodel.Build` always did, applies only to a CSG child after the first in its combiner (#3088).

### Fixed

- `game check`: reports an `op` other than `union` on a CSG combiner outside another combiner and on the first CSG child of a combiner, which `scenemodel.Build` ignores, with file and line (#3088).
