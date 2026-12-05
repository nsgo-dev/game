# Agent Note: Environment glow resolution

Status: implemented

## Problem

Scene environment glow settings were validated but discarded before reaching the renderer. `GlowDoc` declared every field as a plain value with `omitempty`, so a glow block that left a field out could not be told apart from one that set it to zero: `glow: {intensity: 1}` would have meant threshold 0, softKnee 0, radius 0 and full-resolution bloom, which blooms every pixel without blurring it.

## Decision

`GlowDoc.Intensity`, `Threshold` and `SoftKnee` are `*float32`, `Radius` is `*int` and `HalfRes` is `*bool`, as `exposure`, `iblIntensity` and `ssr.roughnessCutoff` already are. Scenemodel resolves the block onto `render3d.DefaultBloomConfig()`: each field the block sets replaces the default, an omitted field keeps it, and an explicit zero is kept. `BlurPasses` always keeps the default. `Environment.HasBloom` is true when the resolved intensity is positive, so `glow: {}` turns glow on with every default and `intensity: 0` turns it off.

`quality.Preset` gains `Bloom *bool` (`bloom` in the quality file) and `AllowBloom`, which follow `Effects` when unset, exactly as `SSR` / `AllowSSR` do, and `Environment.ForQuality` clears `HasBloom` when the preset does not allow it.

Because `GlowDoc` now holds pointers, the scene merger compares and merges it field by field (`glowEqual`, `mergeGlow`) like `SSRDoc`; the generic `ptrEqual` on the whole struct would compare field addresses and report a conflict between two identical blocks.

`scenemodel.Renderer` does not draw glow yet, and the `GlowDoc` comment and docs say so; drawing it is the follow-up that closes #3237.

## Alternatives considered

Keeping the fields as values and treating zero as "use the default" was rejected because an author could then never ask for threshold 0 (bloom everything) or radius 0. Duplicating bloom defaults in sceneformat as `Effective*()` accessors was rejected because render3d already owns `DefaultBloomConfig` and its validation, and two copies of the defaults would drift. Scheduling the pass inside environment construction was rejected because target ownership belongs to the renderer.

## Consequences

The pointer change has to land before the renderer draws glow: after that, changing how an omitted field resolves would silently change how existing scenes render. Code that builds a `GlowDoc` in Go now uses `sceneformat.Float32`, `sceneformat.Int` and `sceneformat.Bool`. Scene files are unchanged on disk, since an omitted field was never written and a set field is written the same way.
