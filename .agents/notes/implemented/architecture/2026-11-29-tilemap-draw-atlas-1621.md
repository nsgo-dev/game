# Agent Note: Tilemap DrawAtlas batching

Status: implemented

## Problem

Plain tilemap layers emitted one image operation per visible tile, even when compatible tiles shared a tileset image. This multiplied draw operations on mobile and web targets.

## Decision

`Tilemap.SetAtlasBatching(true)` enables `DrawAtlas` runs for compatible tiles in orthogonal, projected and chunked layers. Tinted and flipped tiles flush separately, while animated tiles use their current frame rectangles and remain batchable when they share the same texture.

## Alternatives considered

### Keep per-tile draws everywhere

This preserves existing operation traces, but leaves the measured operation explosion unchanged for large layers. It is rejected for the opt-in path.

### Enable batching by default

This would improve operation counts without a caller change, but could alter operation ordering for callers that inspect drawing operations. The feature remains opt-in until that compatibility boundary is intentionally changed.

## Consequences

Compatible layers can reduce thousands of image operations to one atlas run per tileset and reuse scratch buffers without steady-state tilemap allocations. Callers must opt in, and incompatible tiles retain the existing per-tile path.
