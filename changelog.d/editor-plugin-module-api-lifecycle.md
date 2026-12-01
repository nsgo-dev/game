### Added

- `game/editor`: `editor.Plugin` now declares `Module`, `API` (`gameplugin.APIVersion`), optional `Engine` constraint, and `OnEnable`, `OnDisable`, and `Events` lifecycle hooks (`EventProjectOpened`, `EventSceneOpened`, `EventSceneSaved`, `EventSelectionChanged`, `EventPlayStarted`, `EventPlayStopped`, `EventProjectEdited`); `Editor.PluginVersion` reads module versions from `runtime/debug.ReadBuildInfo`, `Editor.PluginProblems` reports missing, API-mismatched, and engine-unsatisfied plugins, and `editorcmd.Options.RequirePlugins` refuses on any plugin problem (#1273).

### Changed

- `game/editor`: `Editor.RegisterPlugin` now requires `Plugin.API == gameplugin.APIVersion`, validates `Plugin.Module` and `Plugin.Engine` (checking the linked `github.com/nsgo-dev/game` version and skipping with a status note on `"(devel)"` builds), and `Editor.MissingPlugins` is a thin wrapper over `Editor.PluginProblems` filtered to `PluginProblemMissing` (#1273).
