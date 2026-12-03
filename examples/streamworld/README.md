# Streamworld

**Streamworld** demonstrates partitioning and streaming a large 2D scene that exceeds its active object memory budget using `sceneformat.PartitionScene`, `sceneformat.Streamer`, and runtime data layers:

- **Partitioned 8×8 world** (260 authored objects across 64 cells) streamed within a bounded active object budget around the player (`LoadRadius: 1`, `UnloadRadius: 2`, `MaxReadsPerFrame: 2`, `MaxInstancesPerFrame: 8`).
- **Coarse `far` grid promotion**: long bridges wider than a default cell automatically promote to the `far` grid (`cellSize: 800`).
- **Wait source handling**: moving or teleporting (`T`) into an unloaded cell reports `Streamer.Waiting()` and pauses player movement until the cell finishes staging and commits atomically.
- **Runtime data layers** (`N`): cycles `night_props` through `unloaded` → `loaded` (instanced but not drawn) → `active` (live), while `editor_notes` (`editorOnly: true`) never enters the partitioned output.
- **Persistent state across unload/reload** (`E`): opening a chest records its state by stable object ID so walking across the map and returning preserves the opened chest and exports cleanly to YAML.

## Run and test

From `examples/streamworld/`:

```sh
go tool nsgo dev
go tool nsgo test ./...
go tool nsgo check -target macos,windows,linux,android,web
```
