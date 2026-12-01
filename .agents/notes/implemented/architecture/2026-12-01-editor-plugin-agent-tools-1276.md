# Agent Note: Editor plugin agent tools naming, lifecycle sync, and permission contract

Status: implemented

## Problem

`editormcp.Server` exposes editor actions to coding agents over MCP and gates every non-read tool call against `permissions.yaml` ([editor-mcp-server](2026-11-25-editor-mcp-server.md), [editor-mcp-permissions](../feature/2026-11-26-editor-mcp-permissions.md)), but `editor.Plugin` had no way to contribute tools. Because `pkg/editor/editormcp` imports `pkg/editor`, `editor.Plugin` cannot reference `editormcp.Tool`, and `editor.PermissionAction` has no read tier. Without a plugin tool contract, plugin commands and workflows stayed invisible to agents unless authors forked `cmd/editor` to call `Server.AddTool` manually without lifecycle cleanup or `nsgo mcp` automation sync.

## Decision

Define a pure `pkg/editor` plugin tool contract and have `editormcp.Server` own synchronization across MCP sessions, Settings › Tools, permissions, and automation scopes:

- **Naming and declaration in `pkg/editor`**:
  - `AgentAction` (`AgentRead`, `AgentEdit`, `AgentCreate`, `AgentDelete`, `AgentRun`, `AgentCode`) mirrors `editormcp.Action` without creating an import cycle.
  - `AgentTool` (`Name`, `Title`, `Description`, `InputSchema`, `Action`, `Run func(*Editor, json.RawMessage) (AgentResult, error)`) and `Plugin.AgentTools` declare explicit plugin tools served as `plugin.<plugin>.<name>`.
  - `PluginCommand.Action` optionally exposes a command as a zero-argument MCP tool served as `plugin.<plugin>.<id>` that refuses unexpected arguments and checks `PluginCommand.Enabled` before running `Run`. Commands with an empty `Action` get no MCP tool and retain their existing command ID character rules.
  - `Editor.RegisterPlugin` validates every `AgentTool` and every `PluginCommand` with non-empty `Action` upfront: the suffix and full `plugin.<plugin>.<name>` name must pass `editormcp`'s tool name rule (1–128 letters, digits, `_`, `-`, `.`), `Action` must be valid, `Run` must be non-nil, any non-empty `InputSchema` must be a JSON Schema object with `"type": "object"`, and full names must be unique across a plugin's tools/commands and across all registered plugins.
- **Lifecycle sync owned by `editormcp.Server`**:
  - `Editor.SubscribePluginLifecycle(fn func(name string, enabled bool))` fires on the editor goroutine from `syncPluginLifecycle` and `disableAllPlugins` (off before `OnDisable` in reverse order, on after `OnEnable` succeeds in project order, never firing when `OnEnable` returns an error; see [editor-plugin-contract-lifecycle-1273](2026-12-01-editor-plugin-contract-lifecycle-1273.md)).
  - Every `editormcp.New` server registers tools for already-active plugins and subscribes to `SubscribePluginLifecycle`, syncing on/off transitions (including `SetPluginEnabled`, Undo/Redo, project switches, and `Editor.Close`) via `Editor.PluginAgentTools` and sending `notifications/tools/list_changed` to connected clients.
  - While `Editor` is inside a plugin lifecycle transition, `Editor.SetRegisteredMCPTools` updates `e.agent.registeredTools` without firing a re-entrant `Editor.notify()`, preventing premature UI notifications mid-`OpenProject` or during `Editor.Close`.
  - Plugin tool handlers execute through `Call.Editor` on the editor goroutine and re-check `Editor.PluginEnabled(pluginName)` before invoking `Run`, preventing a racing call from running after `OnDisable`.
- **Permissions and Settings › Tools**:
  - `editormcp.Server` maps `AgentAction` 1:1 to `editormcp.Action`, so every plugin tool goes through the same `permissions.yaml` evaluation, You-only guard, and secret-path refusal as built-ins.
  - Tools with `Action == AgentDelete` set `DefaultOff: true` and `Destructive: true`. `syncTools` resolves enablement via `Editor.IsMCPToolEnabledWithDefault(name, t.DefaultOff)` so newly added `DefaultOff` plugin tools are never transiently advertised before `SetRegisteredMCPTools` finishes.
- **Per-plugin automation child scopes**:
  - `Server.RegisterAutomation(cx)` registers non-plugin tools directly on `cx` and registers each active plugin's tools on a dedicated `cx.Child()` scope (created via `cx.Run` / registered via `child.Run` so ownership always binds to `cx` rather than an unrelated active reactive owner). Turning a plugin off disposes only its child scope, keeping `nsgo mcp` in sync with active plugins without disturbing built-in or other plugins' automation tools.
- **Reference example**:
  - `examples/fieldmedic/healthplugin` exposes `Heal All` as a `PluginCommand` with `Action: editor.AgentEdit` (`plugin.health.heal_all`) and tests calling it through `editormcp.Server`.

## Alternatives considered

### Have `editorcmd.Serve` wire plugin tools onto `editormcp.Server`

Wiring plugin tools inside `editorcmd.Serve` avoids adding `SubscribePluginLifecycle` to `Editor`, keeping `editormcp.Server` unaware of plugins. Rejected because callers that construct `editormcp.New` directly (tests, embedded editors, headless tools) would never receive plugin tools, and `editorcmd.Serve` would have to re-implement plugin on/off reconciliation separately from `Server`.

### Reuse `Editor.Subscribe` (`s.changed`) to diff `ActivePlugins()` instead of `SubscribePluginLifecycle`

Diffing `ed.ActivePlugins()` inside `s.changed()` needs no new subscription API on `Editor`. Rejected because `Editor.Close()` and `EditorView` cleanup call `disableAllPlugins()` without calling `Editor.notify()`, and reopening the same project runs a disable/enable cycle whose intermediate off transition is not visible to `s.changed()`; subscribing directly to the #1273 lifecycle transitions guarantees 1:1 parity with `OnEnable`/`OnDisable`.

### Register plugin automation tools on the root `cx` scope

Registering plugin tools directly on `cx` in `RegisterAutomation` is simpler, but NSGo's `automation.Register` unregisters tools only when the owning scope is disposed, so turning a plugin off would leave stale plugin tools registered in `nsgo mcp` until the editor exited.

## Consequences

- **Benefits**: Plugins expose both rich schema-validated `AgentTool`s and zero-boilerplate `PluginCommand` tools to external MCP clients, the built-in agent, Settings › Tools, and `nsgo mcp` automation without importing `editormcp`; turning plugins on or off (including via Undo/Redo) updates all surfaces cleanly; `AgentDelete` tools stay opt-in by default and obey `permissions.yaml`.
- **Costs**: `pkg/editor` adds `AgentAction`, `AgentResult`, `AgentTool`, `Plugin.AgentTools`, `PluginCommand.Action`, `Editor.PluginAgentTools`, `Editor.SubscribePluginLifecycle`, and `Editor.IsMCPToolEnabledWithDefault`; plugin names that use non-MCP characters (such as `:`) are refused by `RegisterPlugin` if the plugin declares any `AgentTool` or `PluginCommand` with an `Action`.
