# Agent Note: Entity system conditions

Status: implemented

## Problem

Every registered entity system ran every step, forcing state checks inside system bodies and obscuring whether a system actually executed.

## Decision

`RunIf` is a scheduler option storing a `WorldCondition`. Predicates compose with `Not`, `And` and `Or`, are evaluated immediately before the system in resolved order, and a false predicate skips only that system. A nil condition always holds, as it does for `RunIf`, so `Not(nil)` never holds, `And` skips nil entries and holds when empty, and `Or` skips nil entries and does not hold when empty.

## Alternatives considered

Removing systems at runtime would invalidate ordering and allocation guarantees. Keeping conditions in the system body duplicates guards and hides scheduler behavior from tests and diagnostics.

## Consequences

Existing systems remain unconditional. Conditional systems keep deterministic order and zero scheduler allocations per step. System sets, state enter and exit schedules, state-scoped cleanup and profiler adapters remain follow-up work.
