# Agent Note: Opt-in triangle pick colliders for scenemodel builds

Status: implemented

## Problem

`scene3d` picking (`Scene.Raycast`, `RaycastFirst`, `Pick`, `PickAll`, and the `game3d_raycast` MCP tool) tests triangles only when a node has a `Collider`; otherwise it returns the entry point of the node's world AABB with an axis-aligned normal and `TriangleIndex` -1. `scenemodel.Build` sets each drawing node's `LocalBounds` but attached no collider, so every ray against a built scene hit boxes. The editor worked around it with an unexported helper that every other `scenemodel` user had to copy (#3093).

## Decision

`(*scenemodel.Built).AttachMeshColliders` gives every drawable's node a `*scene3d.MeshCollider` holding its parts' triangles in the node's space, replacing any collider the node had. One-part drawables share one triangle slice per `MeshID`; a multi-part drawable concatenates its parts into a slice of its own. `BuildOptions.PickColliders` makes `BuildWith` call it after the layers are attached. `pkg/editor` calls the method instead of its private copy, which is removed.

The default stays off: `Build` and `BuildWith` without the option attach no collider, and the docs (`docs/en|zh/scenemodel.md`, `scene3d.md`) say that picks then hit `LocalBounds`.

## Alternatives considered

- Attach colliders by default. Picking would be right out of the box, but every game that never picks would pay for a second copy of all distinct triangle positions, and the issue asked for the default to stay off.
- Only the option, no method. `BuildObject` and `BuildPrefab` take no options, and the editor uses `Build`, so a method is needed anyway; the option is kept because it is the one-line opt-in for `BuildWith` callers such as headless tools.
- Reference the meshes' indexed positions instead of copying a triangle soup. `scene3d.MeshCollider` takes a flat triangle list, and changing its contract is outside this issue.

## Consequences

- Built scenes can pick triangle-exact hits (surface points, surface normals, `TriangleIndex`) with one option or one call.
- With the option, memory grows by three `Vec3` per triangle of each distinct one-part mesh, plus per multi-part drawable; multi-part drawables do not share soups even when they repeat the same `MeshID` sequence.
- Colliders reflect the parts at the time of the call (LOD 0, bind pose); a caller that replaces a part's mesh must call `AttachMeshColliders` again.
- Tests: `pkg/scenemodel/pick_test.go` covers the default AABB behavior, the triangle hit with the option, shared slices per `MeshID`, and the method after `Build`.
