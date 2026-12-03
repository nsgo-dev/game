### Added

- `game/pkg/mcp/mcp3d`: export the node and camera serialization behind `game3d_nodes_list`, `game3d_node_inspect` and `game3d_camera` as `mcp3d.Nodes`, `mcp3d.NodePaths`, `mcp3d.NodeFromScene3D` and `mcp3d.CameraFromScene3D`, so headless tools get the same nodes, paths and camera without an `mcp.Bridge`, also under `-tags release` (#3092).
