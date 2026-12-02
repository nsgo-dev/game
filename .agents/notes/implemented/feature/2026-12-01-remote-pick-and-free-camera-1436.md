# Agent Note: remote entity picking and detached free camera

Status: implemented

## Problem

Remote debugging in the editor could only select live entities by scrolling through the Remote scene tree (`SelectRemoteEntity`), and the live view was locked to the game's own camera even while paused. Finding an entity visible on screen or inspecting off-screen areas while paused required adding ad-hoc debug code to each game.

## Decision

Expose two debug-only MCP bridge tools in `pkg/mcp`—building on the `PickHit` contract in [remote pick hits](../architecture/2026-11-29-remote-pick-1436.md)—and wire them to Play-bar toggles in `pkg/editor`:

1. **`game_entity_at`**: maps window coordinates (`space="view"`, default) through `screen.Viewport.ViewToGame` (rejecting letterbox/pillarbox bars with `in_viewport: false`), or accepts virtual game/world coordinates (`space="game"` / `"world"`), then queries in strict topmost-first order: active 2D scenes' layers (`Scene.HitTestAll`, preserving screen-space HUD above world-space sprites), 2D `physics.World` bodies and triggers and `physics.RigidWorld` bodies/sensors, 3D `scene3d.Scene` nodes via `scene3d.Pick`/`PickAll` using the effective 3D camera, and optional `Config.PickPoint`. Duplicate hits referencing the same live entity `Ref` keep only the topmost hit so `Alt`-click cycling advances cleanly across distinct entities.
2. **`game_camera_override`**: owns detached `tilemap.Camera` and `scene3d.Camera` copies inside `mcp.Bridge` rather than mutating the game's camera structs. Games draw through `Bridge.Camera()`, `Bridge.Camera3D()`, or `Bridge.WithDrawCamera(fn)` (which temporarily swaps active scenes' `Camera` pointers for the draw callback and restores them via `defer`), while fixed-step updates continue reading and writing the game's own camera unaffected. `game_entity_at` and `game_screenshot` both evaluate through the effective camera so picking and captures match the detached view. Disabling the override or calling `Bridge.Detach` / `Editor.DisconnectRemote` restores the game's camera exactly.
3. **Release build stripping**: `picking.go` and `camera_override.go` build under `//go:build !release`, with zero-overhead pass-through stubs in `pkg/mcp/release.go` under `//go:build release` (consolidated with the full package no-op split in [mcp-release-noop](2026-12-02-mcp-release-noop.md)) so release builds compile both tools and override state out.
4. **Editor Play bar & viewport**: `remotePlayBarView` adds **Select** (`remote-pick-toggle`, `SetRemotePickMode`) and **Free camera** (`remote-free-camera-toggle`, `SetRemoteFreeCamera`) toggles. Clicking the game view in Select mode calls `RemotePickAt`, switches to the Remote tab, inspects the selected entity, highlights it in the viewport, and cycles overlapping hits on `Alt`-click by advancing past the currently selected `Ref` in the fresh hit stack. Enabling Free camera routes 2D viewport pan/zoom gestures to `RemotePanCamera2D`/`RemoteZoomCamera2D` and 3D right-drag + WASD/QE flight to `RemoteFlyLook3D`/`RemoteFlyMove3D`.

## Alternatives considered

- **Mutating the game's `*tilemap.Camera` or `*scene3d.Camera` in place and snapshotting its fields to restore later**: rejected because unexported fields (such as `tilemap.Camera`'s interpolation history and deterministic shake RNG) cannot be snapshotted cleanly from outside `pkg/tilemap`, and game simulation steps running while overridden would read or overwrite the debug pose instead of advancing the game camera normally.
- **Passing only virtual game coordinates to `game_entity_at` without letterbox mapping**: rejected because clicking the running game window on a letterboxed `ModeFit` viewport needs window-to-virtual projection and bar rejection (`in_viewport: false`) to match where the author actually clicked.
- **Caching the hit list across `Alt`-clicks without re-querying `game_entity_at`**: rejected because live entities move or despawn between clicks; re-querying with `all: true` and advancing past the currently selected `Ref` handles both frozen and running frames cleanly.

## Consequences

- Benefits: authors and agents can pick HUD, sprite, physics, and 3D entities accurately through letterboxed viewports, cycle overlapping hits with `Alt`-click, and pan/zoom/fly freely over paused or running games without perturbing simulation state; `-tags release` builds pay zero runtime or binary-size cost.
- Costs: games that want live rendering to reflect `game_camera_override` must draw through `Bridge.Camera()` / `Bridge.Camera3D()` / `Bridge.WithDrawCamera(...)` and supply `Config.CameraFunc` / `Camera3DFunc` (and optional `SpriteEntity`/`Node3DEntity` hooks when `UserData` does not carry the `entities.Entity`).
