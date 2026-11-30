# Agent Note: Apply canvas compositing to bitmap text

Status: implemented

## Problem

`RenderOps` applied the active composite mode to shapes and images but bitmap glyphs always used source-over, so text drawn during additive effects diverged from the runtime canvas.

## Decision

`drawBitmapText` receives the replay state's active `core.CompositeOp` and routes each glyph pixel through the same blend helper used by other rasterized primitives.

## Alternatives considered

- Keep bitmap text source-over because it is primarily diagnostic: rejected because text can be part of additive HUD effects and the rasterizer already records the composite state.

## Consequences

Bitmap text now follows `CompositeLighter` and future blend implementations without changing the public `RenderOps` API.
