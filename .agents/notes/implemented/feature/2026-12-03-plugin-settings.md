# Agent Note: Per-plugin settings in `game.yaml` and plugin settings pages

Status: implemented

## Problem

A plugin listed under `plugins:` in `game.yaml` could be turned on or off, but it had nowhere to keep per-project options such as a tile size, an API endpoint or a lint level. `game.yaml` is decoded with unknown fields refused, Project Settings had a closed set of sections, and Settings search used hard-coded words, so a plugin either hard-coded its options or invented a side file with no schema, which breaks the repository's rule that every file an author edits is reviewable text with a documented schema.

## Decision

Settings live on the plugin's own `plugins:` entry, which [game-yaml-v2-and-plugin-sync](../architecture/2026-12-01-game-yaml-v2-and-plugin-sync.md) introduced, so a plugin's identity, module and settings stay in one place:

```yaml
plugins:
  - name: healthkit
    module: example.com/healthkit
    settings:
      maxHP: 120
      showWardOverlay: true
```

- **Format (`pkg/project`)**: `project.Plugin.Settings` is an opaque `map[string]any`. `validatePlugins` refuses an empty key and any value YAML would not write back unchanged: only nil, bool, int, int64, uint64, float64, string, `[]any` and `map[string]any` of them are accepted, with the offending path (`plugins[0].settings.zone.a[0]`) in the `loaderr.Error`. `Plugin.MarshalYAML` writes `name`, `module`, then `settings` with every mapping's keys in strict byte order through the same `encodeSortedYAMLValue` `CustomEffect.Params` uses, so output is deterministic and a load and save round trip changes nothing. `File.Clone` deep-copies settings, and `File.PluginSettings(name)` returns a copy of the stored keys (nil when none) for runtime code that runs without the editor.
- **No version bump**: `settings` joins the version 2 format, because version 2 has not shipped in a release yet (`changelog.d/1274-game-plugin-cli.md` is still a fragment); `game.v2.json` gains `settings` as an object with any properties.
- **Schema of a plugin's settings (`pkg/editor`)**: `editor.Plugin.Settings *PluginSettings` declares `Fields []sceneformat.Field` (kinds limited to bool, int, float, string, `[]string` and color, which YAML holds as plain values), `Title`/`TitleKey`, an optional `View(cx, ed, rev)` and search `Keywords`. `RegisterPlugin` checks the fields by registering them as one `sceneformat.ComponentType` named after the plugin in a private `ComponentRegistry` kept on the plugin, so ranges, enums, steps and defaults follow exactly the rules component fields follow, and `CheckField` normalizes values.
- **Only set keys are stored**: `PluginSetting` fills a field's default in memory; `SetPluginSetting` checks a value against its field and stores the normalized value (a `[]string` as `[]any`), and `ResetPluginSetting` deletes the key, clearing `settings` when it empties. Both go through `EditProject`, so they are undoable and `SaveProject` writes them. Setting the stored value again records no step.
- **Invalid stored settings**: `PluginSettingsError` checks a registered plugin's stored settings in key order (an undeclared key, a wrong kind or an out-of-range value, or any settings at all for a plugin that declares none) and locates the field in `game.yaml` as it is on disk with `loaderr.Locate`, falling back to the canonical encoding when the file cannot be read. `syncPluginLifecycle` treats such an error like a failing `OnEnable`: the plugin stays off for the session, the status bar shows the located error, and `game.yaml` is left as written. Settings are never rewritten to make them valid.
- **Missing plugins**: the editor never checks or changes the settings of a plugin it lacks; they survive every edit and save verbatim (as values, with keys re-sorted on save) and its page shows the entry read-only.
- **Project Settings**: a plugin's page is the section `ProjectPluginSettingsSection(name)` (`"plugin:<name>"`), which `SetProjectSettingsSection` accepts only for names in `PluginSettingsPages` (listed plugins that are registered with settings or whose entry holds settings), and `ProjectSettingsSection` falls back to the Plugins section when the page is gone. A generated page has one row per field (`project-settings-plugin-setting-<plugin>-<field>`), reusing the inspector's `registeredFieldControlFor` except for free text and colors, which commit on submit or blur instead of on every keystroke, and a reset button while the key is set.
- **Search**: the Project page matches a query when any plugin page's name, title, `Keywords` or field names and docs match, and submitting the search opens that plugin's page.

## Alternatives considered

- **A separate `editor.pluginSettings` map in `game.yaml`**: keeps `project.Plugin` a plain `{name, module}` pair. Rejected because version 2 removed the `editor` section, and a second map keyed by plugin name can drift from `plugins:` (a removed plugin leaves orphaned settings, a renamed one loses them).
- **Settings files beside `game.yaml`, one per plugin**: lets each plugin own its schema version. Rejected because it multiplies files an author must review and keep in sync, and a game would have to discover and load them at runtime.
- **Refusing to open a project whose settings are invalid**: matches how `project.Parse` refuses other invalid fields. Rejected because the check depends on which plugins the editor binary has, so the same `game.yaml` would open in one editor and not another; keeping the plugin off with a located error matches the existing `OnEnable` failure path and lets the author keep working.
- **`PluginSettings.View(cx, ed)` without `rev`, as the issue sketched**: rejected for consistency with `Panel.View` and `Inspector.View`, whose views follow editor state through `rev`.
- **A new `sceneformat` API to validate a bare field list**: would avoid registering a one-type registry per plugin. Rejected as unnecessary surface: `ComponentRegistry` already normalizes defaults and checks values with the exact rules wanted.

## Consequences

- **Benefits**: a plugin's options are versioned with the project in reviewable YAML, checked with the same field rules as components, editable and undoable in Project Settings, searchable, and readable at runtime through `File.PluginSettings` without the editor.
- **Costs**: turning a plugin off removes its `plugins:` entry and with it its settings (Undo restores them); `game plugin remove` drops them likewise. `PluginSettingsError` reads `game.yaml` from disk to locate an error, so after unsaved in-memory edits the line can be stale (only settings that came from disk can be invalid). Runtime code applies a plugin's defaults itself, since `pkg/project` does not know the fields. Settings values with YAML tags other than the plain ones (such as `!!timestamp`) are refused.
- **Verification**: `pkg/project/plugin_settings_test.go` covers sorted deterministic encoding, round trips, the accessor's copy and validation paths; `pkg/editor/plugin_settings_test.go` covers defaults, set, reset, undo and redo, refused edits, playing and no-project errors, located errors for unknown and out-of-range values that keep the plugin off, verbatim preservation for a missing plugin, registration checks, and the Project Settings tabs, generated rows, read-only YAML and search.
