# Agent Note: Editor plugin context menu actions across objects, components, files, layers, and MCP

Status: implemented

## Problem

Editor plugins could register docked panels, inspectors, field drawers, viewport tools, 3D gizmos, palette/menu commands, and MCP `AgentTools` ([editor-plugin-agent-tools-1276](2026-12-01-editor-plugin-agent-tools-1276.md)), yet all four editor context menus (objects, layers, files, and inspector component sections, where components had only an inline Remove button and no menu) never consulted plugins. Because `pkg/editor/editormcp` imports `pkg/editor`, plugin context actions also needed a pure `pkg/editor` declaration that exposes target-aware MCP tools (`plugin.<plugin>.<id>`) with `editormcp`'s selection/turn-pinning, object-hold, and permission guarantees.

## Decision

Add `ContextTarget` (`TargetObject`, `TargetComponent`, `TargetFile`, `TargetLayer`), `ContextRef`, `ContextAction`, and `Plugin.ContextActions` in `pkg/editor`, render active plugins' actions across all four context menus, and project each action into `editormcp.Server` through the `#1276` plugin lifecycle hook:

- **Validation and uniqueness in `pkg/editor/plugin.go`**:
  - `Editor.RegisterPlugin` validates every `ContextAction` for non-empty/no-space/no-control `ID`, non-empty `Label` or `LabelKey`, `Target.Valid()`, `Action.Valid()`, non-nil `Run`, and valid full MCP tool name `plugin.<plugin>.<id>`.
  - `ID` must be unique across all `PluginCommand.ID`, `AgentTool.Name`, and `ContextAction.ID` values in the plugin, and `plugin.<plugin>.<id>` must not collide with any already-registered plugin tool across plugins.
- **Four menus, grouping, and built-in guards**:
  - `pluginContextMenuItems` appends active plugins' matching actions in `editor.plugins` order after built-in items, separated per plugin and grouped into `ui.Submenu` entries by localized `Group`/`GroupKey`. Items whose `Applies(ed, ref)` returns `false` are omitted; plugins with zero applicable items add no separator.
  - Non-read actions (`Action != AgentRead`) are disabled by `structOff` (`Playing || SketchHold || AgentTouching || isForeign`) in the object and component menus, and by `Playing` in the Layers and Files menus; `AgentRead` actions stay enabled. Errors from `Run` go through `Editor.report`.
  - `objectContextMenuDigest` includes `pluginContextMenuDigest(TargetObject, ref)` so toggling a plugin rebuilds an already-open object menu while unrelated 60 Hz ticks do not remount it. Files, Layers, and component menus mount `pluginContextMenuNodes`, a `core.Node` whose `core.NewMemo` keys on `pluginContextMenuDigest` inside the popup scope (zero work while menus are closed, reactive updates while open).
  - Inspector component sections (`pkg/editor/inspector.go`, `pkg/editor/inspector_scrub.go`) keep the quick `inspector-comp-<component>-remove` button and add both a kebab `ui.Menu` (`inspector-comp-<component>-menu`) and header right-click `ui.ContextMenu` (`inspector-comp-<component>-context`) hosting built-in Remove (`inspector-comp-<component>-menu-remove`) plus `TargetComponent` plugin items.
- **Target-aware MCP projection in `pkg/editor/editormcp/plugins.go`**:
  - `Editor.PluginContextActions(pluginName)` returns active actions with resolved `Label` and `Group`; `editormcp.Server` registers `plugin.<plugin>.<id>` in `registerPluginTools` alongside `PluginAgentTools`, inheriting `#1276` lifecycle sync, `tools/list_changed`, `DefaultOff`/`Destructive` for `AgentDelete`, and per-plugin `RegisterAutomation` child scopes.
  - `TargetObject` and `TargetComponent` (requiring `component`) default `id` to `SelectedID` when `Action == AgentRead` and use `Call.resolveObjectTarget` + `acquireObjectHolds` when mutating (`Action != AgentRead`), matching `object_*` tools ([editor-mcp-edit-target](../bug-fix/2026-11-28-editor-mcp-edit-target.md)) so live selection cannot redirect an agent write outside a turn. `TargetFile` defaults `path` to `SelectedFile` and supplies a `ResolvePermissionFileTarget` extractor so `permissions.yaml` and You-only guards apply even when `path` is omitted; `TargetLayer` defaults `layer` to `ActiveLayer` and holds `layer:<name>` on writes. Every MCP invocation re-checks `Applies(ed, ref)` before calling `Run`.
- **Reference example**:
  - `examples/fieldmedic/healthplugin` adds `"Heal"` (`TargetObject`, `Action: AgentEdit`, `plugin.health.heal`) on objects with a `health` component, delegating to `Heal(ed, id)` via `SetComponentField` in one undoable step.

## Alternatives considered

### Fold `ContextAction` MCP tools inside `Editor.PluginAgentTools`

Wrapping `ContextAction` inside `Editor.PluginAgentTools` avoids adding `Editor.PluginContextActions` and touching `editormcp.Server.registerPluginTools`. Rejected because `pkg/editor` cannot reference `editormcp.Call.resolveObjectTarget`, `acquireObjectHolds`, `sketchHoldEditError`, `captureTaskBeforeYAML`, or `openSceneTarget`, so a wrapper in `pkg/editor` would either drop parallel object holds and pinned-turn target resolution or duplicate `editormcp`'s target/permission machinery across packages.

### Replace the inspector component Remove button with the kebab menu

Removing `inspector-comp-<component>-remove` leaves a single button per component header. Rejected because existing inspector UX and tests rely on one-click `inspector-comp-<component>-remove` removal; keeping Remove beside the kebab button and header right-click preserves single-click removal while giving `TargetComponent` actions a clean menu host.

## Consequences

- **Benefits**: Plugins extend all four editor context menus and expose matching target-validated MCP tools without importing `editormcp`; `Applies`, `Group` submenus, `Danger` styling, localization, undoability, permissions, You-only protection, and live plugin toggling work uniformly across UI and MCP.
- **Costs**: `pkg/editor` adds `ContextTarget`, `ContextRef`, `ContextAction`, `Plugin.ContextActions`, `Editor.PluginContextActions`, and `inspector-comp-<component>-menu` / `-context` headers with two new locale keys (`inspector.componentMenu`, `inspector.removeComponentMenu`); `TargetComponent` MCP calls require `component` explicitly because the editor has no persistent active-component selection.
