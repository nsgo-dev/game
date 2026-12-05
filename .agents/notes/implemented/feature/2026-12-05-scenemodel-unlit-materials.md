# Agent Note: scenemodel draws Unlit materials per part

Status: implemented

## Problem

A material file can mark a surface unlit with `unlit: true` or `shading: unlit`, and a glTF material with `KHR_materials_unlit`, but `scenemodel.MaterialFromFile` and the glTF material builder dropped the flag and every part was lit, shadowed and given IBL. The only unlit drawing `scenemodel.Renderer` had was `ShadingUnlit`, a whole-frame editor view whose shader skips fog, exposure and tone mapping and encodes sRGB itself. Agents that author scenes as text (nsgo-dev/kiln-app) had no way to place a flat sign or a baked asset next to lit geometry (#3216).

## Decision

`scenemodel.Material.Unlit` carries the flag: `MaterialFromFile` sets it for `unlit: true` or `shading: unlit` (`shading: toon` still draws as pbr), and the glTF path sets it from `gltf.Material.Unlit`. Material keys are per file or per glTF material, so an unlit material never shares a `MaterialID` with an otherwise equal lit one.

`DrawPipeline` adds `unlitPipeline` (4) for an Unlit material, so its IDs are 4 to 7, the Unlit variants of 0 to 3. `mirroredPipeline` moves from 4 to 8, and `Renderer.pipes` and `lmPipes` grow to sixteen entries per shading. `createPipelines` now takes a set (0, `mirroredPipeline`, `unlitPipeline` or both) and creates the four IDs of that set:

- In `ShadingLit` the `unlitPipeline` sets use `unlitMaterialFragmentBodyWGSL`: the textured base color plus emissive, with the lit stage's cutout and visibility dither, then `apply_fog` and the same tail as the lit shader (`scene_tonemap_srgb`, or the linear tail under `RendererOptions.LinearOutput`). There are storage-buffer and fallback forms of both.
- `PrepareScene` creates the Lit `unlitPipeline` set the first time a prepared part has an Unlit material, whichever shading is active, so `Renderer.Add` and run-time material changes are covered the same way as the initial Built. `ensureMirroredPipelines(ShadingLit)` also creates the mirrored Unlit set once the Unlit set exists.
- `ShadingUnlit` never creates the Unlit material sets: `drawResolved` clears `unlitPipeline` from the ID in that shading and draws the part with the editor's unlit shader, so the whole-frame view looks exactly as before.
- An Unlit part never takes the lightmap pipeline. It still casts shadows by its object's `castShadow`, because the shadow passes do not look at the material.
- Terrain foliage has its own four pipelines and clears `unlitPipeline`, so foliage with an Unlit material draws lit.

## Alternatives considered

- Reuse the `ShadingUnlit` pipelines per part (the first version of this pull request). Its strongest argument is that it adds no shader and no pipeline set. It is wrong in practice: the editor shader encodes sRGB itself, so under `LinearOutput` (`RenderImage` with adjustments or `HDR`, `PostTarget`, probe bakes) the part is encoded twice, and it ignores fog, exposure and tone mapping, so a flat sign stands out of a fogged or tonemapped scene. It also left mirrored Unlit parts and parts added with `Renderer.Add` without pipelines, so they vanished.
- Draw Unlit parts through `render3d.NewUnlitPipeline`, the runtime `KHR_materials_unlit` pipeline. It already exists and is tested against the Khronos sample, but it has its own bind group layouts, no scene fog or tone map uniforms and no visibility dither, so the Renderer would need a second material upload and draw path for one flag.
- Keep `DrawPipeline` at 0 to 3 and pick an Unlit pipeline array in `drawResolved` from the material. It avoids renumbering `mirroredPipeline`, but the render queue sorts and batches by `PipelineID`, and frame captures report it, so lit and unlit parts that bind different pipelines would share an ID.

## Consequences

- Mixed lit and Unlit parts draw in one frame; an Unlit part matches its sRGB base color exactly under tone mapping `none` and exposure 1, and is fogged and tone mapped like the rest of the scene. `unlit_material_test.go` pins this on the software GPU, including the HDR path, mirroring, blending, textures, shadows, `Renderer.Add` and the Khronos `UnlitTest` sample.
- The first Unlit part a renderer prepares compiles four pipelines (eight if it also draws mirrored parts) on that frame, as the first mirrored part already does. There is no precompile option for them yet.
- `mirroredPipeline` is now 8 and the pipeline arrays are twice as long; half of `lmPipes` is never filled because Unlit parts skip lightmaps.
- `shading: toon` and Unlit terrain foliage remain unmapped.
