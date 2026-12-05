# Agent Note: Material files' alpha.mode reaches scenemodel, hash stays unmapped

Status: implemented

## Problem

`resource.AlphaSettings` (`pkg/resource/material.go`) was parsed and validated since the material maps slice ([material-file-maps-1384](../architecture/2026-11-29-material-file-maps-1384.md)), but `scenemodel.MaterialFromFile` never read it: every material file surface was opaque, or blended when its base color alpha times opacity was below 1 (#3215). A `cutout` leaf card drew its transparent texels as a solid quad, `blend` at opacity 1 drew opaque, and `opaque` below opacity 1 still blended. The first version of the fix also mapped `hash` to `render3d.AlphaMask`, which made a hash material at opacity 0.5 render fully solid because 0.5 is not below the default cutoff.

## Decision

`MaterialFromFile` keeps the opacity inference as the starting point and lets an explicit `alpha.mode` override it: `opaque` is `render3d.AlphaOpaque`, `cutout` is `render3d.AlphaMask` with `AlphaCutoff` from `alpha.cutoff` (0.5 when unset), and `blend` is `render3d.AlphaBlend`. An omitted mode keeps the inference so existing scenes render the same, which is what the `AlphaSettings.Mode` doc comment now says instead of "empty is opaque". `alpha.cutoff` only matters for `cutout`.

`hash` is left unmapped and behaves like an omitted mode. The renderer has no per-part dithered discard yet (`render3d.AlphaMode` has only Opaque, Mask and Blend, and no PBR shader reads `render3d.AlphaHashFeature`), and the docs say `hash` is not drawn yet. #3215 stays open for the hash path.

## Alternatives considered

- Alias `hash` to `cutout`: deterministic and cheap, and what the first version did. Rejected because it is the opposite of a hashed surface: alpha at or above the cutoff turns fully solid and alpha below it vanishes, so the #3215 repro (opacity 0.5) renders a solid quad where it used to blend.
- Implement the dithered path in this change (an `AlphaHash` flag on `scenemodel.Material`, encoded by `drawUniform`, discarding against `visibility_dither_threshold` in the lit and unlit bodies): the right end state, but it touches the shared WGSL, the lightmap and terrain uniform paths and needs its own golden renders, which belongs in its own change.

## Consequences

Cutout and blend material files render as authored on primitives, CSG and model overrides, and both route through the existing pipelines (`DrawPipeline` puts `AlphaMask` with the opaque ones). `hash` still renders like an omitted mode until the dithered path lands.

## Testing

`TestMaterialFromFileAlphaModes` in `pkg/scenemodel/build_test.go` covers each mode against opacity 1 and 0.5, cutout with and without a cutoff, and the `DrawPipeline` each lands in. `TestMaterialFileAlphaModeRender` in `pkg/scenemodel/material_alpha_test.go` renders a plane whose texture is transparent on its left half on the software GPU and checks that `cutout` and `blend` show the clear color there while an omitted mode and `opaque` do not.
