# Agent Note: Scene 3D terrain rendering, foliage instancing, and live editor sculpting

Status: implemented

## Problem

Scene format version 4 added `ObjectDoc.Terrain` (`.agents/notes/implemented/feature/2026-11-29-terrain-scene-field.md`), and `world3d` / `render3d` already provided `TerrainLOD`, `GPUTerrainMaterial`, and `FoliageField`, but nothing connected them. A scene-file game had to write its own terrain chunk loop, material upload, and foliage instancing, `game check` and `game mv` ignored scene `terrain` references, heightfield colliders had to repeat the terrain path and decode a second heightmap, and the editor's 3D viewport drew standalone terrains as a 48x48 2D canvas line grid rather than the scene's rendered PBR terrain.

## Decision

- **Shared terrain asset loading and heightfield physics (`pkg/scenemodel`, `pkg/sceneformat`)**: `scenemodel.TerrainResolver` (`TerrainAsset(path)`) loads each `*.terrain.yaml` once via `world3d.LoadTerrainFS` and `render3d.TerrainMaterialFromDoc`. `scenemodel.Assets` implements both `scenemodel.TerrainResolver` and `sceneformat.TerrainResolver`, returning the same `*world3d.Heightmap` pointer to both `scenemodel.Build` and `sceneformat.BuildPhysics`. In `pkg/sceneformat/physics_3d_shapes.go`, `buildHeightfield3D` falls back to `ObjectDoc.Terrain` when a `heightfield` `collider3d` omits its own `terrain` field.
- **Chunked LOD and splat PBR rendering in `scenemodel.Renderer`**: `scenemodel.Build` constructs a `*scenemodel.Terrain` per terrain object (`Built.Terrains` / `Built.TerrainList`) holding its `world3d.TerrainLOD`, `render3d.TerrainMaterial`, and scattered `world3d.FoliageField` layers. `render3d` exports `TerrainVertexStageWGSL` and `TerrainFragmentBlendWGSL` so `scenemodel.Renderer` composes the exact same 8-layer splat/height-blend/triplanar shader directly against `scenemodel`'s camera (group 0) and scene lighting/shadow/fog/tonemap bind group (group 1, both clustered storage-buffer and `NoGPUCompute` uniform-buffer fallback) plus `GPUTerrainMaterial` (group 2). Visible chunks from `TerrainLOD.Update` are cached per `ChunkCoord` keyed by chunk `Revision`, and foliage layers render via `render3d.InstanceBuffer` (slot 1 `StepInstance`) without requiring compute or storage buffers.
- **Live editor GPU viewport sculpting without scene rebuild (`pkg/editor`)**: `scene3DState` includes `o.Terrain` in `lookKey3D`, exposes terrain bounds for selection outlines, and attaches a lightweight `terrainCollider` wrapping `*world3d.Heightmap` for 3D ray picking. Selecting a terrain object or activating a terrain brush binds the terrain editor directly to `Built.Terrains[id]`. Each brush dab, cancel, undo, or redo calls `Terrain.InvalidateWorldRect` / `InvalidateAll`, `Terrain.SetSplatMaps`, and `Terrain.RebuildFoliage` in place: `Renderer.Prepare` re-uploads only dirty chunk meshes and updates splat textures via `GPUTerrainMaterial.UpdateSplatMaps` without bumping `s3d.gen` or reopening the scene. When the GPU viewport draws a scene terrain in non-wireframe shading, the 2D canvas suppresses the 48x48 wireframe line grid while keeping the surface-projected brush ring.
- **Tooling parity (`pkg/tooling/assetcheck`, `pkg/tooling/refs`)**: `assetcheck` validates scene object and override `terrain` paths (guarding `checkTerrain` with `c.checked[p]` so terrain files are checked and counted once), and `refs` scans and rewrites `FieldTerrain` references on objects, prefabs, and overrides.

## Alternatives considered

- **Bake the entire terrain into a single static `scenemodel.Drawable` mesh at `Build` time**: simpler, and requires no terrain-specific path in `scenemodel.Renderer`. Rejected because it loses `TerrainLOD` chunk culling and distance stitching, cannot bind `GPUTerrainMaterial`'s 8-layer splat/triplanar arrays, and would force a full scene rebuild on every editor sculpt dab.
- **Render terrains through `render3d.NewTerrainMaterialPipeline` directly in a second pass**: reuses the standalone pipeline constructor. Rejected because `NewTerrainMaterialPipeline` uses `render3d.LightGroup` without `scenemodel`'s clustered lights, local shadows, scene fog, or tone mapping, and would require duplicating light/shadow bind groups per frame.
- **Separate `Terrain` method on `scenemodel.TerrainResolver`**: colliding with `sceneformat.TerrainResolver.Terrain(path) (*world3d.Heightmap, error)` would prevent `scenemodel.Assets` from implementing both interfaces simultaneously. Naming the richer method `TerrainAsset(path) (*TerrainAsset, error)` lets one `*scenemodel.Assets` serve both `scenemodel.Build` and `sceneformat.BuildPhysics`.

## Consequences

- Scene-file games and the editor share one terrain rendering, LOD, splat material, foliage instancing, and heightfield physics pipeline across full GPU and `NoGPUCompute` profiles.
- Terrain shaders and foliage instanced pipelines are compiled lazily only when a built scene contains terrain objects, keeping scenes without terrain free of extra pipeline startup cost.
- Interactive terrain sculpting and layer painting update the GPU viewport incrementally per dab and round-trip cleanly through Undo/Redo without reopening the scene.
- Related note: `.agents/notes/implemented/feature/2026-11-29-terrain-scene-field.md`.
