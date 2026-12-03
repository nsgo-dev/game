### Added

- `game/cmd/game`: add `game migrate` (with `-in` and `-check`) to upgrade version 1 `game.yaml` files to version 2, moving `editor.plugins` entries into top-level `plugins:` with resolved Go module paths and dropping the removed `editor` section (#1274).
- `game/cmd/game`: add `game plugin add`, `remove`, `list`, and `sync` (with `-project` and `-check`) to manage Go module plugins in `game.yaml`, register `entries.cli` tools via `go get -tool`, and generate `plugins_gen.go` (`runtimePlugins`) and `editor_plugins_gen.go` (`//go:build gameeditor`, `editorPlugins`) (#1274).
- `game/cmd/game`: `game check` now verifies that generated plugin files (`plugins_gen.go` and `editor_plugins_gen.go`) match `game.yaml` and installed `plugin.yaml` manifests, reporting stale or missing files (#1274).

### Changed

- `game/project`: bump `game.yaml` to `version: 2` (`https://nsgo.games/schemas/game.v2.json`), replacing `editor.plugins` and the `editor` section with top-level `plugins:` (`[]project.Plugin{Name, Module}` with versions resolved solely by `go.mod`); `project.Parse` still reads version 1 files, upgrading them in memory (`editor.plugins` become `plugins:` entries in the project's own module, the `editor` section goes) so saving writes version 2, `project.IsVersion1` reports a version 1 file, and `game release` reads version 1 too; the project templates stay at version 1 until they are pinned to an engine that reads version 2 (#1274).
- `game/editor`: `SetPluginEnabled`, `projectPlugins`, `PluginProblems`, and `PluginVersion` now read and update top-level `plugins:` in `game.yaml`; toggling a plugin in Project Settings updates `game.yaml` without rebuilding or running `go get` (#1274).
- `game/tooling/library`: installing a pack with `plugins:` now requires each named plugin to already be listed under `game.yaml`'s `plugins:` (hinting `game plugin add <module>`) and leaves `game.yaml`'s `plugins:` list untouched on install and remove (#1274).
- `game/cmd/game`: `game generate editor` now writes `editor_plugins_gen.go` alongside `editor.go` so `editor.go` stays hand-editable while `game plugin sync` owns `var editorPlugins []editor.Plugin` (#1274).
