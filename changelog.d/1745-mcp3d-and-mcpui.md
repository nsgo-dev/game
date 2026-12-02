### Added

- `game/pkg/mcp/mcp3d`: attach full 3D runtime inspection and screenshot tools onto an `*mcp.Bridge` via `mcp3d.Attach` (`game3d_nodes_list`, `game3d_node_inspect`, `game3d_camera`, `game3d_raycast`, `game3d_bodies_list`, and `game3d_screenshot` with wireframe bounds, collider, camera-frustum, grid, and axis overlays; zero-cost no-op under `-tags release`) (#1745).
- `game/pkg/mcp/mcpui`: attach full `gameui` widget tree inspection and handler-driven activation tools onto an `*mcp.Bridge` via `mcpui.Attach` (`game_ui_tree` and `game_ui_activate` over `Root`, `BuiltScreen`, `SettingsMenu`, `SpatialNavigator`, or custom `Provider`; zero-cost no-op under `-tags release`) (#1745).
- `game/pkg/mcp`: add `Bridge.RegisterTool`, `Bridge.RegisterTools`, `Bridge.ScreenshotDir`, `Bridge.Viewport`, and `Bridge.ViewSize` so optional MCP subpackages register tools without coupling `pkg/mcp` to their dependencies (#1745).
- `game/pkg/scene3d`: add `Node.ID` and `Node.SocketNames` read-only accessors (#1745).
- `game/pkg/physics3d`: add `World.ActiveContacts` deterministic active-contact snapshot accessor (#1745).
- `examples/lantern3d`: attach `mcp.Bridge` and `mcp3d` so coding agents can inspect the live 3D shrine scene, camera, and wireframe screenshots (#1745).

### Changed

- `game/pkg/mcp`: move `game3d_*` and `game_ui_*` tool registration out of `mcp.Config` (`ThreeD`, `UI`) into optional `game/pkg/mcp/mcp3d` and `game/pkg/mcp/mcpui` subpackages attached via `mcp3d.Attach` and `mcpui.Attach`, and replace `CameraOverrideResult.Position`'s `mcp3d.Vec3` type with `mcp.Vec3` so `pkg/mcp` stays free of `render3d`, `scenemodel`, `anim3d`, `mcp3d`, and `mcpui` imports (#1745).
- `game/pkg/mcp/mcp3d`: expand `Node` and `Camera` with hierarchy children, tags, sockets, transforms, material summaries, and 6 frustum planes (making `Node` and `Camera` non-comparable structs) (#1745).
- `game/pkg/mcp/mcpui`: expand `Widget` with ID, parent, visibility, game-space rectangle, and selectable `Items` (making `Widget` a non-comparable struct) (#1745).
