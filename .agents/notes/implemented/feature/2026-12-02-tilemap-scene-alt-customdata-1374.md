# Agent Note: Tilemap scene tiles, alternative tiles, and typed custom data layers in YAML tilesets

Status: implemented

## Problem

Version 2 YAML tilesets (`pkg/tilemap`) added physics and navigation layers ([tilemap-physics-nav-layers](2026-12-02-tilemap-physics-nav-layers-1373.md)), but level authors still lacked three core authoring capabilities (#1374):

1. **Scene tiles**: placing interactive prefabs or scenes (such as torches with lights and particle emitters, chests, or spawners) directly on a tilemap layer without maintaining a separate object layer.
2. **Alternative tiles**: creating variants of an existing atlas or grid cell with independent flips/transpose, multiplicative color tint, draw Z offset, Y-sort origin offset, texture origin offset, or collision/data overrides without duplicating image regions.
3. **Typed custom data layers**: declaring a schema (`int`, `float`, `bool`, `string` with optional `enum` and `default`) on the tileset so misspelled keys and type mismatches fail at load time with located `*loaderr.Error` paths rather than silently falling back when read at run time.

Implementing these required preserving `pkg/tilemap`'s Stable API contract (`TileIDMask = 0x0FFFFFFF`, `FlipMask`, `TileLayer.Data []uint32`, `TilesetFormatVersion = 1`, `TilesetCurrentVersion = 2`) and `sceneformat`'s deterministic cell row text and `BuiltLayer.Batches` invariants.

## Decision

Extend tileset YAML version 2, tilemap cell storage/rendering, sceneformat cell text/building, and project tooling without breaking Stable APIs or v1 tilesets:

### 1. Version 2 YAML tileset schema (`pkg/tilemap`, `tools/gameschema`)

- Extend `TilesetDoc` (`version: 2`, `tileset.v2.json`) with optional top-level `customData` (`CustomDataLayerDoc`: `name`, `type`, optional `enum`, optional `default *any`) and `scenes` (`SceneTileDoc`: `id`, `scene`, optional `displayFrame`), and extend `TileDoc` with `data`, `ySortOriginY`, and `alternatives` (`TileAlternativeDoc`: `alt`, `flipH`/`flipV`/`flipD`, `tint`, `z`, `ySortOriginY`, `textureOriginX`/`textureOriginY`, optional `data` and `shapes` overrides).
- Version 1 tilesets (`tileset.v1.json`) refuse all v2 fields unchanged. Version 2 tilesets that declare only `scenes` may omit `image` and `atlas`; scene tile IDs must be strictly ascending, non-negative, and must not collide with image/atlas tile IDs `0..Count()-1`.
- `CustomDataLayerDoc.Default` uses `*any` so explicit zero defaults (`default: 0`, `default: 0.0`, `default: false`, `default: ""`) survive `yaml:"default,omitempty"` round-trips losslessly while omitted defaults stay absent. `tilesetFloatKinds` marks whole-number `float64` values in `customData[*].default`, `tiles[*].data`, and `alternatives[*].data` as `wholeFloat` so float kinds round-trip unchanged.
- `ValidateTileset` validates every custom data key/type/enum, scene path, alternative ID ordering, `#rrggbb`/`#rrggbbaa` tint hex string, and finite numeric field with located `*loaderr.Error` field paths. Untyped `properties` stays available for free-form extras.

### 2. Sparse per-layer alternative storage and deterministic cell text (`pkg/tilemap`, `pkg/sceneformat`)

- Keep `TileIDMask`, `FlipMask`, and `TileLayer.Data []uint32` unchanged so every external caller masking `gid & tilemap.TileIDMask` continues working untouched. Store positive alternative IDs in a sparse `TileLayer.alts map[cellKey]int` (nil when unused, zero overhead on layers without alternatives) exposed through `TileCell{GID, Alt}`, `TileLayer.AltAt`, `Tilemap.TileAltAt`, `Tilemap.TileCellAt`, `Tilemap.SetTileAlt`, and `Tilemap.SetTileCell`.
- Extend `TileLayerDoc.Rows` cell syntax with an optional positive `a<alt>` suffix alongside `h`, `v`, `d` (such as `12a1`, `12hva1`). `ParseTileRowCells` accepts `h`/`v`/`d` and at most one `a<alt>` (`alt >= 1`) in any order, while `FormatTileRowCells` and `sceneformat.Encode` canonicalize to `<id>[h][v][d][a<alt>]`. `TileLayerDoc.SetCell` rewrites rows via `ParseTileRowCells`/`FormatTileRowCells` so editing one cell never strips `a<alt>` from sibling cells.

### 3. Rendering, D4 flip composition, tint composition, Z interleaving, and Y-sort origin

- Alternative flip flags compose with cell flip flags in the dihedral group D4 (`composeFlipFlags`), matching exact matrix multiplication for all 64 combinations (`flipMatrix(cell) * flipMatrix(alt)`).
- Alternative `tint` composes multiplicatively with layer tint and scene `modulate` using `multiplyTint`, matching the composition contract in [scene-modulate-visibility-layers](2026-12-02-scene-modulate-visibility-layers-1368.md); transparent tints (`alpha == 0`) skip drawing.
- `YSortTile` carries `Z` and `Alt`, and `SortYSortTiles` sorts stably by `Z` then `SortY`, applying `TileAlternative.YSortOriginY` -> `TileDoc.YSortOriginY` -> `PropSortOriginY` precedence.
- Non-YSort layers with zero-Z alternatives stay on the existing row-major/chunked fast path. When a layer has alternatives with `Z != 0`, `Tilemap.DrawLayer` sorts visible tiles stably by `Z`, and `BuiltLayer.drawWithModulate` interleaves `Tilemap.DrawZ` with `BuiltLayer.drawables` in ascending `Z` order (keeping `BuiltLayer.Batches` untouched for layers without non-zero tile Z). `CacheStaticLayer` and `CacheStaticChunk` also bake alternative flips, texture origin, tint, and Z order.

### 4. Scene tile instancing on `Build` and runtime `Tilemap.SetTile` synchronization

- `pkg/tilemap` stays decoupled from experimental `pkg/sceneformat` by exposing `Tilemap.OnTileChange(TileChangeFunc)`, fired on `SetTile`, `SetTileAlt`, `SetTileCell`, `FillRect`, `PutChunk`, and `RemoveChunk`.
- When a `SceneDoc` references a `tilesetFile`, `sceneformat.Build` clones the document (if not already cloned by `Resolve`) so caller-owned documents are never mutated. After building layers and subsystems, `BuiltScene.initSceneTiles` instances every placed scene tile via `BuiltScene.Instantiate` under its scene layer with prefix `<layer>/<col>_<row>` (where `<layer>` is the tile layer's name, falling back to the scene layer's name) at `TileOrigin(col, row) + layerOffset`, so components, `Lights2D`, physics, and prefixed `Connections` all work automatically.
- The `OnTileChange` callback frees the previous `<layer>/<col>_<row>` instance via `BuiltScene.Free` and instantiates any new scene tile placed at `(col, row)` (deferring replacements made during `BuiltScene.Step` until `endStep` right after `flushPendingFrees`), forwarding active `Signals`, `World`, and `ComponentRegistry` bindings.
- `sceneformat.Dependencies` reports `ts.Scenes[*].Scene` as `DependencyScene`, `pkg/tooling/refs` scans and rewrites `scenes[*].scene` under `FieldSceneTile`, and `pkg/tooling/assetcheck` validates scene tile file targets, atlas `displayFrame` names, and cell `a<alt>` references.

## Alternatives considered

### Pack alternative IDs into high bits of `uint32` GIDs

Packing `alt` into bits of `uint32` would avoid a side table on `TileLayer` and keep `ParseTileRow([]uint32)` lossless without a `TileCell` struct. It was rejected because `FlipMask` uses bits 29–31 and `TileIDMask` (a Stable exported constant that `apidiff` freezes) covers bits 0–27, leaving only bit 28 outside both masks—insufficient for multi-alternative IDs—while stealing bits inside `TileIDMask` would corrupt every external caller masking `gid & tilemap.TileIDMask`.

### Require a separate tileset version 3 for scene tiles, alternatives, and customData

Bumping `TilesetCurrentVersion` to 3 would separate #1373 and #1374 into two schemas. It was rejected because #1374 explicitly specifies landing both features together in tileset `version: 2` (`tileset.v2.json`), and all new fields are strictly optional with v1 refusal preserved.

### Split `BuiltLayer.Batches` on every `Z` boundary unconditionally

Splitting `BuiltLayer.Batches` by `Z` in `groupLayerDrawables` would simplify Z interleaving with tilemaps. It was rejected because layers without tilemaps rely on consecutive same-atlas sprites at different Z values merging into one batch for draw-call reduction (verified by `instance_test.go`). Interleaving `BuiltLayer.drawables` with `Tilemap.DrawZ` only when `Map.HasAltZ()` is true keeps existing batching untouched.

## Consequences

- **Benefits**: Authors can paint interactive scene props directly on tilemaps with working components, lights, connections, and dynamic `SetTile` add/remove; reuse atlas/grid cells with flipped, tinted, Z-ordered, and Y-sorted alternatives via concise `12a1` cell text; and catch custom data typos and enum/type errors at load time with located `*loaderr.Error` diagnostics and full `assetcheck`/`refs`/`gameschema` integration.
- **Costs**: Layers with non-zero alternative `Z` values incur a per-frame visible-tile sort (reusing `Tilemap.zDrawBuf`) and per-Z draw interleaving in `BuiltLayer`, and `TileLayer.alts` adds one map lookup per tile when a layer contains at least one alternative cell.
