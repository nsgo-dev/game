# Agent Note: Editor plugin asset importers, previews, and import sidecar v2

Status: implemented

## Problem

The editor recognized only a fixed set of built-in asset kinds (images, audio, fonts, glTF) and drew a fixed set of thumbnail previews, while `importsettings.File` rejected any section outside `image`, `audio`, `font`, `model`, and `credit`. Adding support for community formats (such as skeletal animation exports, Ink scripts, or custom CSV/YAML data) required editing the engine repository, and `go tool game assets` rejected any sidecar whose asset no built-in `game.yaml` target read.

## Decision

Extend `editor.Plugin`, `pkg/importsettings`, and `pkg/tooling/assetbuild` to support plugin-owned asset importers and previews while keeping version 1 sidecars unchanged and enforcing the repository's plain-text/media and project-confinement rules. Related notes: [editor-plugin-contract-lifecycle-1273](../../implemented/architecture/2026-12-01-editor-plugin-contract-lifecycle-1273.md) and [editor-import-settings](2026-11-25-editor-import-settings.md).

### Sidecar v2 format (`pkg/importsettings`)

- `importsettings.MinVersion = 1` and `importsettings.CurrentVersion = 2`. Version 1 sidecars (`SchemaURL = https://nsgo.games/schemas/import.v1.json`) omit `plugin` and encode byte-for-byte identically to before; `Validate` refuses `plugin:` in a version 1 file.
- Version 2 (`SchemaURLV2 = https://nsgo.games/schemas/import.v2.json`, `SchemaCommentFor`) adds the optional `Plugin *Plugin` section (`importer: "<plugin>.<id>"` and `settings: map[string]any`), mutually exclusive with `image`, `audio`, `font`, and `model`, and combinable with `credit`.
- `Plugin.Settings` refuses `nil`, `NaN`/`Inf`, non-string map keys, YAML timestamps (`time.Time`), and nesting beyond depth 32; `Encode` wraps whole-number floats (`2.0`) so `Parse` reads them back as `float64` rather than `int`, preserving lossless round-trip and deterministic sorted-key YAML output.
- `Editor.EditAssetImportSettings` upgrades `File.Version` to 2 only when `Plugin != nil`, keeping all built-in image/audio/font/model/credit-only sidecars at version 1.

### Plugin importer and preview contract (`pkg/editor`)

- `Plugin.Importers` (`[]AssetImporter`) and `Plugin.Previews` (`[]AssetPreview`) are active only while the plugin is enabled. Extension matching uses lower-case suffix matching with leading dots (supporting multi-dot suffixes like `.skel.json` and `.ward.csv`) and prefers the longest matching suffix.
- `Editor.AssetImportKind`, `Editor.classifyAssetPath`, and `assetThumbnailCanvas` consult enabled plugins before the built-in switch. `AssetPreview.Draw` returning `false` falls back to the built-in thumbnail preview.
- Extension conflicts between two enabled plugins are checked separately for importers and previews during `syncPluginLifecycle()` (so an importer-only plugin and a preview-only plugin can share an extension). A conflicting plugin is not enabled (`OnEnable` is not called), is recorded as `PluginProblemExtensionConflict` (`ConflictExtension`, `ConflictWith`) in `Editor.PluginProblems()`, and clears automatically if the earlier claiming plugin is disabled.
- `AssetImporter.Settings` (`[]sceneformat.Field`) is validated at `RegisterPlugin` time via a per-importer `sceneformat.ComponentRegistry`. `SetPluginImportSetting` and `RunAssetImporter` validate against that schema; when the owning plugin is missing or disabled, `Editor.AssetImportKind` still recognizes the `plugin:` sidecar so the import inspector opens read-only, displays the required plugin, disables **Reimport**, and preserves the `plugin:` section verbatim across credit edits.
- `RunAssetImporter` opens an `*os.Root` confined to the project directory (`ImportInput.Root`) and validates every path returned in `ImportResult.Outputs`: each must be a clean slash-separated relative path (`fs.ValidPath`, no `..`, not a sidecar), exist as a regular file inside `Root`, and either use an allowed binary media extension or pass a non-refused plain-text UTF-8 check without NUL bytes.

