### Added

- `pkg/sprite`: added `DynamicAtlas`, `DynamicAtlasOptions`, `NewDynamicAtlas`, and `MemoryReporter` to pack loose `core.ImageSource` and decoded `image.Image` frames into shared `core.OffscreenImage` pages at run time with deterministic shelf packing, padding, border extrusion, rectangle removal and reuse, per-page invalidation, and `*sprite.Atlas` compatibility for single-`DrawAtlas` batching (#1626).
- `pkg/tooling/gamedebug`: `MemoryTracker` now implements `sprite.MemoryReporter` (`TrackAtlasPage`, `UntrackAtlasPage`) so `DynamicAtlas` page counts and decoded byte footprints report directly to `MemoryTracker` (compiled to no-ops under `-tags release`) (#1626).
- `pkg/gametest`: `RenderOps` now rasterizes `core.ImageSource.Offscreen` sources (including backing scale) for deterministic pixel-comparison and golden tests (#1626).
