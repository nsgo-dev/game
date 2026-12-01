# Agent Note: Resource Copies, Library Cache Eviction, Asset Group Resource Loading, and Local Scene Materials

Status: implemented

## Problem

Shared YAML resources in `pkg/resource` and `pkg/sceneformat` had three lifecycle and mutability gaps:

1. **No per-object copies**: `resource.Library` returned one shared pointer per path and `sceneformat.Build` assigned that shared `*resource.Material` directly to `BuiltObject.Material`. Tweaking one enemy's material (hit flash, damage tint) or one body's physics material mutated every object sharing the file.
2. **Unbounded cache retention**: `Library.items` only grew for the lifetime of the session, and `assets.Group.Release` did not evict resources when a level unloaded.
3. **Synchronous locked loading**: `Library.Load` held `l.mu` across `fs.ReadFile` and `Parse`, serializing concurrent loads and forcing callers to bypass `Library` sharing with `Group.AddCustom` if they wanted background resource preloading in loading screens.

This builds on [plugin resource kinds and bus effects](../../implemented/architecture/2026-12-01-plugin-resource-kinds-and-bus-effects.md) (plugin-registered kinds must be clonable and loadable in groups the same way as built-in kinds) and [background scene loading](2026-12-01-scene-background-loading.md) (keeping `pkg/assets/group.go` free of direct `pkg/resource` imports so binaries that never call `AddResource` dead-code-eliminate it).

## Decision

### Deep cloning (`pkg/resource/clone.go`)

`resource.Clone` produces an independent deep copy with no shared slices, maps, or nested pointers while preserving `Header.UID` so asset-reference tools still identify the source file. Built-in kinds use explicit typed clone helpers (covering all pointer, slice, map, and `map[string]any` fields), and plugin-registered kinds registered via `resource.RegisterKind` fall back to a cycle-safe reflection deep copy (`cloneReflect`). Passing nil or a typed nil pointer returns the zero value of `T`.

### Cache lifetime and concurrent loads (`pkg/resource/library.go`)

Each cached entry in `Library.items` stores `{res Resource, refs int, direct bool}`:

- **Direct `Load` vs group `Retain`**:
  - A cache-miss `Library.Load(path)` inserts the entry with `direct: true, refs: 0`. A cache-hit `Library.Load(path)` returns the existing pointer without flipping `direct` to `true`, so runtime helpers such as `sceneformat.Build` reading a group-preloaded material do not pin it past `Group.Release`.
  - `Library.Retain(path)` increments `refs` on an already-loaded entry (no-op when unloaded or nil).
  - `Library.Release(path) bool` decrements `refs` when `refs > 0`; it evicts the entry and returns `true` only when `refs == 0 && !direct`, or when `refs == 0` on a directly loaded entry (releasing the direct hold). Thus a resource loaded directly stays cached even after groups retain and release it, until the game calls `Library.Release`, whereas a resource loaded solely through asset groups is evicted as soon as the last retaining group releases it.
  - `Library.Reload` re-checks that `path` still maps to the same pointer under the second lock before copying in place, so reloading a released path returns `(false, nil)` without mutating the old pointer, bumping `Revision`, or resurrecting the entry.
- **Lock-free I/O and singleflight deduplication**: `Library.Load` releases `l.mu` during `fs.ReadFile` and `Parse` and tracks per-path `inflightLoad` entries so concurrent loads of different paths run in parallel while concurrent loads of the same path parse once and share one pointer. A `defer` guard cleans up `inflight` and closes `done` if a custom `fs.FS` or plugin validator panics, preventing deadlocked waiters or wedged paths.

### Background resource loading in asset groups (`pkg/assets/resource.go`, `internal/resourcelib`)

