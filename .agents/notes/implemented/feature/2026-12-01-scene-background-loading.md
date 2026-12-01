# Agent Note: Background Scene Loading, Dependency Discovery, and Reload

Status: implemented

## Problem

Scene files, background asset groups, and scene switching lived in three disconnected packages:

- `assets.Group` loaded atlases, sounds, images, bytes, and custom assets off the engine goroutine with progress signals ([assets loading screen and sizes](2026-12-01-assets-loading-screen-and-sizes-1575.md)), but every resource had to be listed by hand in Go, drifting from the scene YAML as levels evolved.
- `sceneformat.Build` resolved tilemaps, tilesets, materials, particles, skeletal rigs, and instanced/inherited scenes synchronously through `AssetResolver`, stalling frames on mobile and web for large levels.
- `scene.Manager` had no way to wait for an `assets.Group` before switching (keeping the current scene running or showing a loading view, and preserving the current scene on error) and no way to reload the active top controller.
- Nothing inspected a scene file to produce a deterministic dependency list for pack/DLC tooling or CLI inspection.

Adding `Group.AddScene` in `pkg/assets` (which imports `pkg/sceneformat`) and `Manager.SwitchWhenLoaded` in `pkg/scene` also hit two package-boundary constraints:

- `pkg/scene` is a **Stable** package while `pkg/assets` and `pkg/sceneformat` are **Experimental** (`internal/repocheck/stability_test.go` forbids a stable package from importing an experimental package).
- `pkg/sceneformat/onscreen.go` previously imported `pkg/scene` solely to embed `scene.ScreenNotifier` ([scene onscreen notifiers](2026-11-28-scene-onscreen-notifiers.md)), creating an unnecessary upward dependency from the format layer to the runtime manager package.

## Decision

### Stability boundary (`scene.Loader`) and acyclic layering (`internal/screennotify`)

`pkg/scene` defines a small `Loader` interface (`Name`, `Load`, `Progress`, `Loading`, `Done`, `Err`) that `*assets.Group` satisfies directly. `Manager.SwitchWhenLoaded`, `Manager.LoadingView`, and `Manager.LoadingGroup` accept and return `scene.Loader`, keeping `pkg/scene` free of any import of experimental `pkg/assets` while callers pass `*assets.Group` directly without adapters.

The shared visibility overlap and margin hysteresis step used by both `scene.ScreenNotifier` and `sceneformat.ScreenNotifier` lives in `internal/screennotify`, so `pkg/sceneformat` no longer imports `pkg/scene`. The resulting package graph is strictly acyclic and respects stability tiers.

### Deterministic scene dependency discovery (`pkg/sceneformat`)

`sceneformat.Dependencies(doc, scenes)` validates and resolves `doc` through a recording `SceneResolver` wrapper so every transitively instanced or inherited scene path is captured as `Dependency{Kind: "scene", Path: ...}`, then walks the resolved scene's environment, layers, tilemaps, and objects to collect `"atlas"`, `"image"`, `"tilemap"`, `"tileset"`, `"material"`, `"particles"`, `"model"`, `"sound"`, and `"skeleton"` dependencies.

When `scenes` also implements `FileResolver` (such as `FSAssets` or `project.Resolver`), `Dependencies` inspects referenced `.tileset.yaml`, `.tmj`, `.tmx`, `.ldtk`, and `.material.yaml` files using the same `tilemap.LoadTiled`, `tilemap.LoadLDtkWith`, `tilemap.ParseTileset`, and `resource.ParseAs[*resource.Material]` parsers that `Build` uses, so transitive tilesets, atlases, and images match runtime loading exactly. Results are deduplicated and sorted by `(Kind, Path)`.

### Two-phase background scene loading (`pkg/assets`)

`Group.AddScene(name, path, scenes)` registers a scene spec loaded in two off-thread phases followed by a pure in-memory build on the engine goroutine:

1. **Parse and resolve off-thread**: a worker goroutine parses `path`, resolves instanced/inherited scenes, and calls `sceneformat.Dependencies` using a cancellable resolver backed by `loadCtx` and the group's asset reader (or `scenes`).
2. **Dynamic dependency specs**: back on the engine goroutine, each non-scene dependency not already satisfied by an explicit user spec on the group or a loaded asset on the manager is appended to `g.specs` as a generated spec (`kindSceneDep`). `prepareWeights`, `totalSig`, and `bytesTotalSig` update immediately so `Progress()`, `Loaded()`, and `Total()` count every dependency, and each dependency loads off-thread (atlases parse JSON + `meta.image`, materials/particles/skeletons decode YAML, sounds read bytes off-thread then decode through `audio.LoadSound`, tilemaps/tilesets/models cache raw bytes).
3. **In-memory build on the engine goroutine**: once every dependency spec of a scene is in `g.loadedSpecs`, `tryBuildReadyScenes` invokes `sceneformat.Build` with `memSceneResolver`, which serves strictly from preloaded in-memory maps and never performs synchronous I/O.

