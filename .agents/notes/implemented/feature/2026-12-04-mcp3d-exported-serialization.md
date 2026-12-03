# Agent Note: Exported mcp3d node and camera serialization

Status: implemented

## Problem

`mcp3d` exported the JSON shapes of its 3D inspection tools (`Node`, `Camera`, `Find`), but the code that produced them (the pre-order path walk, the node and camera conversion) was unexported and lived in the `//go:build !release` file `attach.go`. A headless tool that loads a scene with `scenemodel.Build` and wants the report `game3d_nodes_list` and `game3d_camera` return had to construct an `mcp.Bridge`, call `Bridge.CallTool` and decode JSON, which returns nothing under `-tags release`, or reimplement the walk and let its node paths drift from the bridge's.

## Decision

The serialization lives in the untagged file `pkg/mcp/mcp3d/serialize.go` and is exported:

- `Nodes(sc, built) []Node` updates transforms and returns every node in pre-order with the tool's paths.
- `NodePaths(sc) map[*scene3d.Node]string` returns the path assignment alone (root name or `root`, child name or `node`, `#N` for siblings sharing a name and for any colliding path).
- `NodeFromScene3D(n, paths, built) Node` converts one node; it takes the path map rather than a single path because parent, children and socket paths come from it too.
- `CameraFromScene3D(cam) (Camera, error)` sanitizes the camera exactly as `game3d_camera` does and then converts it, so the result cannot differ from the tool's; it errors on a nil camera or a non-finite position.

`collectNodes`, `handleNodeInspect` and `handleCamera` in `attach.go` call these functions, so the tools and the exported API have one implementation. The finite-value helpers and `sanitizeCamera` moved with them because `CameraFromScene3D` needs them; the tagged screenshot and raycast code keep using them from the same package.

## Release builds

`Attach` stays a no-op under `-tags release`. The untagged file imports only `math3d`, `render3d`, `scene3d`, `sceneformat` and `scenemodel`, all of which `scenemodel` (already imported by `scene.go`) depends on, so the release dependency graph of `mcp3d` does not grow, and `pkg/mcp` is untouched, which keeps `TestReleaseBuildStripsMCPToolCode` and the agent-bridge stripping of #2913 intact. The tool handlers, JSON argument decoding, raycast and screenshot code remain tagged `!release`.

## Alternatives considered

1. **`NodeFromScene3D(n, path, built)` with a single path string, as the issue sketched**: simpler signature, but the node's parent, children and socket attachments are reported as paths too, so the caller would still need the whole map; a single string would either drop those fields or force a second lookup API. Rejected.
2. **`CameraFromScene3D` without sanitizing and without an error**: matches the issue's sketch, but `game3d_camera` sanitizes first, so a headless caller passing a camera with NaN field of view or zero aspect would get a different (non-finite) report. Rejected in favor of one function that reproduces the tool exactly.
3. **A separate package for the serialization**: would keep `mcp3d` smaller under release, but `Node` and `Camera` are defined in `mcp3d` and already compile under release, and a second package would split one contract across two import paths. Rejected.

## Consequences

- **Benefits**: headless tools and the bridge return byte-identical node lists, node inspections and camera reports, also in release builds; path rule changes reach both at once.
- **Costs**: four more exported symbols in the experimental `mcp3d` API, and `Nodes` mutates the scene's cached world transforms through `UpdateTransforms`, as the tool always did.

## Testing

`serialize_test.go` (untagged, so it also runs under `-tags release`) checks paths with duplicate, empty and colliding sibling names and socket attachments, `NodePaths`, `NodeFromScene3D` and `CameraFromScene3D` defaults and errors. `serialize_bridge_test.go` (`!release`) asserts that `Nodes`, `NodeFromScene3D` and `CameraFromScene3D` marshal to the same JSON as `game3d_nodes_list`, `game3d_node_inspect` and `game3d_camera` for one scene.

Related: [Optional mcp3d and mcpui subpackages](2026-12-02-mcp3d-and-mcpui-subpackages-1745.md).
