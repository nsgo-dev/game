# Agent Note: Deterministic spawn director core

Status: implemented

## Problem

Each shooter template owns a different wave format and spawn loop. Designers cannot reuse schedules, and spawns outside the camera or live-enemy caps are implemented inconsistently.

## Decision

`pkg/spawn` defines a strict versioned YAML `Document` of timed waves and groups. `Director.Step` advances elapsed time, emits deterministic `Spawn` values through a supplied `random.Stream`, enforces `maxLive`, and leaves entity creation to the game. `RingPosition` places events outside a view rectangle, and `State` captures elapsed time, group progress, live count and random state for saves and replays.

The first version capped only the spawns of one step, so a game that did not call `SetLive` every frame exceeded `maxLive` over a few steps; a group with no `interval` spawned one enemy instead of `count`; the ring radius was half the view's diagonal around `target`, which lands inside the view whenever `target` is off center; and `Validate` let NaN and infinite times through. Now `Step` adds each emitted spawn to the live count and the game lowers it with `SetLive` as enemies die, a group without an interval spawns its whole count at once, the radius is the distance from `target` to the view's farthest corner plus `ringRadius`, and `Parse` refuses non-finite values and trailing documents with `*loaderr.Error` paths. `Spawn.Wave` is the wave's index in the file, not in start-time order.

`Director.SetMaxLive` replaces the document's `maxLive` at run time, and `MaxLive` reports the cap a step applies; `0` restores the document's value. Survivors-likes grow the cap with difficulty, and before this they had to fake a lower cap by reporting `SetLive(maxLive - room)`, which breaks `Live` as a count of real enemies. Like `MaxPerStep`, the override is runtime configuration and stays out of `State`, so the replay snapshot format is unchanged and a game restoring a snapshot sets it again.

## Alternatives considered

### Move one template's wave type into the package

That would preserve only one game's fields and force other genres to adapt around it. A small generic schedule keeps the director independent of entity or rendering packages.

### Let the director create entities

Entity ownership differs across scene, ECS and plain-struct games. Emitting plain events preserves that boundary and keeps scheduling deterministic.

### Count only the game's SetLive reports toward the cap

That keeps `Live` equal to the game's own count, but a game that reports only when enemies die, or once a second, would get more than `maxLive` enemies. Counting emitted spawns makes the cap hold with any reporting rate.

### Put the live cap in State

That would restore an overridden cap with a snapshot, but it changes the saved format for every game and mixes configuration into replay state. The game already knows its difficulty when it restores, so it can set the cap again, the same contract `MaxPerStep` has.

## Consequences

Shooters and survivors-like games can share deterministic scheduling and cap logic. Curves, spawn shape catalogs, rewards and migration of existing templates remain follow-up integrations for the broader issue.
