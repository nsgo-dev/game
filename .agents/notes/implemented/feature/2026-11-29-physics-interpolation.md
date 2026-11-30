# Agent Note: Fixed-step physics interpolation

Status: implemented

## Problem

`game.Loop` updates at a fixed rate and draws at the display's rate, so a camera moved in `Update` jumped from one step's pose to the next on a 120 Hz display unless every game kept the previous pose and blended it with `alpha` itself.

## Decision

`tilemap.Camera` retains its previous fixed-step pose and exposes deterministic interpolation and reset methods; rotation interpolates along the shortest arc so a turn across ±π does not spin the long way. Rendering callers can interpolate without mutating simulation state. Physics bodies and scene objects were not changed: the pull request that added this note described rigid-body support it did not contain.

## Alternatives considered

- Interpolating inside `Camera` fields, so `X` and `Y` hold the drawn pose: not taken, because the simulation would then read a blended pose and replays would no longer be deterministic; `InterpolatedPose` returns the pose to draw and leaves the camera unchanged.
- Interpolating rotation linearly: not taken, because a turn from just below π to just above −π would spin almost a full circle in one frame; rotation takes the shortest arc.
- Interpolating `Zoom` as well: not taken, so a zoom change applies on the step it is made.

## Consequences

A game calls `BeginStep` before each fixed update that moves the camera, draws with `InterpolatedPose(alpha)`, and calls `ResetInterpolation` after a teleport or a cut so the view does not sweep across the level. Before the first `BeginStep` the current pose is returned, so a caller that never opts in draws exactly what it drew before. Rigid bodies and scene objects still have no interpolation.
