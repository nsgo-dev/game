### Added

- `game/pkg/scenemodel`: load and render 3D scene objects declaring `terrain: *.terrain.yaml` with `world3d.TerrainLOD`, `render3d.GPUTerrainMaterial`, and instanced `world3d.FoliageField` layers across full GPU and `NoGPUCompute` profiles, sharing the decoded `*world3d.Heightmap` with `sceneformat` heightfield colliders via `scenemodel.Assets` (#1501).
- `game/pkg/sceneformat`: default `heightfield` `collider3d` components to the owning object's `terrain` path when omitted (#1501).
- `game/pkg/editor`: render scene terrain objects through `scenemodel.Renderer` in the 3D GPU viewport, bind terrain brushes to the selected terrain object, and update sculpted chunks, splat maps, and foliage live without reopening the scene (#1501).
- `game/pkg/tooling/assetcheck`, `game/pkg/tooling/refs`: validate scene `terrain` references and overrides in `game check` and rewrite them in `game mv` (#1501).
