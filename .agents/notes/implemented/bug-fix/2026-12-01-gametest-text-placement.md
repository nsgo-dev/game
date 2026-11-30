# Agent Note: Preserve recorded text placement in RenderOps

Status: implemented

## Problem

`gametest.RenderOps` replayed every text operation as fill text at the raw X/Y point. It ignored the recorder's alignment and baseline offsets and dropped `StrokeText` operations.

## Decision

The replay handles `DrawFillText` and `DrawStrokeText`, selecting the matching fill or stroke colour and applying the recorded X1/Y1 offsets before bitmap rasterization.

## Alternatives considered

- Recompute text metrics in the replay: rejected because the recorder already resolves alignment and baseline placement and the bitmap fallback has no native font metrics.

## Consequences

Centered, end-aligned, and non-alphabetic-baseline text follows runtime placement, and outlined bitmap text produces pixels. Glyph coverage remains the existing 5x7 table.
