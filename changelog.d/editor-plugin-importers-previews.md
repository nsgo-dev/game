### Added

- `game/pkg/editor`: editor plugins can contribute custom `AssetImporter` and `AssetPreview` extensions (`Plugin.Importers`, `Plugin.Previews`), consulted before the built-in switch for import kind detection, asset drawer classification, import inspector controls, and thumbnail previews, with enable-time extension conflict reporting (`PluginProblemExtensionConflict`), project-root output confinement (`os.Root`), missing-plugin sidecar preservation, a cancellable `ReimportAsset` that runs the importer off the UI goroutine, and registration refusing built-in image/audio/font/model extensions and non-scalar import settings (#1279).
- `game/pkg/tooling/assetbuild`, `game/cmd/game`: `go tool game assets` leaves plugin-owned source assets untouched and lists them in `Report.PluginSources` (`plugin <importer> <path>`) instead of failing (#1279).

### Changed

- `game/pkg/importsettings`: `CurrentVersion` is now `2` (with `MinVersion = 1` and schema `import.v2.json`) to support the optional `plugin` sidecar section while keeping version 1 sidecars byte-for-byte unchanged (#1279).
- `game/pkg/editor`: `AssetImportInfo` adds plugin importer metadata (`PluginSettingsSchema []sceneformat.Field`, making the struct no longer comparable) to support typed plugin import inspector settings (#1279).
