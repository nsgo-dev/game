# Agent Note: Optional mcp3d and mcpui subpackage registration and import isolation

Status: implemented

## Problem

Earlier contract work ([MCP 3D and UI contract acceptance](../testing/2026-11-28-mcp-3d-ui-contracts.md)) left `pkg/mcp` importing `pkg/mcp/mcp3d` and `pkg/mcp/mcpui` for thin `Provider` interfaces while games still had to hand-write providers, lacked `game3d_bodies_list` and `game3d_screenshot` wireframe overlays, and lacked first-class `scene3d`/`physics3d`/`scenemodel`/`render3d` and `gameui` implementations. Adding concrete 3D rendering or UI implementations while `pkg/mcp` imported `mcp3d` and `mcpui` would have dragged `pkg/render3d`, `pkg/scenemodel`, and `pkg/gameui` into `pkg/mcp` and blocked one-call `Attach(bridge, cfg)` registration with an import cycle.

## Decision

Invert the dependency boundary between `pkg/mcp` and its optional subpackages:

1. **`Bridge.RegisterTool` / `Bridge.RegisterTools` on `pkg/mcp`**: `*mcp.Bridge` exposes explicit, duplicate-checked tool registration (zero `init()` hooks) that works both before and after `Bridge.Attach(cx)`. `pkg/mcp` removes its imports of `pkg/mcp/mcp3d` and `pkg/mcp/mcpui` (defining `mcp.Vec3` locally for `CameraOverrideResult.Position`) and enforces import isolation in `pkg/mcp/deps_test.go` via `go list -deps` and `go list -f '{{join .Imports "\n"}}'` on both native and `GOOS=js GOARCH=wasm` (clearing `GOFLAGS=` so `-race` never breaks wasm).
2. **`pkg/mcp/mcp3d`**: preserves the existing `Vec3`, `Node`, `Camera`, `Hit`, `Provider`, `Find`, and `ErrNotFound` symbols additively while adding `mcp3d.Attach(bridge, mcp3d.Config{...})` (`//go:build !release`) and a zero-cost no-op stub (`//go:build release`). `Attach` registers `game3d_nodes_list`, `game3d_node_inspect`, `game3d_camera`, `game3d_raycast`, `game3d_bodies_list`, and `game3d_screenshot` over `scene3d`, `physics3d`, `scenemodel`, `world3d`, `render3d.DebugDraw`, and optional custom `Provider` / `CaptureFrame` hooks.
3. **`pkg/mcp/mcpui`**: preserves the existing `Widget`, `Snapshot`, `Provider`, `Action`, `Find`, `Activate`, and sentinel errors additively while adding `mcpui.Attach(bridge, mcpui.Config{...})` (`//go:build !release`) and a zero-cost no-op stub (`//go:build release`). `Attach` registers `game_ui_tree` and `game_ui_activate` over `gameui.Root`, `gameui.BuiltScreen`, `gameui.SettingsMenu`, `gameui.SpatialNavigator`, or a custom `Provider`, invoking each widget's own handlers (`OnClick`, `OnChange`, `Slider.SetValue`, `List.Select`, `Dropdown.Select`, `Root.SetFocus`) and refusing disabled or hidden targets cleanly.
4. **Minimal additive read-only accessors**: `scene3d.Node.ID()`, `scene3d.Node.SocketNames()`, and `physics3d.World.ActiveContacts()` expose internal IDs, sockets, and active contacts deterministically without breaking encapsulation.
5. **Example integration**: `examples/lantern3d` attaches `mcp.Bridge` and `mcp3d.Attach` in `newView` so agents can inspect the live 3D shrine scene, camera frustum, and wireframe screenshots out of the box.

## Import-isolation boundary

`pkg/mcp` already directly imports `pkg/scene3d` for `game_entity_at` and `game_camera_override` (`#1436`), and transitively imports `pkg/physics3d`, `pkg/world3d`, and `pkg/gameui` through `pkg/resource`, `pkg/sceneformat`, and `pkg/tooling/gamedebug`. With the inverted boundary, `pkg/mcp` has:
- zero direct imports of `render3d`, `scenemodel`, `anim3d`, `world3d`, `physics3d`, `gameui`, `mcp3d`, or `mcpui`, and
- zero transitive dependencies on `render3d`, `scenemodel`, `anim3d`, `mcp3d`, or `mcpui` on both native and `js/wasm`.

## Alternatives considered

1. **Keep `pkg/mcp` importing `mcp3d`/`mcpui` and add separate adapter subpackages**: avoids touching `mcp.Config.ThreeD` / `mcp.Config.UI`, but creates four packages instead of two, prevents `mcp3d.Attach(bridge, cfg)` / `mcpui.Attach(bridge, cfg)` because of Go import cycles, and forces every 3D or UI game author to import two packages per subsystem. Rejected because `pkg/mcp` is experimental and inverting the boundary gives one-call opt-in attachment with a single changelog entry.
2. **Use blank-import `init()` self-registration**: hides wiring and makes release builds harder to audit. Rejected in favor of explicit `mcp3d.Attach` / `mcpui.Attach` calls that mirror `mcp.Attach` and compile to empty functions under `-tags release`.

## Consequences

- **Benefits**: 3D games and `gameui` menus attach full runtime MCP inspection and control with one call each; `pkg/mcp` remains free of `render3d`, `scenemodel`, `anim3d`, `mcp3d`, and `mcpui`; release builds strip all `mcp3d`/`mcpui` tool handlers and wireframe rasterization; headless tests get deterministic non-empty 3D wireframe PNGs even without a GPU readback hook.
- **Costs**: callers that previously set experimental `mcp.Config.ThreeD` or `mcp.Config.UI` migrate to `mcp3d.Attach(bridge, mcp3d.Config{Provider: ...})` / `mcpui.Attach(bridge, mcpui.Config{Provider: ...})`, and `mcp.CameraOverrideResult.Position` uses `*mcp.Vec3` instead of `*mcp3d.Vec3` (identical JSON wire shape).

## Verification

- `GOFLAGS=-race go tool nsgo test ./pkg/mcp ./pkg/mcp/mcp3d ./pkg/mcp/mcpui` (including `TestMCPImportIsolation` on native & `js/wasm`, `nsgotest` end-to-end tests for all 8 tools, and `-tags release` no-op tests).
- `go tool nsgo check` (native and `-target web`) and `GOFLAGS=-tags=release go tool nsgo check` on `./pkg/mcp`, `./pkg/mcp/mcp3d`, `./pkg/mcp/mcpui`, and `examples/lantern3d`.
- `go run honnef.co/go/tools/cmd/staticcheck@v0.8.2`, `bun run verify-notes`, `go -C tools run ./changelog check`, `go -C tools run ./apidiffcheck`, and `go tool nsgo test ./internal/repocheck -- -skip TestRootModuleZipFitsBudget`.
