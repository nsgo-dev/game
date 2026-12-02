### Added

- `game/pkg/assets/remote`: new subpackage holding remote loose asset delivery (`With`, `Options`, `Manifest`, `Entry`, `DirCache`, `MemoryCache`, `CacheOf`) and signed DLC pack management (`DLCManager`, `DLCOptions`, `Catalog`, `PackCache`, `CatalogStore`) so games that load only bundled assets do not link `net/http` or `crypto/tls` (#2914).
- `game/pkg/assets`: added `RemoteLoader`, `WithRemoteLoader`, `Manager.RemoteLoader`, `Manager.Context`, `Manager.Post`, `Group.MountFS`, and the `MemoryTracker` interface so remote loaders and debug memory trackers attach without pulling `net/http`, `crypto/tls`, or `pkg/tooling/gamedebug` into core `pkg/assets` (#2914).
- `game/pkg/online/liveops/consent`: extracted network-free privacy consent management (`Consent`, `Purpose`, `Regime`, `ConsentRecord`) shared by `game/pkg/online/liveops` (via type aliases) and `game/pkg/gameui` so UI, scene, and asset packages no longer transitively link `net/http` or `crypto/tls` (#2914).

### Changed

- `game/pkg/assets`: moved remote loose asset delivery (`WithRemote`, `RemoteOptions`, `RemoteManifest`, `RemoteEntry`, `RemoteCache`, `DirRemoteCache`, `MemoryRemoteCache`, `HashedPath`, `RemoteURL`) and DLC management (`DLCManager`, `DLCOptions`, `PackSpec`, `PackManifest`, `PackCache`, `Catalog`, `CatalogStore`, and pack sentinel errors) to `game/pkg/assets/remote`; changed `WithMemoryTracker` to accept the `assets.MemoryTracker` interface (implemented directly by `*gamedebug.MemoryTracker`) (#2914).
- `game/pkg/tooling/dlc`: updated `BuildResult.Spec` and `BuildResult.Catalog` to reference `game/pkg/assets/remote` types (#2914).
- `game/pkg/tooling/gamedebug`: added `MemoryTracker.TrackAsset` to implement `assets.MemoryTracker` (#2914).
