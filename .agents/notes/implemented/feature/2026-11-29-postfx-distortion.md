# Agent Note: PostFX distortion regions

Status: implemented

## Problem

Shockwaves, heat haze, refraction and mirror bands need the regions they distort each frame, and a renderer reading them must see the same list in the same order on every run, without the gameplay code that produces them being able to grow the list without bound or change it while a frame is being drawn.

## Decision

PostFX now exposes a bounded, deterministic distortion-region collection in view coordinates. It is renderer-facing data and does not mutate simulation state.

## Alternatives considered

- Storing regions on the game's scene objects: not taken, because the regions are draw-time data and keeping them in simulation state would let rendering change what a replay records.
- An unbounded list: not taken, because a shader pass that reads the regions binds a fixed number of them; `NewDistortion` takes a cap and `Set` keeps the first regions up to it.

## Consequences

`Distortion.Set` copies the regions and truncates them at the cap in insertion order, and `Regions` returns a copy, so neither side can change the other's slice. No effect in `postfx` reads the regions yet, so they distort nothing on their own until a renderer pass consumes them.
