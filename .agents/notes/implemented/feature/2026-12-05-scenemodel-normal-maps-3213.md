# Agent Note: scenemodel normal maps through vertex tangents

Status: implemented

## Problem

`scenemodel.Build` loaded a material file's `normalMap` and a glTF `normalTexture` into `Material.NormalTexture`, but `scenemodel.Renderer`'s lit shader bound only the base color and never perturbed the normal, so normal-mapped scenes rendered flat while the docs said the map was used (#3213). No part carried tangents, and the only normal-mapping code, render3d's `material_perturb_normal`, builds its frame from `dpdx`/`dpdy`, which are always zero on NSGo's software GPU, where headless renderers such as kiln-app draw.

## Decision

- Build gives a part tangents when its material has a `NormalTexture` and its mesh has one UV per position, after UV transforms and flat-normal expansion: a glTF primitive's `TANGENT` as written (when it also has normals and keeps `TEXCOORD_0` untransformed, the UV set `TANGENT` follows; once the base color's `texCoord` or `KHR_texture_transform` replaced the UVs, the tangents are generated from the replaced UVs), otherwise `render3d.Mesh.GenerateTangents` with W negated, because `GenerateTangents` points the bitangent along increasing V while glTF and the primitive shapes run V down the image and a normal map's green channel points up it. Primitive shapes cache the tangent variant per shape; `meshKey.tangents` keeps a shape with tangents and the same shape without them apart, so they get different MeshIDs and GPU meshes. The lightmap sidecar's per-corner expansion carries tangents along.
- Renderer uploads a mesh's tangents as a separate vertex buffer (`sharedMesh.tangents`, bound at slot 1) instead of extending `render3d.MeshVertexLayout`, and draws normal-mapped parts with `normalPipes`, lit-only variants of each `DrawPipeline` ID whose shader is the lit shader with fixed text edits (`normalMappedWGSL`): a tangent input at location 3, the normal map, its sampler and a scale uniform at `BaseColorGroup` bindings 2 to 4 of a separate layout, and `n = normalize(T * x + B * y + N * z)` with `B = cross(N, T) * sign(w)`, the whole frame flipped on back faces of double-sided materials. The vertex stage reverses the tangent when the per-draw `uv_transform` (a material file's `uv.scale`) is negative on U, and flips W when it is negative on exactly one axis or the model matrix has a negative determinant (a mirrored part), so the frame follows the UVs the map is sampled at; Build-time tangents are shared by every material on a mesh, so this cannot be baked in. The perturbed `n` feeds direct, clustered, probe and sky lighting and the shadow normal offset. No derivative builtin appears in the variant.
- A material drawn with its normal map uploads the map as linear data on its own (`materialNormalMap`), synchronously, with a 16-byte uniform holding the scale, and keeps a second bind group next to its plain one; the async base-color path builds both when the texture lands.
- `normalMapPipelineBit` (8, above `DrawPipeline`'s 0 to 3 and `mirroredPipeline`'s 4) is set on the DrawItem only when the part has a normal map at a non-zero scale and tangents; `drawResolved` also checks that the material's normal group and the drawn mesh's tangent buffer exist (a LOD without tangents, unlit shading) and otherwise draws through the plain pipeline. `normalPipes` has a normal-mapped variant of every `pipes` ID, the mirrored ones included, made when `ensureMirroredPipelines` makes the mirrored lit pipelines. The lightmap pipelines index with the normal-map bit masked off and the mirrored bit kept. `DrawPipeline` and `Built.AppendDrawItems` keep their documented 0 to 3.

## Alternatives considered

### Porting render3d's derivative-based `material_perturb_normal`

Strongest argument: no Build or vertex-format change at all. Rejected: on the software GPU it falls back to a frame from the geometric normal alone, unaligned with the texture's U and V, so the bumps light from the wrong side on the device the issue is about.

### Extending the shared vertex layout with a tangent for every mesh

Strongest argument: one vertex buffer and one pipeline per ID. Rejected: every mesh and every existing golden would change, and the vertex format is shared with terrain, foliage and other packages.

### Putting the normal scale in `PBRDrawUniform`

Strongest argument: no per-material buffer. Rejected: the uniform has no free float and is render3d's shared layout.

## Consequences

Parts without a normal map draw with the same meshes, pipelines, bind groups and goldens as before. A normal map at `scale: 0` takes the plain pipeline, so it renders exactly as no map. Terrain, foliage and parts with a baked lightmap (which use render3d's derivative path) are not covered here. A normal map shared by several materials is uploaded once per material rather than shared through `Renderer.textures`, because that cache always uploads sRGB. The metallic-roughness, occlusion and emissive maps (#3212) still go unsampled on the lit path. Tests: `TestBuildGivesNormalMappedPartsTangents`, `TestNormalMapLightsFromTheLightsSide` (all six box faces, both axes, plain, with `uv.scale` mirroring U or V, and on a mirrored box), `TestNormalMapRendersThroughRenderer` (box, CSG and DamagedHelmet goldens), `TestNormalMapScale`, `TestNormalMapAsyncUploadMatchesSync`, `TestNormalMapUnlitDrawsThePlainPipeline` and `TestNormalMappedShadersUseNoDerivatives`. The tangent generation itself is [`Mesh.GenerateTangents`](../architecture/2026-11-29-code-built-meshes-1395.md).
