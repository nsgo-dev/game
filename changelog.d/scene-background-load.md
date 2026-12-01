### Added

- `pkg/sceneformat`: added `Dependency` and `Dependencies(doc, scenes)` to list a resolved scene's dependencies (atlases, images, tilemaps, tilesets, materials, particles, instanced/inherited scenes, models, sounds, and skeletal rigs) deduplicated and sorted deterministically (#1361).
- `pkg/assets`: added `Group.AddScene`, `Group.Scene`, and `Manager.Scene` to parse and resolve YAML scenes and all of their dependencies off the engine goroutine with group progress tracking and cancellation on `ReleaseGroup`, building the `BuiltScene` on the engine goroutine with no synchronous file reads (#1361).
- `pkg/scene`: added `Manager.SwitchWhenLoaded` (with optional `Manager.LoadingView`, `Manager.OnLoadError`, and reactive `Loading`, `LoadingGroup`, and `LoadErr` accessors) and `Manager.Reload` to restart the active top controller (#1361).
- `cmd/game`: added `game deps [-in] [-json] <scene>` to print a scene file's resolved dependencies (#1361).

### Changed

- `template/rpg2d`: moved the field scene switch to `scene.Manager.SwitchWhenLoaded` backed by `assets.Group.AddScene` and `assets.LoadingScreen` (#1361).
