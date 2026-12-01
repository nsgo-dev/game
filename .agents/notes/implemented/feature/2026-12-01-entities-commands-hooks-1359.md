# Agent Note: Entities deferred commands and lifecycle hooks

Status: implemented

## Problem

`World.Spawn`, `World.Destroy`, `Store.Set` and `Store.Remove` mutate component sparse sets immediately. Query callbacks (`Each1`..`Each4`, `Each1Without`, `Each2Opt`, `Store.Each`) could safely destroy only the entity they were handed, forcing callers to keep hand-written destroy lists across systems. Meanwhile `Scheduler.Step` had no command flush point between systems or at step end, and games had no public lifecycle hooks (`OnSpawn`, `OnDestroy`, `OnAdd`, `OnRemove`) to release sprites, audio voices or physics bodies when entities or components leave the world.

## Decision

`World` embeds a reusable `Commands` buffer (`World.Commands()`) backed by an ordered command ring (`cmdEntry`) plus per-component-type generic value queues (`typedCmdQueue[T]`), avoiding interface boxing and closure allocations so steady-state `Spawn`, `Destroy`, `SetLater[T]`, `RemoveLater[T]`, `Defer` and `ApplyCommands` perform zero heap allocations.

### Command application and reserved handles

- `World` replaces `alive []bool` with a 1-byte `states []uint8` (`slotDead`, `slotAlive`, `slotReserved`, `slotDestroying`).
- `Commands.Spawn(p *Prefab)` reserves a slot in `slotReserved` immediately and returns its generational `Entity` handle. Before `ApplyCommands`, `Alive(e)` is `false` and `Count`, `Each`, `Snapshot` and direct `Set` ignore it, while immediate `World.Spawn()` never reuses the reserved slot.
- `World.ApplyCommands()` executes recorded commands in strict FIFO record order and returns the number of commands executed. Commands recorded while applying (from `Defer` callbacks or lifecycle hooks) append to the queue and run in FIFO order before `ApplyCommands` returns; re-entrant `ApplyCommands()` calls return `0` and let the outer loop drain. If a command panics, any unapplied reserved handles are released with bumped generations so slots never leak.
- `Scheduler.Step` calls `w.ApplyCommands()` immediately after any system registered with `FlushAfter()` (only when that system actually ran, not when skipped by `RunIf`) and again after the last system finishes.
- `Clear`, `Reset` and `Restore` discard pending commands and advance the generation of every non-dead slot (including `slotReserved`) so discarded reserved handles never alias future spawns.

### Hook ordering and query safety

- `World.OnSpawn`, `World.OnDestroy`, `OnAdd[T]` and `OnRemove[T]` run in registration order and each returns an idempotent `remove()` closure. Removal during hook dispatch marks entries nil and compacts once dispatch depth returns to zero; hooks registered during dispatch do not run for the in-progress event.
- `OnAdd[T]` fires only when attaching a component absent on the entity, never when `Set` replaces an existing value.
- `World.Destroy` and `Hierarchy2D.DestroyWithPolicy` share `World.destroy(e, policy)`, which marks the slot `slotDestroying` before hierarchy preparation to prevent re-entrant double-destroy, removes all components from every store first (copying values into reusable per-store scratch slices only when `OnRemove` hooks exist), marks the slot dead with bumped generation, and then fires `OnRemove` for each component followed by `OnDestroy`.
- Under `RemoveCascade`, `Hierarchy2D.prepareRemove` collects descendants in iterative post-order DFS (children before parents, preserving sibling order) on stack-framed slices of `h.stack` and `h.destroyBuf`, so every child runs its `OnRemove` and `OnDestroy` hooks strictly before its parent even under re-entrant destroys. Under `RemoveDetach` and `RemoveDetachKeepWorld`, children stay alive and do not fire destroy hooks.
- Every store query (`Store.Each`, `Each1`, `Each1Without`, `Each2`, `Each2Opt`, `Each3`, `Each4`) tracks `iterDepth` on each queried store and `World.queryDepth`. Hooks never execute while the same store is being queried: if a callback mutates a queried store directly, hooks enqueue into a reusable FIFO deferred-hook buffer (with per-store typed value slices) and flush in causal order (`OnRemove` before `OnDestroy`) as soon as the blocking query exits.
- `Clear`, `Reset`, `Restore` (including its internal `Hierarchy2D.Sync()`) and `Dispose` suppress and never invoke hooks; hooks registered on `World` remain active across `Clear`, `Reset` and `Restore`.

## Alternatives considered

- **Closure-backed command buffer (`[]func(*World)`)**: simpler to implement, and covers `SetLater[T]` in one line, but capturing `(e, v)` in a closure or boxing `v` into `any` heap-allocates on every `SetLater` call, violating `pkg/entities`'s zero-allocation hot-loop contract. Per-type generic queues (`typedCmdQueue[T]`) preserve zero allocations without reflection.
- **Forbidding hooks during queries via panic instead of deferring**: panicking would break existing callers that destroy the visited entity directly inside `Each1`/`Each2` once they register an `OnRemove` or `OnDestroy` hook. Deferring hooks until the active store query exits keeps direct single-entity destroy safe while strictly upholding "never during a query of the same store".
- **Updating `template/roguelike2d` to use `Commands`**: `template/*/template` modules are tested in CI with `GOWORK=off` against the published pseudo-version pinned in `go.mod.tmpl`, so adopting unpublished APIs in a template breaks CI until after release. Moving `examples/fieldmedic` (which replaces `github.com/nsgo-dev/game => ../..`) onto `Scheduler` + `Commands` exercises the new API in CI immediately.

## Consequences

- Systems and query callbacks can defer spawns, destroys, component edits and arbitrary `World` mutations with zero steady-state allocations (`BenchmarkCommandsSpawnSetDestroy` and `BenchmarkCommandsQueryDestroy` report `0 B/op, 0 allocs/op`).
- Resource-owning subsystems can reliably clean up via `OnRemove[T]` and `OnDestroy` without wrapping every `Destroy` call, and `RemoveCascade` tears down hierarchies bottom-up.
- Each `Store[T]` carries small hook and scratch slices (nil until used), and `World` stores 1-byte `states` instead of `[]bool` (same memory footprint).

Related: [entity component change journal](2026-11-28-entities-change-detection.md), [entities stale handles on restore and reset](../bug-fix/2026-11-27-entities-stale-handle-restore-reset.md).
