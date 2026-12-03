# Agent Note: scenemodel Renderer sample count and environment.antialiasing

Status: implemented

## Problem

`scenemodel.Renderer` created every pipeline it owns (lit, unlit, linear and fallback variants, terrain, foliage, sky, PBR lightmap) with `gpu.PipelineDesc.SampleCount` left at zero, which NSGo reads as 1. NSGo skips a draw whose pipeline does not fit the pass's attachments and only leaves a debug marker (`RenderPass.SetPipeline` in nsgo-dev/nsgo `gpu/device.go`), so drawing a `Renderer` into a 4x `render3d.MSAATarget` or a software renderer created with `gpu.NewSoftwareRendererWithConfig(..., 4)` produced the clear colour with no error (#3083). The scene format's `environment.antialiasing` (`none`, `fxaa`, `msaa2x`, `msaa4x`) was validated but nothing in `scenemodel` read it.

## Decision

`RendererOptions.SampleCount` names the sample count of every pass the renderer draws in. `NewRenderer` resolves it once: 0 and 1 become 1, and 2 or more go through `render3d.ClampSampleCount`, the same clamp `render3d.NewMSAATarget` applies, so a target and a renderer created from the same requested count always agree. Every pipeline created for the main pass takes the resolved count, including the PBR lightmap pipeline, for which `render3d.PBRLightmapPipelineOptions` gains `SampleCount`. `Renderer.SampleCount()` reports the resolved count. Shadow passes keep 1 because they render into the renderer's own single-sampled shadow maps.

`Environment.Antialiasing` resolves `environment.antialiasing` into a `render3d.AAMode`. The renderer does not apply it by itself: the caller owns the render target, so for an MSAA mode it creates the target with `Antialiasing.SampleCount()` and passes the same count as `RendererOptions.SampleCount`, and for `fxaa` it draws single-sampled and runs `render3d.FXAAPass`. This is documented in `docs/en/scenemodel.md` and `docs/zh/scenemodel.md`.

Local fog volumes sample the scene depth in a separate colour-only pass, which a multisampled depth attachment cannot feed, so `NewRenderer` returns an error for a `Built` with fog volumes and a resolved sample count above 1 instead of drawing them wrong or not at all.

The general MSAA design (`AAMode`, `ClampSampleCount`, `MSAATarget`, `FXAAPass`) is in [the render3d anti-aliasing note](../feature/2026-11-24-render3d-anti-aliasing.md).

## Alternatives considered

- Default the sample count from the device's surface, so a renderer drawing to an MSAA swapchain works without an option: NSGo keeps the surface sample count private (`Device.surfaceSamples`) and has no accessor, and an offscreen `MSAATarget` would still need the option, so the option is the one source of truth.
- Detect a pass whose sample count differs from the renderer's in `Draw` and `DrawSky` and report an error: `gpu.RenderPass` exposes neither its attachments' formats nor their sample counts, so the renderer cannot see the mismatch; the docs state the contract instead.
- Have `NewRenderer` pick the sample count from `Built.Environment.Antialiasing` when the option is zero: a renderer drawing to a 1x swapchain would then draw nothing for any scene that asks for `msaa4x`, which is the silent failure this change removes. The caller decides, because it creates the target.

## Consequences

A `Renderer` draws into a 4x target when told its sample count, and `environment.antialiasing` reaches the caller as an `AAMode`. A renderer created without the option still draws nothing into a multisampled pass, and nothing reports it, until NSGo exposes the pass's or the surface's sample count. Scenes with local fog volumes stay single-sampled; making them multisampled needs a resolved depth copy for the fog volume pass.

## Testing

- `TestLevelRendersIntoMultisampledTarget` renders the test project's level at 1x and on a 4x software swapchain with `SampleCount: 4`, and checks the 4x image covers about as many non-clear pixels as the 1x one and matches it away from edges. Before the fix the 4x image is only the clear colour.
- `TestEnvironmentAntialiasingSelectsSampleCount` checks every `environment.antialiasing` value maps to its `AAMode`, and renders an `msaa4x` scene with a gradient sky and a box at the mode's sample count, so the sky pipeline is covered too.
- `TestRendererRefusesMultisampledFogVolumes` checks `NewRenderer` refuses fog volumes with `SampleCount: 4`.
