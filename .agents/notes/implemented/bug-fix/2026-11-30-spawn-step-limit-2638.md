# Agent Note: A spawn director spreads a refilled cap and stops allocating per step

Status: implemented

## Problem

`spawn.Director.Step` (`pkg/spawn/spawn.go`) advanced `elapsed` on every call and emitted every spawn that had come due, up to `MaxLive`, in that one call. A survivors-like steps one director per area of an endless map, so a director can keep stepping through a stretch where the game does not want spawns, and the due count grows unchecked. When room opens, one step returns everything the cap allows, all placed on the same ring at the same instant. A game hits this the first time it walks into a new area: the report on #2638 saw 76 monsters in a single tick after four minutes in the first area, which lands them on top of each other and can kill the player before they can react. The same step also allocated a new `[]Spawn` on every call that emitted anything, which is the only steady-state allocation left in an otherwise allocation-free fixed step (about 0.24 mallocs per tick in the report).

## Decision

Three additions to `Director`, none of which changes the wave document or its version:

- `SetMaxPerStep(n int)` caps how many spawns one step emits; `0` (and any negative value) removes the cap. Spawns a step holds back stay due, so later steps emit them as room opens, and the total over those steps is the total that was due.
- `SkipDue() int` marks every spawn that is due at the current elapsed time as done, including the ones the cap or the per-step limit held back, and returns how many it dropped. A game that keeps a director stepping while it wants no spawns calls this so the backlog does not arrive later.
- `AppendStep(dst []Spawn, dt float64, view Rect, target Vec2) []Spawn` is `Step` writing into `dst` and returning the extended slice. `Step` calls it with `nil`, so the two can never disagree, and a game that reuses one buffer allocates nothing while it emits.

Both limits share one computed room under the cap: the step emits at most `MaxLive - Live` spawns, further reduced by `MaxPerStep` when that is set. The per-step cap is runtime configuration like the document, not simulation state, so it is not part of `State` and `SetState` does not restore it; a game that changes it calls `SetMaxPerStep` when it builds the director. `Step` returns `nil` rather than an empty slice when nothing is due, which is what `AppendStep` with a `nil` buffer produces.

## Alternatives considered

- A `maxPerStep` field on the document. It would be authored data and would survive a save, but the field would have to join the versioned schema, which refuses unknown fields, so the format version would bump for a value a game tunes per area at run time. The report's own workaround passes a fake live count, which is a runtime decision, so the runtime setter matches the use.
- A document flag that expires spawns the cap blocks. It would make the backlog drop without a call, but it cannot distinguish "the game wants no spawns right now" from "the cap is full", and it costs the same format bump.
- Keep `Step` as it is and document a buffer-reuse pattern with a caller-owned slice. The per-step limit still has to live somewhere, and `AppendStep` is the form the repository already uses elsewhere, such as `loot.Roller.AppendRoll`.

## Consequences

Existing callers are unaffected: `Step` keeps its signature and its behavior when `MaxPerStep` is unset, and `SkipDue` drops nothing unless a game calls it. Two limits mean a game sets the per-step cap and the cap refill together instead of faking a live count. The allocation guarantee holds only when the caller passes a buffer with capacity for the step's spawns and re-slices it to zero length; `Step` still allocates like before. Determinism is unchanged: the stream is drawn only for emitted spawns, ties stay in document order, and `State` still round-trips elapsed time, the next index per group, live count and random state.
