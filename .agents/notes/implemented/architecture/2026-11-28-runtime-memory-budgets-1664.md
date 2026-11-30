# Agent Note: Runtime memory and asset budgets

Status: implemented

## Problem

A game had no declared place for the memory it may use: the Go soft memory limit and GC target were left at the runtime's defaults on every platform, although a phone or a browser tab holds far less than a desktop, and `assets.Manager` loaded groups however large their decoded images and sounds were.

## Decision

`game.yaml` now carries `runtime.memory`, with per-platform Go soft limits and an optional GC target. `File.ApplyRuntime` applies the current target through `runtime/debug`.

`assets.Manager` enforces estimated decoded bytes at load completion, reports a typed budget error, and can release groups explicitly marked evictable when memory pressure is simulated.

## Alternatives considered

- One memory limit for every platform: not taken, because the limit that suits a desktop is too high for iOS, Android or the web; `limitMB` is keyed by the platform names `nsgo.yaml` uses, and a platform without an entry keeps the runtime's limit.
- Releasing any loaded group under pressure: not taken, because releasing a group the current scene draws from breaks the scene; only groups marked with `Group.SetEvictable` are released, in load order, and only until the manager is within budget again.
- Measuring real heap use per group: not taken, because a group's decoded size is already known from its loaded assets (`Group.Stats().Bytes`) while heap use is shared across groups and changes with GC timing.

## Consequences

A load that would take a group or the total past its budget fails with `*MemoryBudgetError`, naming the group and both sizes, instead of loading. The limits are opt-in: `SetBudget` with values of 0 or less and a `game.yaml` without `runtime.memory` change nothing. Nothing in the layer calls `File.ApplyRuntime` or `Manager.MemoryPressure` on its own; the game calls the first at start-up and the second when the platform reports memory pressure.
