# Agent Note: Preserve creases when generating smooth mesh normals

Status: implemented

## Problem

`render3d.Mesh.GenerateNormals` accepted a crease-angle argument but ignored it, so an indexed mesh could only average every face around a shared vertex or stay entirely flat. Callers could not keep sharp edges while smoothing nearby faces. This is a prerequisite for #3196, which asks for author control over CSG shading in the scene format; the scene format and the CSG build path are not changed here.

## Decision

With `smooth` set, a positive angle (in degrees) on an indexed mesh turns on crease splitting. Around each vertex, two incident faces are joined only when they share an edge from that vertex and their unit normals have a dot product of at least `cos(angle)`; the connected components of that graph are the smoothing groups. The group of the first non-degenerate face keeps the original vertex, every other group gets a copy that carries the vertex's UVs, colors, tangents and UV2s, and each group gets its area-weighted normal. Zero-area faces have no direction, so they are never joined, never start a group, and stay on the original vertex. Non-indexed meshes, a zero angle and flat shading keep the old behavior. Because splitting adds at most one vertex per index, the call refuses meshes whose positions plus indices exceed the uint32 range before changing anything.

## Alternatives considered

- Greedy grouping that compares each face only with the first face of each group (the first version of this change) depends on the order of the index buffer, is not transitive, and merges non-adjacent faces across a ridge when their normals happen to be close.
- Requiring callers to duplicate vertices before calling `GenerateNormals` would leave the documented angle parameter ineffective.
- Rebuilding indexed geometry as non-indexed triangles would simplify grouping but discard vertex sharing even where there is no crease.

## Consequences

Indexed meshes can express auto-smoothing through one call. Meshes with sharp edges may gain vertices and have their indices rewritten, so callers that depend on stable topology should not pass a positive angle. Which group keeps the original vertex index follows face order, but which faces share a normal does not. Tests cover splitting, attribute copying, order independence, ridges and degenerate faces.
