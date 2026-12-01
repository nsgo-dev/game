# Agent Note: tilemap physics layers, per-tile navigation polygons, and iso/hex collision

Status: implemented

## Problem

Tilemaps previously had only a single untyped collision layer (`TileSolid`/`TileOneWay` and `Tileset.Shapes`) with no collision layer/mask filtering, no per-tile material or conveyor surface velocity, no per-tile navigation polygons with area/flag tags, and `pkg/tilemap/tileshape` only derived collision geometry for bounded orthogonal maps. Games needing enemy-only fences, ice vs. stone tiles, conveyor belts, road/mud navigation costs, or isometric/hexagonal tile collision had to hand-build parallel physics worlds and navigation polygons outside their tileset.

## Decision

Extend the existing tilemap, physics, tileshape, and navbake contracts without breaking stable APIs or v1 tilesets:

1. **Tileset YAML v2 (`pkg/tilemap`)**:
   - Keep `TilesetFormatVersion = 1` and `TilesetSchemaURL` unchanged for `apidiff` stability, and add `TilesetCurrentVersion = 2` (`tileset.v2.json`). Version 1 tilesets remain valid unchanged and refuse v2 fields; version 2 adds top-level `physicsLayers` (`name`, `layer`, `mask`, default `material`) and `navigationLayers` (`name`, `flags`), plus per-tile `physics` (`shapes`, `oneWay`, `velocityX`, `velocityY`, `angularVelocity`, `material`) and `navigation` (`polygon`, `area`, `flags`).
   - Because `pkg/tilemap` is in the **Stable** tier and cannot import experimental `pkg/project` or `pkg/resource`, `TilesetAssets` exposes callback resolvers (`LayerMask func([]string) (physics.LayerMask, error)` and `PhysicsMaterial func(string) (TileMaterial, error)`), while `TilesetPhysicsLayer`/`TilePhysics` store `MaterialPath` and `TileMaterial` holds resolved `Friction`/`HasFriction` and `Restitution`/`HasRestitution`.
   - `LoadTiled` (both `.tmj`/`.tsj` and `.tmx`/`.tsx`) also maps tile collision objects carrying a `type`/`class` name into `Tileset.PhysicsLayers` and `Tileset.TilePhysics` (reading optional object properties `oneWay`, `velocityX`, `velocityY`, `angularVelocity`, `friction`, `restitution`, `material`) while leaving `Tileset.Shapes` intact for backward compatibility.
   - `TilePhysics.Flipped` and `TileNavigation.Flipped` transform shapes, polygons, linear surface velocities, and angular velocity sign (negating angular velocity on odd-parity reflections) using the same GID flip bits as rendering.

2. **Optional `TileGrid` extension interfaces and surface velocity (`pkg/physics`)**:
   - Preserve `TileGrid` unchanged and add optional interfaces `TileGridLayers` (`TileLayers() (layer, mask LayerMask)`), `TileGridCellLayers` (`TileLayersAt(col, row) (layer, mask LayerMask)`), and `TileGridSurface` (`TileSurfaceAt(col, row) TileSurface`), alongside `World.TileLayers` and `RigidWorld.TileLayers` for multi-layer tile collision.
   - In `MoveAndSlideInto` and `World.MoveAndSlideWith`, filter tile contacts by `Layer`/`Mask`, report `TileContact.Surface`, `SlideCollision.TileSurface`, `SlideCollision.SurfaceVelocity`, and `SlideResult.PlatformVelocity`, and carry standing characters along floor conveyor tiles (including when vertical velocity is zero via a small downward support probe) with zero extra allocations and explicit `float64(...)` products so arm64 never emits FMA instructions (`TestNoFusedMultiplyAddOnArm64`).
   - In `RigidWorld`, allocate per-slot static tile sentinels for `Tiles` and `TileLayers`, apply per-tile friction/restitution overrides and contact-point surface velocity (`v + omega x r`) inside `prepareManifold`/`solveManifoldVelocity`, guard `mergeCoplanarTileManifold` so tiles with differing `TileSurface` (or non-zero `AngularVelocity`) are never merged together, keep bodies touching moving surfaces awake in `rigid_island.go`, and add `RigidBody.SurfaceVX`/`SurfaceVY`/`SurfaceAngularVel` (snapshotted with `omitempty` and hashed only when non-zero so `TestGoldenTrajectory2D` remains bit-identical).

