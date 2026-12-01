# Agent Note: Starburst and the RTS template adopt the spatial target queries

Status: implemented

## Problem

The [spatial nearest queries](2026-11-30-spatial-nearest-1515.md) landed, but Starburst's auto-aim and the rts2d template's fighter targeting still scanned every entity. Starburst also kept an intrusive 16×9 collision grid beside the scan, so moving targeting onto `spatial.Hash` without sharing the collision index would add a second per-frame rebuild.

## Decision

Starburst replaces the intrusive collision grid with one `spatial.Hash[uint64]` rebuilt after enemy movement. Enemy ids are stable serials assigned on spawn and never reused; a separate id-to-slot map is updated by the in-place compaction of the enemy slice, so a query made before the next rebuild never resolves a stale slot. Bullets query the same index with `QueryCircle` and finish with the exact circle test, and auto-aim uses `Nearest` on it. A length mismatch between the index and the enemy slice, which happens when a caller replaces the slice wholesale, forces a rebuild before the query.

The rts2d template indexes every entity by pointer in a lazily rebuilt `spatial.Hash[*entity]`, once per step on the first fighter query. Entity pointers survive movement and removal, so there is no id map. The team, alive and fog-visibility filter runs as the `Nearest` accept callback, and the sight limit is widened by the querying unit's radius because the index measures to entity bounds.

## Alternatives considered

- Keep the intrusive grid for bullets and add a second hash only for targets. This preserves the old collision tie order exactly, but pays two O(n) index builds every step, the cost the nearest note named as the reason adoption waited.
- Key the Starburst hash by enemy slot index. This needs no id map, but compaction renumbers slots, so an entry would resolve to the wrong enemy between a rebuild and the next step's query.
- Rebuild the rts2d hash eagerly at the start of every step. This is simpler, but misses units trained earlier in the same step that the old scan could see, and pays the cost on steps where no fighter scans.

## Consequences

Both call sites now share the public index, so gameplay tests exercise the queries. Starburst's steady-state 1000-sprite step still reports zero allocations. Ties follow insertion order, which matches the old scan's preference for the first enemy in spawn order, but distances are measured to bounds: a mixed-size pair can swap which one counts as nearer, and a diagonal sight check is marginally more generous than the old centre-minus-radii gap.
