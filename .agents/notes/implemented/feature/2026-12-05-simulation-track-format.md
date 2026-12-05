# Agent Note: Simulation track format

Status: implemented

## Problem

Timeline cutscenes had no built-in text kind for deterministic rigid-body simulation. A simulation needs a bounded clip window and must remain a 3D-only, target-less track so playback can bind a physics world independently. The format lands before the evaluator (#3264), so a file that uses the new kind must not play silently without its simulated motion in the meantime.

## Decision

The cutscene parser accepts `kind: simulation` tracks with no track target. Clips allow `start`, `duration`, and `hold`, and durations are capped at 60 seconds to bound fixed-step replay. Every other clip field, `easing` and `axis` included, is refused. The format marks simulation tracks as 3D-only: `Parse` refuses them next to 2D actions, `NewTimelinePlayer` refuses them on a 2D scene or a scene older than version 4, and `game check` reports the same scene mismatches and warns when the scene has no `body3d` object.

`hold` keeps the shared `Clip.Hold` meaning and its default of false: an omitted `hold` returns the bodies to their initial snapshot pose after the clip, and `hold: true` keeps the final simulated pose. Issue #3264 proposed a default of true, but `Clip.Hold` is a plain `omitempty` bool, so a default of true would make `hold: false` impossible to write or round-trip, and the same key would mean the opposite on animation and custom tracks.

Until the evaluator and the `Scene3DTarget` physics binding exist, `NewTimelinePlayer` refuses a 3D cutscene with a simulation track with an error on `tracks[i].kind`. That refusal is removed when the evaluator lands.

## Alternatives considered

Registering simulation as a namespaced custom track would avoid a schema change, but each game would then need its own registration and tools could not validate a shared cutscene. Allowing arbitrary clip parameters under `custom` would lose duration and field-path validation. Changing `Clip.Hold` to a `*bool` to get a default of true touches every track kind and the editor for one kind's default. Letting the player ignore simulation tracks until the evaluator lands would play files without the motion they describe and with no error.

## Consequences

Simulation cutscenes round-trip deterministically and reject unsupported or unbounded clips before playback. The parser contract is independent of the physics implementation, so a later evaluator can add snapshot caching and node write-back without changing authored files; it only has to replace the `NewTimelinePlayer` refusal.
