### Added

- `game/pathfind3d/navbake3d`: `Geometry`'s `Add` methods return a `SourceID`; `Remove` and `Replace` take a named source's triangles and off-mesh links back out of the level, `TilesAffected` reports the tiles a source's change needs rebaked, and `NavTileRebaker` rebakes them on workers in queue order within a per-frame budget (#1719).

### Changed

- `game/pathfind3d/navbake3d`: `AddSceneFile`, `AddScene`, `AddPrimitive`, `AddTerrainFile` and `AddGridMapFile` return the `SourceID` of what they added beside the error they already returned (#1719).

### Fixed

- `game/pathfind3d/navbake3d`: `BakeTile` sizes its candidate tables by the tile's candidates and finds the solids a tile fills through the geometry index, so a tile whose triangles were added after a large level costs what the tile alone costs (#1719).
