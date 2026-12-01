# Agent Note: Deterministic parallel ECS queries and ordered reductions

Status: implemented

## Problem

`pkg/entities` stores each component type in a dense typed sparse set (`Store[T]`), which is ideal for data-oriented inner loops, but every query (`Each1`–`Each4`, `Each1Without`, `Each2Opt`) ran strictly on a single goroutine. Heavy per-entity systems that update each entity solely from its own components and read-only shared data—such as RTS crowd steering, boids, projectile integration, or animation sampling—left multi-core desktop and mobile CPUs idle. Hand-written goroutine fan-outs over `Store[T]` risk racing with spawns/removals, allocating per-chunk closures or buffers every tick, and breaking replay/rollback determinism whenever reductions sum floating-point values in goroutine completion order. Meanwhile `js/wasm` is single-threaded and must produce identical results without goroutines or allocations (#1638).

## Decision

`pkg/entities` provides `ParEach1`–`ParEach4`, `ParReduce1`–`ParReduce4`, `ParOptions`, `DefaultParChunkSize` (64), and `ErrParallelMutation`.

### Deterministic chunking and ordered reductions

- Every parallel query drives from the smallest queried sparse set (breaking ties in type-parameter order, matching `Each1`–`Each4`) and partitions its dense slice `[0, n)` into contiguous chunks of `ChunkSize` entries (`DefaultParChunkSize` when `<= 0`). Chunk boundaries depend solely on dense order and `ChunkSize`, never on `Workers` or `runtime.GOMAXPROCS(0)`.
- `ParReduce1`–`ParReduce4` fold each chunk from the zero value of `R` into one partial result per chunk, skip chunks with zero matching entities, and combine non-empty chunk partials strictly in ascending chunk order `0..numChunks-1` on the caller goroutine.
- The serial path (`Workers == 1`, `numChunks == 1`, or `js/wasm`) executes the exact same chunk boundaries and left-to-right `combine` calls inline on the caller goroutine with zero allocations, guaranteeing bit-for-bit identical floating-point and order-sensitive reductions across `Workers = 1, 2, 4, 8` and WebAssembly.

### Fixed bounded pool, zero steady-state allocations, and web fallback

- On `!(js && wasm)` (`par_pool_native.go`), `ParOptions{Workers: 0}` resolves to `runtime.GOMAXPROCS(0)`, and any requested worker count is clamped to `max(64, runtime.GOMAXPROCS(0)*2)`. The caller goroutine participates alongside up to `min(workers, numChunks) - 1` persistent helper workers acquired non-blockingly from a lazily grown LIFO pool (`globalParPool`).
- Because acquisition never blocks when all pool workers are busy and the caller always drains remaining chunks via an atomic chunk counter, nested parallel queries and concurrent `World`s can never deadlock.
- Workers return to the idle pool before decrementing the job completion counter so the caller's next call immediately finds warm workers. Job descriptors (`parJob`) and per-type generic runners (`parEach*Runner`, `parReduce*Runner`, including reusable `partials []R` and `hasPartial []bool` buffers) are recycled through bounded mutex-guarded free-lists (`parRunnerPools` keyed by zero-alloc `typeKeyOf[T]()`) rather than `sync.Pool`, eliminating GC-cycle allocation spikes and keeping steady-state calls at `0 B/op, 0 allocs/op` even under `-race`.
- On `js && wasm` (`par_pool_wasm.go`), `parWebSerialOnly = true` is a compile-time constant with zero `sync`/`runtime` imports, so the Go compiler dead-code-eliminates all pool and runner paths and runs every call inline with zero goroutines and zero WebAssembly binary-size overhead.

### Structural mutation contract and panic safety

- `World` tracks active parallel queries in an `atomic.Int32` (`parDepth`), and `World.queryDepth` and `Store[T].iterDepth` are `atomic.Int32` so read-only queries (`Get`, `Has`, `Alive`, `Count`, read-only `Each*`, nested read-only `ParEach*`) run concurrently without data races.
- Every structural mutation entry point (`World.Spawn`, `Destroy`, `Clear`, `Reset`, `Dispose`, `Restore`, `ApplyCommands`, `ChangeTick`, `OnSpawn`, `OnDestroy`, `DecodeComponent`, `PatchComponent`, `RemoveComponent`, `RegisterCodec`, `Set`, `Remove`, `Store.Set`, `Store.Remove`, `Component` store creation, `OnAdd`, `OnRemove`, `MarkChanged`, `Mut`, `Commands.Spawn`/`Destroy`/`Defer`/`SetLater`/`RemoveLater`, and mutating `Hierarchy2D` operations) checks `World.forbidParallelMutation` before modifying any non-atomic state.
- Under `//go:build !release` (`par_guard_dev.go`), `forbidParallelMutation` panics immediately with an actionable message; under `//go:build release` (`par_guard_release.go`), the panic branch is compiled out and the mutation is refused cleanly (returning `Zero`, `0`, or `ErrParallelMutation`). Deferred structural changes use `ParReduce*` (or component flags) followed by `World.Commands()` after the parallel query returns ([deferred commands and hooks](2026-12-01-entities-commands-hooks-1359.md)).
- Worker chunk execution wraps `runChunk` in `recover()`, signals other workers to stop claiming new chunks, records the earliest chunk's panic deterministically, waits for all in-flight workers to return to the pool, cleans up runners and depth counters via `defer`, and re-panics on the caller goroutine without leaking goroutines or wedging `parDepth`/`queryDepth`/`iterDepth`.

## Alternatives considered

- **Using `sync.Pool` for `parJob` and typed runners**: simpler by a few dozen lines, and zero-alloc between GCs, but Go clears `sync.Pool` on every GC cycle (causing frame-hitch allocation spikes in 60 fps games) and intentionally drops 25% of `Put` calls under `-race` (breaking deterministic zero-alloc tests under `GOFLAGS=-race`). Bounded LIFO free-lists (`maxParRunnerFreeList = 16`, clearing slices before return) stay at `0 allocs/op` across both GC and `-race`.
- **Allowing `World.Commands()` mutations directly from parallel callbacks under a mutex**: avoids a follow-up serial recording loop, but concurrent `Commands.Spawn` mutates `World.states`/`gens`/`free` (racing with `World.Alive`) and records commands in goroutine scheduling order rather than deterministic entity order, breaking replays and rollback. Refusing `Commands` mutation during parallel queries and pairing `ParReduce*` with serial `World.Commands()` preserves strict determinism.
- **Spawning goroutines per call with `sync.WaitGroup`**: avoids a persistent pool, but allocates goroutine descriptors/closures on every frame and adds wake-up overhead on tight ticks. A lazily grown bounded pool sized from `GOMAXPROCS` achieves steady-state `0 B/op, 0 allocs/op`.

## Consequences

- **Benefits**: Heavy per-entity systems scale across cores on desktop and mobile (~3x speed-up on 4096-unit crowd steering in `BenchmarkParEach2Crowd`/`BenchmarkParReduce2Crowd` with `0 B/op, 0 allocs/op`, tracked in `benchmarks/baseline.yaml` and `.github/workflows/quality.yml`), match `Each2` speed with `Workers: 1`, degrade cleanly to inline serial execution on `js/wasm` with no size impact on `examples/caverun`, and guarantee bit-for-bit identical component state and reductions across all worker counts.
- **Costs**: Because `fn`/`part` may execute on worker goroutines on desktop/mobile, closures that capture local variables escape if constructed inside a hot loop; callers should hoist capturing closures outside the frame loop (as `Scheduler` systems already do) for zero allocations. `Store.iterDepth` and `World.queryDepth` use `atomic.Int32` (one atomic add/sub per query, not per entity).

Related: [entities deferred commands and lifecycle hooks](2026-12-01-entities-commands-hooks-1359.md), [four-component entity queries](2026-11-28-entities-each4.md).
