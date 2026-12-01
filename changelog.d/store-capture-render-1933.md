### Added

- `game/pkg/tooling/storecapture`: add deterministic fixed-step `Render(ctx, plan, out, opts...)` through `gamedebug.RecordMovie`, `ValidateCover`, `Plan.FilterShot`, and shared `Run(ctx, opts)` behind `go tool game capture` and the editor (#1933).
- `game/pkg/editor`: add the **Capture store media** action (`Editor.CaptureStoreMedia`) and store readiness warnings (`BuildReleaseSnapshot.StoreWarnings`) on the Build and Release screen (#1933).
- `skills/nsgo-game`: add `references/store-release.md` covering deterministic store capture and drafting listing/review copy from `game.yaml`, input bindings, and `changelog.d` (#1933).

### Changed

- `cmd/game`: `go tool game capture` now renders and validates store screenshots and covers through `storecapture.Run` (with `-check` to verify existing images without rendering), and `go tool game release` warns when store listing media are missing, out of sync with `store/capture.yaml`, still placeholders, or when `game.yaml`'s title is still a template default (#1933).
