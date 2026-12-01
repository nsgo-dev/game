### Added

- `game/assets`: add `WithSizes`, `WithRetry`, `Group.BytesLoaded`, `Group.BytesTotal`, `LoadingText`, `DefaultLoadingText`, and pacing options (`ShowDelay`, `MinDisplay`, `StallAfter`) on `LoadingScreen` and `LoadingScreenProps` (#1575).
- `game/pkg/tooling/manifest`: record file sizes in `Entry.Size` and emit a deterministic `Sizes` map (`map[string]int64`) alongside `All` (#1575).

### Changed

- `game/assets`: weight `Group.Progress` monotonically by expected byte sizes (from `WithSizes` or `RemoteManifest`, with count fallback for unsized items), retry transient network errors per item with exponential backoff, keep already-loaded items across non-budget group failures so retrying `Group.Load` loads only missing items, and upgrade the default `LoadingScreen` with delayed appearance, minimum display time, a `"Still loading…"` stall notice, localized copy, and classified error messages with **Retry** and **Details** buttons (#1575).
- `template/tap2d`: move `difficulty.yaml` from `//go:embed` into `resources/data/difficulty.yaml` and load it through an `assets.Manager` group and `assets.LoadingScreen` (#1575).
