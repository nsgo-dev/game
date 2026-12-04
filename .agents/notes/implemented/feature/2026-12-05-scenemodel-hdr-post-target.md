# Agent Note: scenemodel HDR post target for environment grading

Status: implemented

## Problem

`scenemodel.Build` resolves `environment.adjustments` (brightness, contrast, saturation, LUT, LUT strength) into `Environment.ToneMap.Adjust` and `Environment.LUTImage`, but `scenemodel.Renderer` tone-maps inside its lit fragment shader with only exposure and the operator, and `RenderImage` draws straight into an RGBA8 software target. A scene that sets `adjustments` renders exactly as one that does not, and nothing reports it. This completes the scene side of [render3d color grading](2026-12-02-render3d-color-lut-autoexp-ssr.md). Headless consumers that author scenes as text (nsgo-dev/kiln-app drives `PrepareScene` and `RecordScene` on the software GPU) cannot grade a shot (#3236).

## Decision

`scenemodel.PostTarget` owns a linear `render3d.HDRTarget` (`FormatRGBA16Float`, RGBA8 fallback) with a stored, sampleable depth texture, a `render3d.ToneMapPass` for the caller's display format, and the LUT strip uploaded once from `Environment.LUTImage` into `ToneMap.Adjust.LUT`. The caller creates the `Renderer` with `LinearOutput: true` and the target's formats, records the scene into `PostTarget.RenderPassDesc(clear)`, and calls `PostTarget.Resolve(pass)` in the display pass. `RenderPassDesc` returns slices that point into the target, so it and `Resolve` allocate nothing in steady state.

`RenderImage` takes the post path when the scene sets `environment.adjustments` (with lit shading) or when `RenderImageOptions.HDR` is set, and refuses unlit shading or an MSAA count the HDR target cannot match. Scenes without adjustments keep the in-shader path, so their output and every existing golden stay byte-identical. The interactive `Renderer` and the editor viewport also keep the in-shader tone map; grading is opt-in through the post target.

### `sky: color` under `LinearOutput`

`core.Color` is 8 bits per channel and a clear writes it unchanged into the float target, so clearing with the linear sky color alone loses the dark range (every sRGB value below 13 collapses to linear 0 or 1/255). Under `LinearOutput`, `Renderer.ClearColor` returns the linear sky color, as the issue asks and `bake.go` already did, and `setupSkybox` also uploads a one-texel cubemap of `Environment.SkyColor` so `DrawSky` redraws the background at full float precision through the existing linear skybox pipeline. `HasSky` is true for that case. The probe baker benefits from the same draw.

## Alternatives considered

- **Always take the HDR path in `RenderImage`**: one code path, but the half-float round trip and the shared `ToneMapPass` math differ from the in-shader tone map by up to 2/255 per channel, which would change every scenemodel golden while other agents edit the same renderer. Gating on `adjustments` keeps unadjusted output byte-identical.
- **Apply `ColorAdjust` and the LUT inside the lit shader**: no extra target, but it duplicates `ToneMapPass`'s grading in the scene shader, needs a LUT binding in every pipeline variant (lit, terrain, lightmap, fog volume), and does not give later effects (bloom, SSAO, DOF, SSR) the linear target and depth they need.
- **Clear the float target with the 8-bit linear sky color only**: simplest, but fails the 2/255 tolerance for dark skies (the `dark-color` test case); drawing the solid sky through the skybox pipeline costs one fullscreen draw.

## Consequences

- **Benefits**: scene files grade the rendered image through both `RenderImage` and `RecordScene`; the post target is the base for bloom (#3237), SSAO, DOF, SSR and auto exposure.
- **Costs**: graded `RenderImage` calls allocate an HDR target and a tone map pass per call (still rebuilt per call, #3191). Lightmapped meshes are tone-mapped by the post path but not by the in-shader path, so a graded lightmapped scene differs from its ungraded direct render by more than the grade. Unlit shading cannot be graded.
- **Testing**: `pkg/scenemodel/post_target_test.go` covers graded `RenderImage` and `RecordScene` goldens, `.cube` and strip PNG LUT goldens, identity LUT within 1/255, `lutStrength: 0` equal to no LUT, the 2/255 parity sweep over five operators, four skies and fog, the graded `sky: color` background, depth sampling after the scene pass, zero steady-state allocations, and determinism on the full and `nsgotest.NoGPUCompute` profiles.
