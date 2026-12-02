# Agent Note: Persistent 2D AABB Broadphase, Sleeping Broadphase Skip, and Deterministic Parallel Island Solving

Status: implemented

## Problem

Even after substepping eliminated the four post-step broadphase and narrow-phase passes in `RigidWorld.Step` ([substepped soft solver](../bug-fix/2026-11-28-physics-rigid-substepped-soft-solver.md), [rigid broadphase regression boundary](./2026-11-28-physics-broadphase.md)), `pkg/physics` still rebuilt a full sort-and-sweep proxy slice across all bodies—static and sleeping included—on every `Step`, again in `wakePostStep` whenever any body slept, and again in `updateSensorEvents` whenever any sensor existed (#1714). On 10,000 static or sparse bodies laid out in rows, `broadphase` consumed >80% of step time; on tall stacked columns, 1D X-axis sweep degenerated across shared X ranges.

Meanwhile, `pkg/physics3d` already had separate static and dynamic AABB trees ([physics3d broadphase](./2026-11-25-physics3d-broadphase.md)), but still queried every sleeping body against both trees and ran narrowphase four times per step, and deleted and reinserted `w.cache[k]` entries (>128 bytes) every substep—triggering 8,000 heap allocations (1.66 MB/step) on a 2,000-cube pile. Neither 2D nor 3D supported solving independent constraint islands across multiple worker goroutines.

## Decision

### Persistent dual-tree 2D AABB broadphase (`pkg/physics/rigid_broadphase.go`)

- `RigidWorld` embeds `bp rigidBroadphase2D`, maintaining two deterministic, FMA-free `float64` 2D AABB trees:
  - `staticTree` holds static non-sensor and sleeping non-sensor bodies with tight bounds, lazily materialized as a balanced top-down longest-axis median BVH on the first query and rebuilt only when edits reach `max(64, staticCount/4)`. Static/sleeping bodies never test against each other and are skipped entirely when no active bodies exist.
  - `activeTree` holds awake dynamic, kinematic, and sensor bodies in an SAH/AVL-balanced dynamic AABB tree with `broadphaseMargin2D = 2.0` px fat boxes and `broadphaseDispMult2D = 2.0` predictive motion expansion.
- Per-index `entries` cache `(body, x, y, angle, shapeKind, dims/synced)` so unchanged static/sleeping bodies skip `worldAABB()` (no `Sincos`) and tree work while direct caller mutations to the exported `w.Bodies` slice, poses, shapes, or flags are always detected on `sync`.
- A persistent strictly ascending, deduplicated `fatPairs []uint64` list caches all overlapping fat-AABB pairs with at least one `activeTree` body. `sync` appends proxies that leave their fat box or switch trees to `movedBuf` (which is consumed only by `updateFatPairs`, never cleared prematurely by intermediate `wakePostStep`/`collectSensorPairs` syncs). When `len(movedBuf) == 0`, `collectPairs` performs zero tree queries and zero sorting—only an exact strict tight-AABB (`aabbOverlapStrict2D`), `rigidPairCandidate`, and `CanCollideRigid` filter pass.
- `wakeTouched` refreshes `pairs = w.broadphase()` whenever a sleeping body wakes so newly woken islands immediately pick up their static-support and neighbor pairs before `detectContacts`. `wakePostStep` queries only `movableList` against `staticTree`, `updateSensorEvents` queries only `sensorList`, `sweepFastBodies` skips non-bullet bodies with a conservative FMA-free box/circle bound before calling `sweepHull`, and `RigidWorld.Step` iterates `bp.awakeDynList`/`bp.movableList` in hot substep loops. `RigidWorld.Restore` resets `w.bp`.

### 3D sleeping-pair skip and zero-allocation warm-start cache (`pkg/physics3d/broadphase.go`, `world.go`, `island.go`)

- `broadphase3D.findBodyPairs` skips tree queries for unchanged resting sleeping non-trigger bodies (`proxyNeedsQuery` false) while active, kinematic, trigger, and `movedStatics` proxies still query `dynamicTree` and emit active-vs-sleeping pairs once regardless of index order. `wakeTouched` refreshes `pairs` if any body wakes, `wakeIslands` returns immediately when no dynamic body is awake, and `stepSubstep` carries unchanged solid resting `activeContacts` forward into `currentPairs` bit-identically.
- `stepSubstep` resets surviving awake `w.cache[k]` entries in place (`cm.count = 0; w.cache[k] = cm`) instead of deleting and re-inserting them so Go reuses the indirect (>128 B) map value storage with 0 heap allocations per step.

### Opt-in deterministic parallel island solver (`pkg/physics/rigid_parallel.go`, `pkg/physics3d/parallel.go`)

- `RigidWorld.Workers` and `physics3d.World.Workers` default to `0` (`<= 1` solves sequentially on the calling goroutine). `Workers` is a pure concurrency hint excluded from `Checksum()` and snapshots (`SnapshotVersion` unchanged).
- When `Workers > 1` and union-find over active contacts and joints yields `> 1` constrained islands (static and kinematic bodies never merge islands), CSR pools preserve exact ascending manifold/contact-span, pinch-pair, joint, and `jointTree2D` order within each island.
- Islands are partitioned into contiguous work-balanced ranges across `min(Workers, numIslands)` workers (calling goroutine runs the last range; `sync.WaitGroup` and solver context live on scratch structs with method-based `go` dispatch so there are no long-lived goroutines to leak and minimal per-step overhead).
- In 2D, when no kinematic bodies are present, all substeps execute in a single fork-join with worker-local contiguous `ws.manifolds` buffers (eliminating cross-core cache-line false sharing on row-major scenes) and per-worker `jointTreeWorkerScratch` (each island touches disjoint dynamic indices in `jointTree2D` and clears its own `touchedMark` entries). When kinematic bodies exist, dynamic islands synchronize once per substep around kinematic pose integration so results remain bit-identical and race-free.
- In 3D, both velocity and positional solver phases dispatch islands in parallel; if single-substep `evaluateBreakableJoints` removes a joint between phases, positional correction falls back to sequential for that step.

## Alternatives considered

### Sharing one generic AABB tree package in `internal/`

Sharing a single tree implementation between `pkg/physics` and `pkg/physics3d` would reduce duplicated AVL rotation code. It is rejected because `pkg/physics` uses 2D `float64` bounds (matching `worldAABB()` and half-perimeter SAH with zero multiplications) while `pkg/physics3d` uses 3D `float32` `Vec3` bounds, ray-slab traversal, and tri-mesh/heightfield proxy kinds; keeping `rigid_broadphase.go` directly inside `pkg/physics` also keeps every instruction under `TestNoFusedMultiplyAddOnArm64`'s package disassembly gate without expanding its symbol filter.

### Persistent background worker pool per world

Keeping idle worker goroutines alive on `RigidWorld` / `physics3d.World` would avoid per-step goroutine scheduling overhead. It is rejected because neither world type has a `Close()` lifecycle method—transient test worlds, preview worlds, or level reloads would permanently leak worker goroutines. Spawning `numWorkers - 1` short-lived method goroutines per step leaks zero goroutines while keeping `Workers <= 1` completely goroutine-free.

### Graph-coloring within a single giant island

Box2D v3 colors constraints inside a single large island so even one connected pile runs across threads. We chose island-level parallelism first because it requires zero changes to solver sweep order, preserves bit-for-bit parity with existing golden trajectories and single-worker execution, and naturally scales multi-stack/multi-ragdoll worlds. Intra-island graph coloring can be layered on later if single-giant-pile scaling becomes necessary.

## Consequences

- **Benefits**:
  - Single-core 2D `BenchmarkRigidWorld2000Boxes` improves from `2.88 ms/op` to `2.11 ms/op` (`0 B/op`, `0 allocs/op`, comfortably under the 3 ms target).
  - 2D `BenchmarkRigidWorld10000Sparse` improves from `3.32 ms/op` to `0.40 ms/op` (`0 allocs/op`) and `BenchmarkRigidWorld10000Static` from `1.67 ms/op` to `0.23 ms/op` (`0 allocs/op`); 2D `BenchmarkRigidWorldSleeping` runs in `0.26 ms/op` (`0 allocs/op`).
  - 3D `BenchmarkWorld2000Boxes` drops from `8,000 allocs/op` (`1.66 MB/op`) to `0 B/op`, `0 allocs/op`, and `BenchmarkWorld10000Boxes`, `BenchmarkWorld10000Sparse`, and `BenchmarkWorldSleeping` all run at `0 B/op`, `0 allocs/op`.
  - `Workers: 1` and `Workers: 2, 4, 8` produce bit-identical `Checksum()`, poses, velocities, events, and serialized snapshots in both 2D and 3D under `-race`.
  - 2,000- and 10,000-body pile, 10,000-body sparse, and sleeping benchmarks are gated in `benchmarks/baseline.yaml`, `benchmarks/physics3d-baseline.yaml`, and `.github/workflows/quality.yml`.
- **Costs**:
  - A world whose dynamic bodies form a single connected island does not parallelize with `Workers > 1` (falls back cleanly to sequential execution).
  - Spawning short-lived goroutines when `Workers > 1` adds minor per-step runtime dispatch overhead (~7 small runtime arg allocations in 2D, more in 3D across 4 substeps × 2 phases), so `Workers: 1` (the default) remains optimal for small worlds.
- **Testing**: `TestBroadphaseMatchesBruteForce` (40 seeds), `FuzzBroadphaseMatchesBruteForce`, `TestRigidBroadphaseTreeInvariantsAndSleepMigration`, `TestRigidBroadphaseExternalMutations`, `TestRigidWorldWorkersBitIdentical`, `TestRigidWorldSteadyStateZeroAllocs`, `TestWorld3DWorkersBitIdentical`, `TestWorld3DSleepingBroadphaseParityWithBruteForce`, `TestNoFusedMultiplyAddOnArm64`, and all existing `pkg/physics` and `pkg/physics3d` tests pass with `-race`.

See [rigid broadphase regression boundary](./2026-11-28-physics-broadphase.md) for the prior sort-and-sweep baseline this supersedes and [physics3d broadphase](./2026-11-25-physics3d-broadphase.md) for the 3D AABB tree design.
