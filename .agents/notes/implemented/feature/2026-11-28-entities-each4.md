# Agent Note: Four-component entity queries

Status: implemented

## Problem

`pkg/entities` stopped at `Each3`. A system reading four components (for example `Transform2D`, `Velocity`, `Collider` and `SpriteRef`) iterated three and called `Get` for the fourth on every entity, paying a sparse lookup and a branch per visit and losing the smallest-store driver whenever the fourth component was the rarest one (#1707).

## Decision

`Each4[A, B, C, D]` in `pkg/entities/query.go` keeps the contract of `Each2` and `Each3`:

- It returns at once when any of the four stores is missing or empty.
- It drives iteration from the smallest of the four dense slices (the first one on ties, so the order for a given world is deterministic) and checks the other three memberships with `denseIndex` in O(1).
- The callback may destroy the entity it was handed. Destroying swap-removes it from every store, so the loop re-reads the driver's dense slice after the callback and only advances when the visited entity is still at the current index, exactly as the hand-written branches of `Each3` do.
- Pointer validity is unchanged: pointers are valid inside the callback until it adds a component of an iterated type.

Instead of four copies of the loop, one per driver as `Each3` has three, the driver is picked once and read through a non-escaping closure that switches on it. The closure does not escape, so the query stays at zero heap allocations; `TestEach4ZeroAllocs` pins that.

## Alternatives considered

### Why not copy the `Each3` shape, one loop per driver?

Four nearly identical loops of about fifteen lines each are easy to get subtly different (an index from the wrong store in one branch), and only one of them runs per call. The switch costs a predictable branch per entity, which `BenchmarkEach4` against `BenchmarkEach3PlusGet` measures.

### Why not always drive from the first component?

That was one draft of this change. It is simpler, but a query whose first component is common (every entity has `Transform2D`) and whose fourth is rare would visit every entity, which is the cost the sparse-set design exists to avoid and the one #1707 names.

### Why not a reflection-based query over any tuple?

It would cover any width in one function, but reflection allocates on the hot path and loses the static types of the callback.

## Consequences

`Each4` has since been moved into generated `pkg/entities/query_gen.go` alongside `Each5`, `Each6`, exclusion filters, optional queries, and typed world resources; see [wide entity queries, optional filters, and typed world resources in snapshots](2026-12-02-entities-wide-queries-and-resources-1707.md).

## Verification

`pkg/entities/query_wide_test.go` checks the intersection and its order with the smallest store in each of the four positions, early stop, a missing store, destroying the visited entity during iteration and zero allocations. `BenchmarkEach4` and `BenchmarkEach3PlusGet` compare the query with the pattern it replaces.