On `Release` / `ReleaseGroup` / `Reset`, generated dependency specs are stripped from `g.specs`, `g.scenes` and preloaded caches are cleared, loaded sounds are closed, and `loadCtx` cancels in-flight workers so stale completions never invoke callbacks or mutate state. On non-budget failure, already-loaded dependencies stay cached so retrying `Load` fetches only missing dependencies and then builds the scene.

### Deferred switch and reload (`pkg/scene`)

- `Manager.SwitchWhenLoaded(g, next, transition)` starts `g.Load` while keeping the current scene active, exposing reactive `Loading()`, `LoadingGroup()`, and `LoadErr()` signals and mounting optional `Manager.LoadingView` in `Manager.View` ([scene switching 2D and 3D](2026-11-24-scene-switching-2d-and-3d.md)). On success it calls `next()` and `Switch` on the engine goroutine; on error it preserves the current scene and calls optional `Manager.OnLoadError`. A child watcher scope observes `g.Loading()` so cancelling `g` via `ReleaseGroup` clears the pending switch, and any intervening `Switch`, `Push`, `Pop`, `Reload`, or newer `SwitchWhenLoaded` increments `loadGen` to ignore superseded completions.
- `Manager.Reload(transition)` exits and re-enters only the active top controller in a fresh child scope. When a transition is supplied on a stacked overlay, `activeTransition.toExit` records only the outgoing top scene while `liveSceneIDs` deduplicates IDs so underlying scenes stay mounted and untouched.

### CLI and template integration

- `game deps [-in <dir>] [-json] <scene>` uses `project.NewResolver(...).ForScene(...)` and `sceneformat.Dependencies` to print deterministic `kind\tpath` lines or JSON for pack/DLC scripts.
- `template/rpg2d` loads `scenes/town.scene.yaml` via `assets.Group.AddScene` and switches to the field through `scene.Manager.SwitchWhenLoaded` with `assets.LoadingScreen`.

## Alternatives considered

- **Import `pkg/assets` directly in `pkg/scene` for `SwitchWhenLoaded(g *assets.Group, ...)`**: matches the literal signature in the issue proposal, but violates the repository's stability invariant (`internal/repocheck/stability_test.go`: stable `pkg/scene` cannot import experimental `pkg/assets`). Defining `scene.Loader` keeps `pkg/scene` stable while accepting `*assets.Group` at every call site with zero boilerplate.
- **Promote `pkg/assets` to Stable**: would allow `pkg/scene` to import `pkg/assets`, but `pkg/assets` depends on experimental `pkg/sceneformat` and carries experimental remote/DLC/subpackage APIs not yet ready for stability guarantees.
- **Run `sceneformat.Build` inside a worker goroutine**: would avoid even CPU work on the engine goroutine, but `BuiltScene` and its audio/resource bindings assume engine-goroutine ownership and `sceneformat.Build` is fast once all file reads, image reads, atlas JSON parsing, and YAML decoding happen off-thread.
- **Add an explicit `onError func(error)` parameter to `SwitchWhenLoaded`**: simpler for single call sites, but diverges from the issue's 3-parameter signature and leaves `Manager.View` without reactive error/loading state. Keeping `OnLoadError`, `LoadingView`, `Loading()`, `LoadingGroup()`, and `LoadErr()` on `Manager` matches `Actions` and `KeepInputOnSwitch`.

## Consequences

- **Benefits**: game authors declare level resources once in `.scene.yaml`, load them off-thread with accurate progress and cancellation, switch cleanly with loading screens and transitions, reload the active scene in one call, and inspect scene dependencies from `game deps` for DLC/pack pipelines.
- **Costs**: `Group.Total()` increases once a scene's Phase 1 parse discovers its dependencies (progress remains monotonic via `computeProgress(true)`). `Dependencies` requires a `FileResolver` to discover transitive tileset/tilemap/material images; with a scene-only `SceneResolver`, only direct scene references are reported.
- **Verification**: covered by unit and `-race` tests across `pkg/sceneformat/deps_test.go`, `pkg/assets/scene_test.go`, `pkg/scene/switch_loaded_test.go`, `internal/gamecli/deps_test.go`, `internal/gamecli/completion_test.go`, `internal/gamecli/reference_test.go`, `internal/repocheck`, and `template/rpg2d/template/scene_file_test.go`.
