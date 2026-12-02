# Agent Note: Entity LOD scheduling, caps and time slices

Status: implemented

## Problem

`pkg/entities` had deterministic LOD helpers but no scheduler or system around them: every system ran every entity every step, a query could not exclude a component across the wider arities, distance levels had no per-level population cap, and a game that wanted far entities simulated less often had to invent its own step counters, which broke replays when they depended on iteration order or randomness (#1727). The merged helper docs had also been lost from the entities pages in an unrelated merge, so the page described neither the helpers nor the scheduling contract.

## Decision

- `Each2Without` and `Each3Without` mirror `Each2` and `Each3`, driving the smallest included store and checking exclusion membership in O(1), so exclusion costs the same as inclusion and still allocates nothing.
- `LODSystem.Update` resolves each carrying entity from its nearest viewer with the merged `ResolveLOD` hysteresis, then applies caps after distance: the farthest entities over a level's cap drop one level, and equal distances demote the larger `Entity` handle. One global farthest-first sort is built only when a capped level overflows, and every level scans that same order, so cascades are deterministic and no per-level re-sort is needed. Levels past `Caps` and entries that are zero or negative are uncapped.
- `LODSystem.Simulate` keeps `Steps` and `Pending` (accumulated dt) in the `LOD` component. A level change makes the entity due immediately and hands the accumulated dt over exactly once, so the entity neither freezes nor jumps; an entity entering full rate updates that step. Because the cadence state is component data, registering `LOD` with `RegisterCodec` makes a reloaded world continue on the same schedule instead of restarting its counters.
- `Scheduler.Slices(k)` runs a system every step and sets `World.Slice` for it: the slice index is `step % k` and `Delta` is the dt summed since that slice last ran, accumulated on the scheduler entry even across disabled steps. `Each1Slice`, `Each2Slice` and `Each3Slice` visit only entities whose `SliceOf` handle hashes to the current slice, so each entity is visited once per k steps with the summed dt. The hash is a fixed 64-bit mix of the generational handle: stable per live entity, unaffected by despawns or store order, and spreading a wave spawned on one step across k steps.
- `NearestViewerDistance` uses `math.Sqrt(dx*dx+dy*dy)` instead of `math.Hypot`: the inputs are `float32` widened to `float64`, so the squares cannot overflow and Hypot's scaling is unnecessary; the change removes the dominant cost of resolving 5,000 levels per step.

## Alternatives considered

- Per-entity pending dt for pure slices without component storage: rejected because the package has no per-entity scratch space outside components, and a scheduler-side map keyed by entity would allocate and break determinism across despawns. `Slices` therefore uses the one accumulated dt shared by every entity of the slice, while `LODSystem.Simulate` keeps exact per-entity dt in `LOD` where a cadence actually differs per entity.
- Random slice assignment or iteration-order modulo: rejected because despawns would reshuffle every other entity and replays would diverge.
- Sorting candidates per capped level on every step: rejected after benchmarking; counting first and sorting once only on overflow (one global farthest-first order) halved `Update` to about 160 µs for 5,000 entities with two caps, and uncapped resolution to about 120 µs.
- Carrying the slice phase in the world snapshot: rejected because the scheduler owns the step counter and the snapshot format stores components only. The docs state that exact continuation of `Slices` requires saving on a k-step boundary and rebuilding the schedule, while `LOD`-based cadence is snapshot-safe.

## Consequences

Games opt entities and systems into LOD one at a time; systems that must see every entity (broadphase, health, replication) keep using plain queries. `LOD` gained a `Pending` field, which is additive and serializes as one number. The new benchmarks (`BenchmarkCrowd5000FullRate` and `BenchmarkCrowd5000LOD` in `pkg/entities`) measure about 13.3 ms versus 4.2 ms per step for 5,000 agents on the build machine, so the cadenced path fits a 16.6 ms budget where full rate does not; the zero-allocation tests keep the per-step hot paths allocation-free.

## Verification

- `go tool nsgo test ./pkg/entities/...` covers exclusion filters, slice scheduling and accumulated dt, hysteresis, caps with entity-ID tie-break across cascades, dt across level changes, two identical runs, snapshot reload with `LOD` registered, and zero-allocation Update/Simulate/query paths.
- `go tool nsgo test -bench 'BenchmarkCrowd5000|BenchmarkLODSystemUpdate5000|BenchmarkEach2Without5000' ./pkg/entities/` reports 0 allocs/op for every path.
- `go tool nsgo check` and `bun run verify-notes` pass.
