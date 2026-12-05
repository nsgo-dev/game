# Agent Note: scenemodel.ExportGLB writes a built scene as a deterministic GLB

Status: implemented

## Problem

A scene built with `scenemodel.Build` and posed by a cutscene could only leave the engine as pixels. The only GLB writer, `csg.EncodeGLB`, writes one node for one CSG result, so `game bake csg` loses primitives, models, the hierarchy and the pose (#3273). Agents that author scenes as text need to hand the posed result to a DCC tool, a glTF viewer or the validator, or freeze it as a model a later scene places with `model:`.

## Decision

`scenemodel.ExportGLB(b *Built, w io.Writer, opts ExportOptions) (ExportReport, error)` walks the live `scene3d` tree under `b`'s layer nodes (or, for a `Built` from `BuildObject`/`BuildPrefab`, its root object nodes, which have no layer) and writes one glTF node per scene3d node in child order, which is document order for what `Build` made. Each node keeps its name, its parent link and its current `Local` TRS (defaults left out, rotation normalized); the layer or root object nodes are the roots of the file's single scene, and the transform of the node `b` was built under is not written. Reading `Local` rather than the `ObjectDoc` makes an export after `TimelinePlayer.Seek` write the pose.

Visibility follows `AppendDrawItems`: a node that is not `EffectiveVisible` or `EffectiveEnabled` is skipped with its subtree, and `ExportOptions.IncludeHidden` writes them. `ExportOptions` holds only that field; #3274's animation sampling and a possible `Flatten` option extend the same struct.

Geometry: accessors are written once per `MeshID`, and a glTF mesh once per distinct sequence of `(MeshID, MaterialID)` over a drawable's parts, so grid map tiles and instanced models share both. Attributes are written for what the `render3d.Mesh` has (POSITION with bounds, NORMAL, TANGENT, TEXCOORD_0, TEXCOORD_1, COLOR_0 converted from sRGB bytes to linear floats); indices are uint16 below 65536 vertices, as `csg.EncodeGLB` does. Only LOD level 0 is written.

Materials: one glTF material per `MaterialID` in first-use order with the factors, alpha mode and cutoff and double-sidedness. An emissive component above 1 is split into a factor in [0, 1] and `KHR_materials_emissive_strength`. A base color `Texture` with a decoded `Image` is embedded as PNG, once per `*Texture`, with a sampler that inverts `render3d.SamplerOptionsFromGLTF`, and a non-identity `UVTransform` becomes `KHR_texture_transform` on it (same `uv * scale + offset` form). Everything else that would be lost silently (KTX2 base color textures, the metallic-roughness, normal, occlusion and emissive maps, coarser LOD levels, lightmaps, terrains) is listed in `ExportReport.Omitted`. Lights, cameras, skins and animations are documented as not exported.

Determinism: every array is filled in walk order and maps are only used for lookups; JSON comes from structs with a fixed field order (the attribute map is key-sorted by `encoding/json`); `extensionsUsed` is sorted. An export with nothing to write omits `scene`, `scenes`, `nodes` and `buffers`, because glTF requires `minItems: 1` on those arrays.

The GLB header and chunk framing live in `internal/glbchunk.Encode`, shared by `csg.EncodeGLB` and `ExportGLB`. It is a root `internal` package because the two callers are in different subtrees (`pkg/world3d/csg`, `pkg/scenemodel`). `csg.EncodeGLB` output is byte-identical to before (checked by hashing its output for two option sets before and after the move).

## Alternatives considered

- **Export only `Drawables`, sorted by name**: the first draft of this PR. It loses group nodes and the hierarchy, puts children at the wrong world position, and drops document order, so it was replaced by the tree walk.
- **Bake world matrices into a flat node list**: simpler for consumers without hierarchy support, but loses the parent links that a DCC hand-off needs; it can come back as an option.
- **Return an error on maps that cannot be exported**: strict, but most models carry a normal or metallic-roughness map, so every export of a real scene would fail; listing them in the report keeps the export usable and visible.
- **Write a golden hash of the export**: #3273 asks for one, but `csg` and primitive tessellation go through float math that Go may fuse into FMA on arm64 and not on amd64, so a single hash would differ between CI runners. The tests compare two independent builds of a scene with primitives, a CSG object, a glTF model and a grid map for byte equality instead.
- **Put the framing helper in `pkg/gltf`**: `pkg/gltf` is a reader, and an exported encoder there would become public API for a 30-line helper; `internal/glbchunk` keeps it private.

## Consequences

- **Benefits**: a built or posed scene can be opened in Blender or a viewer, and placing the exported file with `model:` reproduces the scene's geometry and base color texture. Related: [CSG BSP and GLB baking](../architecture/2026-12-02-world3d-csg-bsp-1394.md), whose `EncodeGLB` now shares the framing.
- **Costs**: base color textures are re-encoded as PNG on each export; other maps, cameras, lights, terrains, skins and animations still need follow-ups (#3274 adds sampled animation).
- **Testing**: `pkg/scenemodel/export_test.go` covers the #3273 repro (hierarchy, document order, local transforms within 1e-6, one mesh per `MeshID`, primitive data and material factors), byte-identical output for two builds and for one `Built` exported twice, sharing of grid map meshes and the embedded texture, a round trip that places the export with `model:` and compares world-space vertices, sampler and texels, the posed transform, hidden and disabled subtrees with and without `IncludeHidden`, the empty export, and the emissive strength, texture transform, tangents and report. The Khronos glTF validator (2.0.0-dev.3.10) reports no errors or warnings on the repro, the mixed scene and the empty export; it is not run in CI.