- `Group.AddResource(name, path, lib)` attaches a `resourceHook` (`*groupResourceState`) to `g.resource`, mirroring `sceneHook` so `pkg/assets/group.go` does not import `pkg/resource`.
- `GroupResource` performs a typed lookup on the group's loaded resources (supporting built-in kinds, `resource.Resource`, and plugin-registered kinds).
- To keep `resource.Library`'s public API minimal, `internal/resourcelib` bridges `pkg/assets` to `Library`'s internal `readFile`, `retainExisting`, and `storeRetain` methods. When `path` is already cached in `lib`, `startResource` atomically retains it and completes asynchronously on the engine goroutine (with a `postWithCleanup` release guard); otherwise a worker goroutine reads bytes (from the group's reader with fallback to `lib`'s `fs.FS`) and calls `resource.Parse`, wrapping parse errors with `loaderr.WithFile` so file and line are preserved, then stores and retains the canonical pointer in `lib` on the engine goroutine. `Group.Release`, `Group.Reset`, spec replacement, budget failures, and manager disposal all release each retained path.

### Scene `localMaterial` and 3-way hot-reload merge (`pkg/sceneformat`)

- `ObjectDoc.LocalMaterial` (`yaml:"localMaterial,omitempty"`) and `ObjectOverride.LocalMaterial` (`*bool`) are validated on resolved whole objects (`localMaterial: true` requires `material`), resolved in `Resolve`, merged in `Merge`, and reflected in regenerated scene JSON schemas.
- During `sceneformat.Build`, when `od.LocalMaterial` is true, `bo.Material` receives a concrete deep copy (`cloneMaterialCopy(sharedMat)`) and `bo.syncLocalMat` closes over the shared `*resource.Material` pointer and a snapshot `baseMat` so `(*BuiltObject).syncMaterial` has no direct reference to `syncLocalMaterial` or `resource.Clone`; binaries that never call `sceneformat.Build` or `resource.Clone` dead-code-eliminate both `local_material.go` and `pkg/resource/clone.go`. Every object with a material (with or without a sprite) is registered in `built.materialed`.
- On `BuiltScene.SyncMaterials` (and `BuiltScene.Draw`), `syncLocalMaterial` checks `materialsEqual(src, base)` with zero allocations in the steady state; when `Library.Reload` has updated `src`, each scalar, pointer, `TextureMap` field, and `ShaderParams` map key is 3-way merged: fields unchanged on `local` (`local == base`) adopt `src`, while fields modified by game code (`local != base`) are kept, and `base` advances to `cloneMaterialCopy(src)`.

## Alternatives considered

- **Pure refcount without a `direct` flag (`Load` sets `refs = 0`, `Release` evicts when `refs <= 1`)**: simpler, but a single `Retain` + `Release` pair (for example a group temporarily referencing a directly loaded startup resource) would evict the directly loaded entry, breaking the rule that values loaded directly by `Load` stay until the game releases them.
- **Exporting `Library.Store` and `Library.FS` for `pkg/assets`**: avoids `internal/resourcelib`, but widens the public `pkg/resource` API with methods whose direct-vs-retained ownership semantics would be ambiguous for external callers.
- **Overwriting a local material wholesale on hot reload or skipping hot reload for local copies**: either clobbers runtime per-instance state (such as a hit flash) or forces artists to restart the scene to see material tweaks. Field-level 3-way merge against the last synced snapshot preserves local tweaks while applying artist edits live.

## Consequences

- **Benefits**: games can isolate per-instance resource mutations via `Clone` or `localMaterial: true`, reclaim unused resource memory on level transitions via `Library.Release` and `Group.Release`, and preload built-in or plugin resources off the engine goroutine with progress and `file:line` error reporting, all without inflating binaries that do not call `AddResource`.
- **Costs**: `BuiltObject` carries one extra closure field (`syncLocalMat`) for local-material hot-reload diffing, and `local_material.go` must be kept in sync when new fields are added to `resource.Material`. `Library.Load` on a cache hit intentionally does not promote a group-retained entry to `direct: true`; callers wanting a resource to outlive its group should call `Library.Retain`.
- **Verification**: covered by `-race` tests in `pkg/resource/clone_test.go`, `pkg/resource/library_lifecycle_test.go`, `pkg/assets/resource_test.go`, and `pkg/sceneformat/material_test.go`, plus `gameschema -check`, `apidiffcheck`, `changelog check`, `internal/repocheck`, and `verify-notes`.