- `ReimportAsset` on a plugin-owned asset resolves the importer, settings, and source file on the UI goroutine (`preparePluginImport`), then calls `Import` on a background goroutine under the same `assetBuild` run state as `startAssetsBuild`, so a slow importer no longer freezes the editor, a second **Reimport** or **Build Assets** returns `ErrAssetsBuilding`, and `CancelAssetsBuild` cancels the importer's context. Refresh, Output entries, and `ReloadAssets` run back on the UI goroutine. `RunAssetImporter` stays synchronous on the caller's goroutine for tests and tools.
- `RegisterPlugin` refuses importer setting kinds other than bool, int, float, string, and `[]string`, because the import inspector has controls only for those; geometry kinds (`FieldPoint`, `FieldRect`, `FieldCircle`, `FieldPointList`, `FieldPolygon`) previously fell into a string input that could never be submitted.
- `RegisterPlugin` refuses importer extensions whose last suffix is a built-in image, audio, font, or model extension (such as `.png` or `.hero.gltf`). `go tool game assets` treats a file as plugin-owned only once its sidecar has a `plugin:` section, while the editor classifies by enabled importer extensions, so a plugin claiming `.png` would make the two disagree and take the asset off the built-in route. Previews may still claim built-in extensions, since they change only the thumbnail.

### Headless asset builds (`pkg/tooling/assetbuild`, `internal/gamecli`, `pkg/editor/editorcmd`)

- `assetbuild.Builder.Build` scans the project for valid `plugin:` sidecars whose exact-case source file exists beside them, excludes them from atlas directory scans and orphan-sidecar errors, leaves their source files untouched, and returns them sorted in `Report.PluginSources`. Both `go tool game assets` and `editorcmd -assets` print `plugin <importer> <path>` lines cleanly without failing.

## Alternatives considered

- **Bumping every new sidecar to `version: 2` unconditionally**: Simpler version handling in `Encode`, but would churn every existing `*.import.yaml` sidecar (and committed placeholder pack files) on the next edit or generation. Rejected so version 1 sidecars stay byte-for-byte unchanged unless a `plugin` section is present.
- **Resolving extension conflicts by "first plugin in `editor.plugins` wins"**: Matches how component inspectors and 3D gizmos resolve duplicates, but silently shadows an asset importer or preview without telling the author which plugin owns a file extension. Rejected in favor of failing enablement with `PluginProblemExtensionConflict` so conflicts surface alongside missing plugins.
- **Letting importers claim built-in extensions and treating a file as plugin-owned only once its sidecar names the plugin**: Would let a plugin replace the PNG pipeline per file, but until a setting is written the editor and `go tool game assets` would still disagree, and nothing in the inspector tells the author which path a file takes. Rejected for the conservative rule that built-in formats always stay built-in; it can be relaxed later without breaking any sidecar.
- **Running plugin importers inside `go tool game assets`**: Would make CLI builds execute plugin code directly, but `go tool game assets` does not link project-specific plugins and adding plugin linking there would duplicate `cmd/editor`. Rejected so `game assets` leaves plugin-owned sources alone and reports them cleanly.

## Consequences

- **Benefits**: Projects and third-party editor plugins can add custom source formats, typed import settings, and custom drawer thumbnails without modifying the engine repository; version 1 sidecars and schemas remain unchanged; plugin outputs are confined to the project root and constrained to plain-text or binary media formats; Field Medic's `healthplugin` ships a tested `.ward.csv` importer and preview as a working reference.
- **Costs**: Maintainers updating `importsettings.File` must keep `importV1Field` in `tools/gameschema/main.go` aligned so version 2-only fields stay out of `import.v1.json`; projects that want CI verification of plugin-imported outputs must commit the generated plain-text/media outputs (which is also the intended review workflow).
