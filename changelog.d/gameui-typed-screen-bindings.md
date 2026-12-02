### Changed

- `game/gameui`: `BuildScreen` now returns a `*loaderr.Error` listing the valid IDs when `ScreenBuildOptions.OnClick`, `OnChange`, `OnToggle`, or `OnSubmit` contains a key that names no matching node or a node whose type does not accept that callback; set `ScreenBuildOptions.IgnoreUnknownCallbacks` to opt out when sharing one callback map across screens (#1345).

### Added

- `game`, `game/tooling/assetcheck`: add `game generate screen <path.screen.yaml>` to generate deterministic, `gofmt`-formatted typed screen structs (`<Name>Screen`, `<Name>Callbacks`, and `Build<Name>Screen`), and extend `game check` (`assetcheck.Check`) to report generated screen binding files that are stale against or missing their source `*.screen.yaml` file (#1345).
