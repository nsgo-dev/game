# Agent Note: Textured 2D polylines and polygons (`sprite.Line`, `sprite.Polygon`, `line2d`, `polygon2d`)

Status: implemented

## Problem

2D games need thick textured polylines (ropes, lasers, roads, grapple lines) and textured arbitrary polygons (terrain fills, decals, inverted cave cutouts). Previously `pkg/sprite` could only draw atlas frames, nine-slices, and polygon clip masks, while NSGo's `core.Drawing.DrawVertices` went unused. In addition, `core.Drawing.DrawVertices` requires a non-empty `core.ImageSource` and clamps texture coordinates to `[0, texW] × [0, texH]` across NSGo's software and native mesh backends (`canvasmesh`), so naive out-of-range UVs streak edge texels instead of repeating textures.

## Decision

`pkg/sprite` defines `Line`, `Polygon`, `CurveStop`, `ColorStop`, `LineTextureMode`, `LineJoint`, and `LineCap` as additive, backward-compatible APIs (keeping `pkg/sprite` Stable with zero Experimental imports and zero package `init()` cost so binaries that do not reference them dead-code eliminate them completely). `pkg/sceneformat` adds built-in `line2d` and `polygon2d` scene components (`version: 1`), `pkg/editor` wires `FieldPointList` vertex and midpoint handles for them, and `pkg/gametest` rasterizes `core.DrawVertices` in `RenderOps`.

### Mesh caching, triangulation, and cross-platform UV tiling

- **Untextured meshes**: `Line` (when `TextureMode == LineTextureNone` or `Texture.Empty()`) and `Polygon` (when `Texture.Empty()`) lazily obtain a shared 1×1 opaque white `core.ImageSource` via `sync.Once` so vertex colors interpolate cleanly through `DrawVertices` without requiring callers to supply a dummy image.
- **Line subdivision and tiling**: `Line` subdivides each segment at `WidthCurve` and `Gradient` stop positions (so even two-point lines render multi-stop curves and gradients) and, under `LineTextureTile`, at every texture tile boundary `k * tileLen` (`tileLen = Width * texW / texH`) so every emitted triangle's `TexCoord` stays inside `[0, texW] × [0, texH]`. Sharp joints fall back to bevel beyond `MiterLimit` (default `2.0`).
- **Bounded ear clipping and watertight tiled polygons**: `triangulatePolygon` normalizes winding to clockwise in Y-down space, removes consecutive duplicate and collinear points, and runs a bounded multi-pass ear clipper (strict ear -> collinear filter -> local intersection cure -> diagonal split -> bounded fallback) capped by `maxMeshPoints` (`16384`) and `maxMeshTriangles` (`65536`) so concave, self-touching, degenerate, NaN/Inf, and self-intersecting outlines always terminate without panics or infinite loops. `Polygon.Invert` splices the reversed polygon as a CCW hole into a CW bounding rectangle expanded by `InvertBorder` via the rightmost hole vertex. Triangles whose UVs extend past `[0, texW] × [0, texH]` are clipped per tile cell in `float64` using canonicalized edge-endpoint order (`intersectPolyPlane`) so adjacent triangles sharing a diagonal produce bit-for-bit identical vertices and rasterize watertightly with zero 1-pixel pinholes.
- **Zero-allocation steady-state caching**: both `Line` and `Polygon` cache input slices (`slices.Equal`) and `ImageSource.Same` (zero allocations) alongside reusable scratch buffers; unchanged frames perform zero allocations in `Vertices()` and `Bounds()` and add zero allocations beyond `core.Drawing.DrawVertices`'s internal op snapshot.

### Built-in `line2d` and `polygon2d` scene components

