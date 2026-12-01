### Added

- `game/assets`: signed DLC catalog support (`Catalog`, `CatalogVersion`, `ParseCatalog`, `EncodeCatalog`, `SignCatalog`, `VerifyCatalog`, `CatalogStore`, `CoreCatalogStore`, `NewFileCatalogStore`, `NewMemoryCatalogStore`, `ErrCatalogRollback`, `PackUpdate`) with `DLCManager.FetchCatalog`, `CachedCatalog`, `Updates`, and `Prune` for Ed25519 catalog verification, monotonic serial rollback protection, offline starts from verified cache, pending download size reporting with resumable `.part` subtraction, and safe pruning of superseded packs (#1631).
- `game/pkg/tooling/dlc`: `game dlc build` now writes and signs `catalog.json` alongside `manifest.json` with auto-incrementing or `-serial`-pinned serial numbers, and `game dlc verify` verifies both `catalog.json` signatures and local archives (#1631).

### Changed

- `game/assets`: added `Keys() ([]string, error)` to the `PackCache` interface (implemented by `DirPackCache` and `MemoryPackCache`) so `DLCManager.Prune` can enumerate cached packs (#1631).
