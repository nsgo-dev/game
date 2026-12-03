### Added

- `pkg/sceneformat`: scenes now support optional `partition:` (primary grid, extra coarse `grids`, optional `plane: xy|xz`, and `maxObjectsPerCell` budgets), `dataLayers:` (`unloaded` / `loaded` / `active`, parent hierarchy, and `editorOnly: true`), and per-object `alwaysLoaded`, `grid`, and `dataLayers` fields (#1728).
- `pkg/sceneformat`: added deterministic `PartitionScene`, `WritePartition`, `CheckPartition`, and runtime `sceneformat.Streamer` with multi-source priority/distance/coordinate load ordering, hysteresis unloading, separate per-frame read and object-instancing budgets with atomic cell appearance, `Wait: true` source reporting, `BuiltScene.SetDataLayer`, persistent per-object state overrides (YAML/JSON save snapshots), and runtime warning-skip for cross-cell connections to unloaded targets (#1728).
- `pkg/world3d`: added `ChunkSource`, `ChunkStreamer.UpdateSources`, `ChunkStreamer.UpdateSourcesWithBudget`, `MaxLoadsPerFrame`, and `Filter` for multi-source budgeted chunk streaming (#1728).
- `cmd/game` (`game partition`, `game release`, `game check`): added `go tool game partition <scene.yaml>` (and automatic partitioning during `game release` into `.game/partition/`), plus `game check` diagnostics with file and line numbers for undeclared data layers, over-budget cells, and cross-cell connections (#1728).
- `examples/streamworld`: added a runnable 2D streaming world example demonstrating partitioned cells, coarse grid promotion, data-layer toggling, and persistent chest state across cell unload and reload (#1728).

### Changed

- `pkg/sceneformat`: `Partition.Validate` now refuses `LoadRadius` 0, so a partition must load at least the ring of cells around each source (`unloadRadius >= loadRadius > 0`); code that built a `Partition` with zero radii must set them (#1728).
