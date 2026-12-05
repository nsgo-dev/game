# Agent Note: Apply scene environment glow through the HDR post target (#3237)

Status: implemented

## Problem

`scenemodel.Build` resolves `environment.glow` into `Environment.Bloom` and `HasBloom` ([glow resolution](2026-12-05-environment-glow-resolution.md)), but nothing in `scenemodel` drew it, so `RenderImage` and `game render` returned the image without glow. A first attempt ran the CPU `postfx.Bloom` reference over the 8-bit image after the in-shader tone map: it clamped `threshold` to 1, measured brightness on sRGB-encoded values, dropped `softKnee` and `halfRes`, re-read the raw document instead of the validated config, and dereferenced `doc.Environment` without a nil check, so a scene without an `environment:` block panicked. Bloom must run on linear HDR color before the tone map for a threshold above 1 to select HDR emissive surfaces.

## Decision

`scenemodel.PostTarget` ([HDR post target](2026-12-05-scenemodel-hdr-post-target.md)) owns a `render3d.BloomPass` configured with `Built.Environment.Bloom` and a second color-only `render3d.HDRTarget` when `Built.Environment.HasBloom` is true. `PostTarget.RecordBloom(rec)`, called with the scene's encoder after the scene pass, extracts, blurs and composites the HDR color into the second target, and `Resolve` tone-maps that target instead of the scene target. `Resolve` returns an error when `RecordBloom` did not run since the previous `Resolve`, so a caller that forgets it gets an error instead of a stale frame. `Resize` and `Close` cover the bloom pass and the second target. For a scene without glow, `RecordBloom` records nothing and `Resolve` behaves as before, so existing output stays byte-identical.

`RenderImage` takes the HDR path when a lit render has `HasBloom` (in addition to `environment.adjustments` or `RenderImageOptions.HDR`), and calls `RecordBloom`. An unlit render without `RenderImageOptions.HDR` keeps the in-shader path and draws no glow, as the editor's unlit view does. The gate reads the resolved `built.Environment`, which is safe for a scene without an environment block.

## Alternatives considered

- **CPU `postfx.Bloom` after the in-shader tone map**: needs no extra GPU resources, but clamps the threshold to [0, 1] and works on display-encoded color, so it cannot match what a GPU integration draws from the same scene file. Rejected, and removed from `RenderImage`.
- **Compose glow through `render3d.PostStack3D`**: it already chains bloom with SSAO and depth of field, but it owns its own color and depth targets and writes display output, so it would replace the post target's HDR target and tone map rather than extend them. Deferred until SSAO and depth of field are wired to scene files.
- **Composite the glow back into the scene target in place**: saves one HDR texture, but `BloomPass.Apply` refuses a destination that is also its input.

## Consequences

- **Benefits**: authored glow reaches `RenderImage` and `game render` with the validated threshold, soft knee, radius and half-resolution settings on linear HDR color, together with color adjustments and the LUT, and with MSAA through the HDR target's resolve texture.
- **Costs**: a glowing scene's post target holds one more HDR texture plus the bloom ping-pong targets, and `RenderImage` rebuilds them per call (#3191). The interactive `scenemodel.Renderer` used directly and the editor viewport still draw no glow, which remains open under #3237. `RenderImage` does not apply a quality preset, so it draws glow whenever the scene has it; callers that build a `PostTarget` themselves honor `quality.Preset.AllowBloom` by passing a `Built` whose environment went through `Environment.ForQuality`.
- **Testing**: `pkg/scenemodel/render_image_test.go` checks that a threshold of 1.5 draws a halo on sky pixels outside the lit box's silhouette while a far corner stays unchanged, at 1 and 4 samples; that a threshold above every pixel leaves the frame equal to the HDR render without glow; that a scene without an environment block renders; and that unlit shading draws no glow. `pkg/scenemodel/post_target_test.go` checks that `Resolve` without `RecordBloom` fails and that a glowing target survives `Resize`.
