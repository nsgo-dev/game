# Agent Note: Material cull and depth state

Status: implemented

## Problem

Material files accept `cull: back|front|none` and `depth: {write: auto|on|off, test: true|false}`, and `resource` validates them, but `scenemodel` ignored both: every part was drawn with back-face culling, a `CompareLess` depth test and depth writes chosen by its alpha mode alone. A sky dome or room drawn from inside with `cull: front`, or an X-ray marker with `depth.test: false`, rendered as if the fields were absent, with no error (#3222).

## Decision

`scenemodel.Material` carries the state in fields whose zero value is today's behavior, so the glTF, primitive, CSG and gridmap constructors that never set them keep their pipelines: `CullFront bool`, `DepthWrite DepthWriteMode` (`DepthWriteAuto` = write unless blended, `DepthWriteOn`, `DepthWriteOff`) and `NoDepthTest bool`. `MaterialFromFile` maps `cull: front` to `CullFront` plus `DoubleSided`, because every face the viewer then sees is a back face and the shader's double-sided path lights it from the viewer's side; `cull: none` maps to `DoubleSided` as `doubleSided: true` already did.

`DrawPipeline` encodes the state in bits above the renderer's `mirroredPipeline` (4): 8 for front culling, 16 when depth writes are the opposite of what the alpha mode selects, and 32 for no depth test, so IDs 0 to 3 and the mirrored IDs 4 to 7 keep their meaning and the whole space is 64 IDs. `pipelineState` decodes an ID into culling and depth state for the scene, foliage and lightmap pipelines alike. `render3d.PBRLightmapPipelineOptions` gains `CullFront`, `DepthWrite *bool` and `NoDepthTest` so lightmapped parts honor the same state instead of being rejected.

`Renderer` builds pipelines in groups of four IDs that share every bit above alpha and sidedness. `NewRenderer` makes group 0 only; any other group, mirrored or cull/depth, is made the first time `Prepare` sees a part of it (generalizing the earlier mirrored-only path), for the current shading and, once lightmap pipelines exist, for them too. `SetShading` makes the groups earlier plans used. Foliage pipelines are made for IDs 0 to 3 plus the IDs the Built's foliage materials use. Each draw list draws its parts that do not test depth after the others (opaque ones after terrain and foliage, blended ones after blended foliage, and in the fog-volume path after the last transparent run), so a part drawn later with depth testing cannot cover them.

## Alternatives considered

- **Bits where the zero value means depth off** (the first version of this change): `DepthWrite` and `DepthTest` booleans defaulting to false turned depth off for every glTF and default material. Inverting the encoding keeps the zero value safe.
- **Eagerly create all 64 pipeline IDs per shading, plus foliage and lightmap**: simple, but sixteen times the pipeline compilation at load for combinations almost no scene uses.
- **Reject cull/depth on lightmapped parts in `Build`**: smaller, but a lightmapped room seen from inside is a plausible use, and the lightmap pipeline already takes per-pipeline culling options.
- **A separate overlay bucket in `render3d.Queue`**: would change the queue's public plan for every consumer; filtering by pipeline bit inside the scenemodel draw lists keeps the plan unchanged.

## Consequences

- **Benefits**: material files' render state reaches every scenemodel draw path; defaults are byte-identical.
- **Costs**: the first part of a new pipeline group compiles four pipelines during `Prepare` (and four lightmap ones when lightmaps are loaded). Foliage parts that do not test depth are not reordered after other foliage.
- **Testing**: `pkg/scenemodel/material_cull_depth_test.go` covers the `MaterialFromFile` mapping, the `DrawPipeline` bits, a camera inside a box (`cull: front` equal to `cull: none`, default culling empty) and a marker behind a wall shown only without depth testing, opaque and blended; `material_cull_depth_internal_test.go` covers `pipelineState` and lazy group creation across `SetShading`; `pkg/render3d/pbr_lightmap_state_test.go` covers the lightmap pipeline options.
