# Agent Note: Adaptive canvas resolution

Status: implemented

## Problem

Before NSGo v0.4.0, the preset's resolution scale applied to buffers games sized themselves. Starburst still filled a display-density canvas on Low, and Auto changed particles and effects as soon as a slow window moved the preset.

## Decision

`quality.Selector` exposes canvas scale and sampling separately from `Preset`. Version 1 quality YAML accepts optional `sampling` per preset and strictly descending `adapt.resolution_steps`. On a slow window, Auto tries the next configured scale above the next lower preset's scale before dropping the preset. Low can use any configured scale below its current scale. The selector skips a warmup period after a scale change and holds a reduced scale until a further reduction, preset change, or player reset.

`Adapt` stores the optional sequence through a pointer so existing Go code can still compare adaptation settings. The selector copies the sequence at construction.

`OnCanvasChange` feeds signals read by `ResolutionScaleFunc` and `SamplingFunc` on Starburst's arena canvas and on every 2D project template's main canvas, so scale changes reach the raster backend while layout and input use the same point coordinates. `OnChange` and `Observe` keep their level-change semantics. The default configuration omits the steps, so existing non-canvas consumers retain their adaptation behavior.

## Alternatives considered

- Apply the intermediate scale by replacing the preset. This could reuse the preset callback but would also change any buffers the game sizes through that preset and run level-change side effects during a scale-only adjustment.
- Express each step as a multiplier relative to the current preset. This would give every preset the same relative ladder but could increase canvas scale when dropping to the next preset. Absolute steps within each interval avoid that jump.

## Consequences

Starburst and all 14 2D project templates reduce fill cost before reducing effects or particles. Starburst's `TestLowCanvasResolutionGolden` verifies the 0.5-scale Low-preset canvas against a deterministic golden PNG, and each 2D template verifies its main canvas scales with device quality. A reduced scale prevents speculative upgrades until Auto is reset. Adapting 3D render targets remains the responsibility of [the 3D dynamic resolution scaler](2026-11-24-render3d-dynamic-resolution.md).
