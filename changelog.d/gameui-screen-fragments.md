### Added

- `pkg/gameui`: screen format version 2 (`https://nsgo.games/schemas/screen.v2.json`) lets any `*.screen.yaml` file instance another screen fragment via `screen:` with per-use `overrides:` on non-structural fields, expanded by `ResolveScreen(doc, fsys)` into prefixed `<instanceID>/<nodeID>` node IDs for `BuildScreen`, `CheckScreen`, `OnClick`, and `animations:` (#1343).
- `pkg/tooling/assetcheck`, `pkg/tooling/refs`, `game mv`: `game check` refuses fragment cycles, missing fragment files, unknown override IDs, and incompatible override fields with file and line; `refs` and `game mv` follow `screen:` paths, override sprite layers, and override localization keys (`game mv -text-key`) (#1343).
- `pkg/editor`: the HUD Layout view displays instanced fragment nodes read-only with lock badges while keeping per-use overrides editable with live multi-size preview and Undo/Redo, without flattening the screen or modifying the shared fragment file (#1343).

### Changed

- `game/pkg/gameui`: `ScreenFormatVersion` is now `2` (version 1 screens continue to load and round-trip unchanged via `ScreenMinVersion = 1`), and `/` is reserved in authored `*.screen.yaml` node IDs for `ResolveScreen` fragment prefixes (#1343).
