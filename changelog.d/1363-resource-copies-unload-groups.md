### Added

- `game/pkg/resource`: added `Clone[T Resource](r T) T` to deep-copy any built-in or plugin-registered resource (preserving `Header.UID`), `Library.Retain(path)` and `Library.Release(path) bool` to evict unused resources from the cache, and lock-free parallel I/O with singleflight deduplication in `Library.Load` (#1363).
- `game/pkg/assets`: added `Group.AddResource(name, path, lib)` and `GroupResource[T resource.Resource](g, name)` to read and parse YAML resource files off the engine goroutine, share and retain them in a `resource.Library` on the engine goroutine, report progress and `file:line` parse errors, and release them with `Group.Release` (#1363).
- `game/pkg/sceneformat`: added `localMaterial` (`ObjectDoc.LocalMaterial` and `ObjectOverride.LocalMaterial`) so `Build` clones a material per object and `SyncMaterials` merges hot-reloaded changes into fields the object has not modified (#1363).