- **Schema (`pkg/sceneformat/mesh2d.go`)**:
  - `line2d` (`version: 1`): `points` (`FieldPointList`), `width`, `widthCurve` (`FieldPointList` of `[t, value]`), `color`, `gradient` (`FieldStringList` of `"t:color"`), `texture`, `textureMode` (`none`/`tile`/`stretch`), `joint` (`sharp`/`bevel`/`round`), `beginCap`/`endCap` (`none`/`box`/`round`), `closed`, `miterLimit`, `roundPrecision`.
  - `polygon2d` (`version: 1`): `points` (`FieldPointList`), `color`, `vertexColors` (`FieldStringList`), `texture`, `uv` (`FieldPointList`), `textureOffsetX`, `textureOffsetY`, `textureRotation`, `textureScale`, `invert`, `invertBorder`.
  - `canonicalComponentMap` encodes `line2d.{points,widthCurve}` and `polygon2d.{points,uv}` with `flowPointList` (`[[x, y], ...]`) for deterministic byte-identical YAML round-trips, matching the `FieldPointList` encoding established by [Editor 2D navigation regions](2026-11-25-editor-nav-regions-2d.md).
  - `sceneformat.Build` resolves `texture` via `ImageResolver` (or URI fallback), attaches `BuiltObject.Line` and `BuiltObject.Polygon`, and interleaves them in exact layer Z order inside `BuiltLayer.DrawObjects` under `bo.World` and `bo.WorldAlpha` (so moving/rotating objects via `Sync` reuses cached local meshes without retriangulation). `Dependencies` reports non-empty `texture` fields as `image` dependencies, and `tools/gameschema` publishes `Line2DComponent` and `Polygon2DComponent` into `website/public/schemas/scene.v*.json`.
- **Editor handles (`pkg/editor/shapes2d.go`, `pkg/editor/viewport.go`, `pkg/editor/inspector.go`)**: `builtinEditorComponents` registers both components, `shapes2d.go` enables interactive vertex drag, edge-midpoint insertion (omitting the wrap-around edge on open `line2d`), and right-click vertex removal on `line2d.points` and `polygon2d.points` with full undo/redo, and `hitTestBuiltObject` selects objects clicked within their line/polygon bounds.

## Alternatives considered

### Placing `Line` and `Polygon` in a new `pkg/sprite/mesh2d` subpackage

A subpackage would isolate mesh types from the Stable `pkg/sprite` package while starting Experimental. Rejected because the proposal explicitly prefers `pkg/sprite`, additive types in a Stable package are 100% backward-compatible under `apidiffcheck`, the implementation uses only packages already imported by `pkg/sprite` with no `init()` side effects (keeping `examples/caverun` dead-code-eliminated), and placing `Line` and `Polygon` alongside `Sprite`, `Batch`, `NineSlice`, and `Mask` matches user expectations.

### Relying on GPU texture wrap mode instead of subdividing / clipping UVs

Emitting raw unwrapped UVs (`[0, totalLen]` or `[minX, maxX]`) would avoid tile subdivision and Sutherland-Hodgman clipping. Rejected because NSGo's `DrawVertices` does not expose a sampler wrap mode and its software/fallback rasterizer (`canvasmesh`) explicitly clamps `TexCoord` to `[0, texW] × [0, texH]`; subdividing line ribbons at tile boundaries and clipping polygon triangles into `[0, texW] × [0, texH]` cells guarantees identical tiled rendering on every platform and in `gametest.RenderOps`.

### Introducing new `sceneformat.FieldKind` types for curves and gradients

Dedicated `FieldCurve` / `FieldGradient` kinds would mirror `particles.FloatStop`/`ColorStop` structs directly in YAML. Rejected to avoid expanding the `FieldKind` switch contract across `sceneformat`, JSON Schema generation, and editor single/multi-object inspectors; reusing `FieldPointList` (`[[t, value], ...]`) for `widthCurve` and `FieldStringList` (`["t:color", ...]`) for `gradient` validates strictly, formats deterministically, and works immediately in existing inspector and schema tooling.

## Consequences

- **Benefits**: games gain textured/gradient polylines and concave/inverted textured polygons with a single `DrawVertices` call per mesh, zero steady-state allocations in mesh caching, watertight cross-platform texture tiling, deterministic YAML scene components (`line2d`, `polygon2d`), interactive editor point handles, and headless golden-image rendering in `gametest.RenderOps`.
- **Costs**: tiled meshes emit more triangles proportionally to the number of crossed texture tiles (capped at `maxMeshTriangles` = 65,536 and `maxLineTileSplits` = 4,096 per segment to bound CPU and memory), and `sprite.CurveStop`/`ColorStop` remain structurally identical copies of `particles.FloatStop`/`ColorStop` rather than importing `pkg/particles` (which is forbidden because `pkg/sprite` is Stable while `pkg/particles` is Experimental).
- **Verification**: covered by `pkg/sprite/mesh_test.go`, `pkg/sprite/mesh_internal_test.go` (concave and self-touching triangulation, degenerate/NaN/Inf/huge-count guards, joints, caps, UV tiling, cache invalidation, zero steady-state allocations, and golden-image tests), `pkg/gametest/vertices_test.go`, `pkg/sceneformat/mesh2d_test.go`, and `pkg/editor/mesh2d_test.go`.
