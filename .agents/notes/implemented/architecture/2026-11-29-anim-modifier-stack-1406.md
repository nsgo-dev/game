# Agent Note: Animation modifier stack

Status: implemented

## Problem

IK and other pose corrections had no shared post-animation ordering or influence contract, so every game rebuilt pose plumbing.

## Decision

Add `anim3d.ModifierStack` with ordered `Modifier` callbacks and clamped per-modifier influences. The stack clones the input pose and applies enabled corrections in declaration order. An influence strictly between 0 and 1 blends each joint from the pose before the modifier toward the pose it produces (`math3d.Transform.Lerp`: linear translation and scale, slerped rotation), so a modifier written for full strength needs no weight of its own; the pose before it is kept in a scratch slice the stack reuses, which makes one stack unsafe for concurrent use.

## Alternatives considered

- Applying modifiers through unordered maps would make animation results nondeterministic.
- Hard-coding IK into the player would prevent look-at, limits and custom modifiers from composing.
- Passing the influence to each modifier and letting it scale its own correction keeps the stack simpler, but every modifier would reimplement the same blend, and a function adapter (`PoseModifierFunc`) has no way to honour it.

## Consequences

Future look-at, CCD, limits and foot-placement implementations share one deterministic entry point. The full rig-bound, zero-allocation modifier stack (`Rig`, `LookAt`, `TwoBoneIK`, `ChainIK`, `FootPlacement`, and YAML `modifiers`) supersedes the initial stub contract in [3D skeleton modifier stack](../feature/2026-12-02-anim3d-modifier-stack-1406.md).
