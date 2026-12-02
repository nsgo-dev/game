### Added

- `pkg/physics`, `pkg/physics3d`: added opt-in deterministic parallel island solving via `RigidWorld.Workers` and `World.Workers` (values `<= 1` remain sequential; results are bit-identical for any worker count) and added 2,000- and 10,000-body pile, 10,000-body sparse, and sleeping-world benchmarks to the CI benchmark gate (#1714).

### Changed

- `pkg/physics`: replaced `RigidWorld`'s per-step sort-and-sweep broadphase with a persistent dual-tree dynamic AABB broadphase (static and sleeping non-sensor bodies stay in a separate top-down static BVH tree; active bodies use enlarged boxes and a persistent sorted fat-AABB pair cache) while preserving exact deterministic pair ordering and zero steady-state allocations (#1714).
- `pkg/physics3d`: skipped per-substep tree queries and narrow-phase tests for unchanged sleeping bodies (carrying solid active contacts forward bit-identically) and reused warm-start `w.cache` map entries in place to eliminate steady-state heap allocations (#1714).
