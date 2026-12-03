# Agent Note: Editor plugin module identity, API/engine checks, and lifecycle contract

Status: implemented

## Problem

`editor.Plugin` previously carried only UI extension lists (`Panels`, `Inspectors`, `Tools`, `Gizmos3D`, `Overlays`, `Commands`, `Catalog`, `LocaleYAML`) with no module path, API version check, or engine version constraint, and no lifecycle or event callbacks. Once editor plugins are linked from external Go modules, an engine upgrade can link an incompatible plugin silently, and plugins that maintain caches, watchers, or external tool bridges had no hook to start or tear down state when turned on, turned off, or closed.

## Decision

Extend `editor.Plugin` with module identity, compatibility checks, lifecycle transitions, and editor event delivery aligned with [runtime-plugin-contract](2026-11-27-runtime-plugin-contract.md) and [internal-semver-constraints](2026-11-27-internal-semver-constraints.md):

- **Identity and build-derived versions**: `Plugin.Module` (validated with `manifest.ValidateModulePath` when non-empty) names the plugin's Go module; there is deliberately no `Version` field. `Editor.PluginVersion(name)` reads the resolved module version from `runtime/debug.ReadBuildInfo` (via `gameplugin.ModuleVersion`), returning `"(devel)"` for a local build or unversioned `replace` directive.
- **API and engine compatibility checks**: `Editor.RegisterPlugin` requires `Plugin.API == gameplugin.APIVersion` (returning `ErrPluginAPIMismatch` otherwise) and parses any non-empty `Plugin.Engine` constraint with `internal/semver` (refusing malformed syntax even on `"(devel)"` builds). Against a versioned `github.com/nsgo-dev/game` dependency, an unsatisfied constraint fails with `ErrPluginEngineUnsatisfied`; on a `"(devel)"` or empty engine build, the version comparison is skipped with a status note on `Editor.Status`.
- **Recorded compatibility problems (`PluginProblems`)**: When `RegisterPlugin` rejects a plugin for `ErrPluginAPIMismatch` or `ErrPluginEngineUnsatisfied`, the plugin is not registered into `Editor.plugins`, but the `PluginProblem` is recorded by name on `Editor`. `Editor.PluginProblems()` iterates `projectPlugins()` in project order and reports `PluginProblemMissing`, `PluginProblemAPIMismatch`, and `PluginProblemEngineUnsatisfied`. `Editor.MissingPlugins()` is a thin wrapper over `PluginProblems()` filtered to `PluginProblemMissing`. `editorcmd.New` tolerates `ErrPluginAPIMismatch` and `ErrPluginEngineUnsatisfied` during option registration so `editorcmd.Run` can inspect `Editor.PluginProblems()` after `Open`, refusing on any problem when `Options.RequirePlugins` is true and still opening the editor with status diagnostics when false.
- **Lifecycle order and transition boundaries**: `Editor` tracks the currently enabled plugin set (`enabledPlugins` / `enabledPluginSet`) and reconciles it after every project transition (`OpenProject`, `OpenProjectScene`, `EditProject`/`SetPluginEnabled` including `Undo` and `Redo`, `RegisterPlugin` with an already-open project, pack installs/removals, project reloads/restores, `LoadDemo`, `Close`, and `EditorView` `cx.Cleanup`).
  - Plugins turning off receive `OnDisable` in **reverse project order** after being removed from `enabledPluginSet`, guaranteeing `OnDisable` fires at most once per enablement even across repeated `Close()` / `EditorView` cleanup calls.
  - Plugins turning on receive `OnEnable` in **project order**, firing exactly once per transition. Reopening a project (even at the same path) disables all active plugins first and clears per-session disable errors before enabling the newly opened project's plugins.
  - Returning a non-nil error from `OnEnable` records the plugin in `sessionDisabledPlugins` (excluding it from `ActivePlugins()`, `PluginEnabled()`, UI docks, tools, commands, and `Events` without firing `OnDisable`), leaves `game.yaml` unmodified (`ProjectDirty()` unchanged), and reports the error in `Editor.Status`. Removing the plugin from `projectPlugins()` or reopening a project clears its session-disable entry so a later enable retries `OnEnable`.
- **Non-blocking event delivery**: Active plugins receive `Events(ed, ev)` on the editor goroutine in project order after each state change and `notify()` completes: `EventProjectOpened`, `EventSceneOpened` (`Scene` set to project-relative path), `EventSceneSaved` (`Scene` set to project-relative path), `EventSelectionChanged`, `EventPlayStarted`, `EventPlayStopped`, and `EventProjectEdited`.
- **Project plugin list integration**: All active/problem/lifecycle queries read through `Editor.projectPlugins()`, which reads top-level `plugins:` in `game.yaml` v2 (see [game-yaml-v2-and-plugin-sync](2026-12-01-game-yaml-v2-and-plugin-sync.md)).

## Alternatives considered

- **Allowing `API == 0` as a legacy default in `RegisterPlugin`**: Would avoid updating existing `editor.Plugin` literals, but would let unversioned third-party plugins bypass the API contract silently after a breaking API bump. Rejected because `pkg/editor` is experimental and enforcing `API == gameplugin.APIVersion` matches `gameplugin.Install`.
- **Failing `editorcmd.New` immediately on `ErrPluginAPIMismatch` / `ErrPluginEngineUnsatisfied`**: Simpler in `editorcmd.New`, but prevents `editorcmd.Run` with `RequirePlugins: false` from starting with visible `PluginProblems()` diagnostics and makes `RequirePlugins` dead code for API/engine problems. Rejected so `RequirePlugins` consistently gates all three `PluginProblemKind` values.
- **Keeping `OnEnable` / `OnDisable` active across reopening the same project**: Would skip teardown/setup when `projectPlugins()` names do not change between two `OpenProject` calls, leaving plugins holding stale caches or watchers bound to the previous project state. Rejected so reopening a project always gives plugins a clean disable/enable cycle.

## Consequences

- **Benefits**: Incompatible editor plugins fail loudly with structured `PluginProblems()` diagnostics instead of misbehaving silently; plugins can reliably own caches, watchers, and background bridges with deterministic startup/shutdown ordering; `examples/fieldmedic/healthplugin` declares `Module` and `API` in sync with `health.Plugin()`.
- **Costs**: Every `editor.Plugin` literal must now set `API: gameplugin.APIVersion`; plugins implementing `Events` must avoid blocking the editor goroutine.
- **Related**: build hooks run for the plugins this lifecycle turns on, in the same `plugins:` order ([plugin-build-hooks-1281](2026-12-03-plugin-build-hooks-1281.md)).