3. **Per-physics-layer views and non-orthogonal geometry (`pkg/tilemap/tileshape`)**:
   - Add `Options.PhysicsLayer`, `NewPhysicsLayers(m, opts)`, `View.Layer()`, `View.TileLayers()`, `View.TileSurfaceAt(col, row)`, and `View.StaticRigidBodies()` (grouping shapes by `TileSurface` and keeping angular-velocity cells unmerged around their own centers).
   - Extend cell polygon generation and chunk bounds in `geom.go`/`view.go` to support `OrientationIsometric`, `OrientationStaggered` (X/Y, Odd/Even), and `OrientationHexagonal` (pointy-top/flat-top, default and custom `HexSideLength`). Solid cells emit diamond/hexagon world-space polygons; shared edges cancel out identically in `Outline` and `Occluders`, and `StaticShapes`/`StaticRigidBodies` emit convex polygons for rigid/world collision.

4. **Tagged navigation regions and per-tile nav polygons (`pkg/pathfind/navbake`)**:
   - Add `AreaPolygon` and `Source.Regions`, plus `FromTilemapLayers(m, layers...)` supporting orthogonal, isometric, staggered, and hexagonal maps and GID flip bits.
   - Track per-tag `(Area, Flags)` winding counts across the arrangement and constrained Delaunay triangulation (keeping the outer walkable boundary inflated/shrunk by `Agent.Radius` while preserving inner area boundaries), and restrict convex merging in `merge.go` to triangles sharing the same `(Area, Flags)`.
   - Store optional `Mesh.PolygonAreas` and `Mesh.PolygonFlags` (omitted from YAML when all default, validated in `Parse`), and forward them to `pathfind.BuildNavMeshWithAreas` / `BuildTiledNavMeshWithAreas` in `Mesh.NavMesh()` and `Mesh.TiledNavMesh(tileSize)`.

## Alternatives considered

- **Importing `pkg/resource` and `pkg/project` directly from `pkg/tilemap`**: rejected because `pkg/tilemap` is a **Stable** package and `internal/repocheck/stability_test.go` forbids stable packages from importing experimental packages. Resolver callbacks on `TilesetAssets` keep `pkg/tilemap` decoupled and easy to test standalone.
- **Bumping `TilesetFormatVersion` from `1` to `2` in place**: rejected because changing an exported constant in a Stable package breaks `apidiff`; adding `TilesetCurrentVersion = 2` alongside `TilesetFormatVersion = 1` preserves full API and v1 file compatibility.
- **Baking each navigation area layer into a separate `NavMesh`**: rejected because agents need to path smoothly across adjacent road, mud, and bridge tiles in one connected mesh using `pathfind.NavFilter` area costs and flag masks; tagging triangles inside one arrangement and restricting merges to matching `(Area, Flags)` preserves portal connectivity across area boundaries.
- **Merging conveyor tiles with angular velocity into combined rigid boxes**: rejected because angular surface velocity `omega x r` depends on each tile's own center; keeping `AngularVelocity != 0` cells unmerged in `mergeCoplanarTileManifold` and `View.StaticRigidBodies` guarantees accurate per-tile spin torque.

## Consequences

- Benefits: authors define multiple collision layers, materials, conveyors, and per-tile navigation areas once in a versioned YAML tileset (or Tiled collision editor) and consume them directly across `physics`, `tileshape`, and `navbake` on orthogonal, isometric, staggered, and hexagonal maps without breaking existing v1 tilesets, golden physics hashes, or zero-allocation movement paths.
- Costs: `TilesetDoc` carries two schema versions (`tileset.v1.json` and `tileset.v2.json`), and non-orthogonal `tileshape` views cannot use orthogonal tile-grid AABB sweeps (`MoveAndSlide`) directly—games on isometric, staggered, or hexagonal maps should pass `View.StaticShapes()` / `View.StaticRigidBodies()` into `physics.World` or `physics.RigidWorld`.
