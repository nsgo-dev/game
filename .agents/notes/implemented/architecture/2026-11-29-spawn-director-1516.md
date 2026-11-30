# Agent Note: Deterministic spawn director core

Status: implemented

## Problem

Each shooter template owns a different wave format and spawn loop. Designers cannot reuse schedules, and spawns outside the camera or live-enemy caps are implemented inconsistently.

## Decision

`pkg/spawn` defines a strict versioned YAML `Document` of timed waves and groups. `Director.Step` advances elapsed time, emits deterministic `Spawn` values through a supplied `random.Stream`, enforces `maxLive`, and leaves entity creation to the game. `RingPosition` places events outside a view rectangle, and `State` captures elapsed time, group progress, live count and random state for saves and replays.

The first version capped only the spawns of one step, so a game that did not call `SetLive` every frame exceeded `maxLive` over a few steps; a group with no `interval` spawned one enemy instead of `count`; the ring radius was half the view's diagonal around `target`, which lands inside the view whenever `target` is off center; and `Validate` let NaN and infinite times through. Now `Step` adds each emitted spawn to the live count and the game lowers it with `SetLive` as enemies die, a group without an interval spawns its whole count at once, the radius is the distance from `target` to the view's farthest corner plus `ringRadius`, and `Parse` refuses non-finite values and trailing documents with `*loaderr.Error` paths. `Spawn.Wave` is the wave's index in the file, not in start-time order.

Held-back spawns used to come out all at once: `Step` kept every due spawn the cap blocked and released all of them, up to `maxLive`, on the first step with room, so a survivors-like whose live count sat at the cap, or that stepped a director while it did not want it to spawn, got dozens of enemies on one ring in one frame (#2638). The optional `maxPerStep` (0 means no limit, omitted when 0 so existing files keep their bytes) bounds how many spawns one call emits and leaves the rest due. `SkipDue` marks everything due at the current time as done, for a game that wants to drop a backlog instead of delaying it; it draws nothing and leaves `Live` alone, and `State` already captures its effect through `Next`. `AppendStep(dst, ...)` appends to a caller's buffer so a fixed step can spawn without allocating; `Step` is `AppendStep` on a fresh empty slice and keeps returning a non-nil slice.

## Alternatives considered

### Move one template's wave type into the package

That would preserve only one game's fields and force other genres to adapt around it. A small generic schedule keeps the director independent of entity or rendering packages.

### Let the director create entities

Entity ownership differs across scene, ECS and plain-struct games. Emitting plain events preserves that boundary and keeps scheduling deterministic.

### Expire held-back spawns automatically instead of SkipDue

A document flag that drops spawns the cap blocks would make the default behaviour depend on a setting most games never read, and it cannot express "this director was paused while the player was elsewhere", which is about the game's state, not the cap. An explicit call keeps the default (delay, never drop) and puts the drop where the game knows why.

### A per-second spawn rate instead of a per-step limit

A rate would be independent of the step frequency, but it needs its own accumulator in `State` and a rounding rule. Games step the director from a fixed-step loop, where a per-step count is exact and simple; the field's doc comment says the allowed rate scales with the step rate.

### Count only the game's SetLive reports toward the cap

That keeps `Live` equal to the game's own count, but a game that reports only when enemies die, or once a second, would get more than `maxLive` enemies. Counting emitted spawns makes the cap hold with any reporting rate.

## Consequences

Shooters and survivors-like games can share deterministic scheduling and cap logic. Curves, spawn shape catalogs, rewards and migration of existing templates remain follow-up integrations for the broader issue.
