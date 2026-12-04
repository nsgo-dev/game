# Agent Note: Skeletal weighted mesh attachments

Status: implemented

## Problem

Skeletal attachments only rendered atlas frames as rigid sprites. The existing `MeshAttachment` CPU helper could deform vertices, but rigs could not declare mesh data and `Skeleton.Draw` never submitted triangles.

## Decision

`Attachment` accepts an optional `Mesh *MeshAttachment` in the version-1 YAML schema. Mesh data stores normalized UVs, bind-pose vertices, triangle indices, and one to four weighted bone references per vertex. `SkeletonData.Compile` validates geometry, finite values, weight counts, sums, and bone references. `Skeleton.Draw` reuses scratch buffers, applies the current world bone transforms, maps normalized UVs through the selected atlas frame, and submits the triangle list with `Drawing.DrawVertices`. `DeformMeshInto` provides the allocation-free destination-buffer path used by the renderer.

The first slice keeps mesh data optional and preserves rigid attachment behavior. Deform animation keys and editor wireframes remain follow-up work because they require changes to animation blending and editor preview state.

## Alternatives considered

- Replacing `Skin map[string]Attachment` with a separate mesh map would make the wire format less direct and force callers to join two maps. Keeping an optional field preserves existing rigs and keeps one slot-to-attachment lookup.
- Allocating a fresh vertex slice for every draw would be simpler, but it would violate the package's existing allocation-conscious drawing contract. The renderer retains scratch buffers instead.

## Consequences

Mesh attachments can be authored and round-tripped as text and render through the normal skeleton entry point. Existing sprite attachments and version-1 documents remain compatible. The current implementation still needs deform keyframes and editor wireframes to satisfy the complete #1410 proposal.

Tests cover mesh validation, YAML round-trip, weighted deformation, atlas UV remapping, and DrawVertices submission.
