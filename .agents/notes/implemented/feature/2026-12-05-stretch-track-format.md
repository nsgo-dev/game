# Agent Note: Add stretch track format

Status: implemented

## Problem

Timeline files cannot say "this object spans from where it is to that object" (#3256). Authors key rotation and scale by hand, and the keys drift as soon as either end's motion changes. The pose solver is a separate slice; this change defines and validates the file format first so the schema, docs and tools can rely on it.

## Decision

`stretch` is a built-in track kind (`TrackStretch`, listed in `builtinTrackKinds`). The track names an `object` and optionally an `axis` (`x`, `y` by default, `z` or their negatives), a `volume` and a finite positive `restLength`; each clip names exactly one goal, `target` or a finite `targetPos`, and may set a finite `bulge`. Clips take `easeIn`, `easeOut` and `easing` checked by `checkEaseBlend`, as on `ik` clips, and refuse `hold` and every field of another track kind. `object`, `axis`, `volume` and `restLength` are refused on other tracks, and `bulge` on other clips. Like `ik`, the track is 3D only.

`volume` names the axes that shrink as the object stretches: `xy`, `xz`, `yz`, `x`, `y`, `z` or `none`. It must not name the stretch axis, and omitted it means both axes other than `axis`. This makes the field mean the same thing for every axis instead of only for the default `y`.

Until the solver lands, `NewTimelinePlayer` refuses any cutscene with a `stretch` track ("stretch tracks are not playable yet") and `game check` reports each such track, so a file that parses is never played with the track silently skipped. The docs and changelog describe the track as format only.

## Alternatives considered

- A game-registered custom track keeps the core format unchanged, but `Parse` and `game check` in tools that do not register it refuse the file, so headless tools cannot share it.
- Leaving `stretch` out of `builtinTrackKinds` sends it down the player's custom-kind path, which fails with "track kind is not registered" and makes the editor treat it as a custom track.
- Letting the player skip `stretch` tracks as a no-op would let a cutscene play visibly wrong with no error; refusing by name points at the missing feature.
- Keeping `volume` to `xz`, `x`, `z` and `none` matches the issue text, but those names contradict any stretch axis other than `y` (`axis: x` with `volume: x` would compensate the axis being stretched).

## Consequences

The format, schema and docs are fixed before the solver, so the solver slice only adds runtime code, removes the player refusal and the `game check` report, and adds the scene checks (object and target exist, version 4+ 3D scene) together with them. Until then a project that uses the track fails `game check` and cannot be played, which is the intended cost of shipping the format first. `tooling/refs` does not yet list `object` as a scene object reference; renaming the object does not rewrite it.
