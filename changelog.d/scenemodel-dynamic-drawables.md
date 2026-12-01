### Added

- `game/scenemodel`: `BuildObject`, `BuildPrefab` and `Assets.Scene` build individual 3D objects and prefab subtrees while sharing `Assets` model, scene and decoded texture caches (#1356).
- `game/scenemodel`: `Renderer.Add`, `Renderer.Remove`, `Handle` (`Valid`, `Ready`, `Err`), `RendererOptions.Uploader` and `Renderer.DrawableCount` add and remove drawn 3D objects at run time with reference-counted shared GPU meshes, textures, samplers and material bind groups, optional budgeted async uploads via `render3d.Uploader`, and live `RenderStats` memory and drawable counts (#1356).
- `game/editor`: 3D Play mode updates `RenderStats3D` and the live Play profiler as 3D objects are added or removed at run time (#1356).
