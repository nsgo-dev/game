# Agent Note: 2D and 3D NavCrowd combining NavAgent corridors, cached local boundary walls, ORCA, and surface separation

Status: implemented

## Problem

`pathfind.NavAgent` (2D), `pathfind3d.NavAgent` (3D), and `ai.ORCASolver` already existed, and `DesiredVelocity` / `StepWithVelocity` exposed external velocity steering ([split navigation steering from movement](2026-11-28-navagent-external-velocity.md)), while `NavAgent` unified plain `NavMesh` and dynamic `TiledNavMesh` corridors ([unify NavAgent corridors](2026-12-01-navagent-tiled-navmesh.md)). However, nothing extracted an agent's nearby navmesh boundary edges as ORCA obstacles, kept doorway corners from stalling radiused agents, filtered vertically separated 3D floors in ORCA, or combined budgeted group replans, deterministic ORCA velocity solving, surface movement, and residual overlap separation into a zero-allocation crowd controller (#1718).

## Decision

Implement `ai.NavCrowd` (2D, in `pkg/ai/navcrowd.go`) and `pathfind3d.NavCrowd` (3D, in `pkg/pathfind3d/navcrowd.go`) over small additive primitives in `pkg/pathfind`, `pkg/pathfind3d`, and `pkg/ai/orca.go`:

1. **Package placement respecting stability and acyclic imports**:
   - `pkg/ai` (Stable) already imports `pkg/pathfind` (Stable) and owns `ORCASolver`, so 2D `NavCrowd` lives in `pkg/ai` without creating an import cycle (`pkg/pathfind` cannot import `pkg/ai`).
   - `pkg/pathfind3d` (Experimental) owns 3D `NavMesh`, `TiledNavMesh`, `NavAgent`, and `NavAgentGroup`, and imports `pkg/ai` (Stable) cleanly (`pkg/world3d` cannot import `pkg/pathfind3d` because `pkg/pathfind3d` imports `pkg/world3d`, and Stable `pkg/ai` cannot import Experimental `pkg/pathfind3d`).
2. **Cached local navmesh boundary segments (`CollectBoundarySegments`)**:
   - Both `pathfind.NavAgent` and `pathfind3d.NavAgent` expose `CollectBoundarySegments(dst, radius)`, implemented directly on `navAgentMesh` (`*NavMesh` and `*TiledNavMesh`) with agent-owned BFS scratch storage for `0 allocs/op`.
   - For each reachable walkable polygon within `radius` (capped at 64 polygons, traversing only shared-edge portals allowed by `NavFilter` so disabled doors act as walls and 3D stacked floors never mix), each polygon edge subtracts the projected `[t0, t1]` intervals of traversable shared-edge portals and emits the remaining uncovered sub-segments. This splits doorway walls accurately around narrow portals.
   - Each crowd entry caches its boundary segments within `BoundaryRadius + BoundaryRefreshDist` (guaranteeing by triangle inequality that no wall within `BoundaryRadius` is missed between refreshes) and refreshes only when the agent moves past `BoundaryRefreshDist` or `MeshRevision()` changes (or Y shifts in 3D).
3. **Portal corner clearance (`DesiredVelocityWithClearance`)**:
   - Pointing a radiused agent directly at a raw funnel corner vertex on a doorway jamb causes dead-center stalls when ORCA's wall-clearance half-plane opposes the exact preferred velocity.
   - `DesiredVelocityWithClearance(clearance)` runs the zero-allocation funnel over intermediate shared-edge portals shrunk inward by `min(clearance, 0.45*portalWidth)` (never inverting narrow portals and leaving the final goal unshrunk). `DesiredVelocity()` stays strictly unchanged (`clearance = 0`) to preserve exact parity with `Step()`.
4. **Two-phase budgeted group step, per-agent ORCA, and 3D vertical isolation**:
   - `NavAgentGroup` exposes `PrepareStep(dt)` (Phase 1 pre-step/local repair + Phase 2 `MaxReplansPerStep` budgeted round-robin replans) and `MoveWithVelocities(velocities, dt)` (Phase 3 movement), plus 2D `StepWithVelocities` matching 3D. Running `PrepareStep` before reading `DesiredVelocityWithClearance` and boundary segments ensures newly replanned or tile-repaired corridors take effect in the same step while respecting the group replan budget.
   - `ai.ORCASolver` adds `Prepare` / `SolveIndex` and `PrepareXZ` / `SolveIndexXZ` so `NavCrowd` builds the spatial hash once per step and solves each agent against its own cached boundary slice with `0 allocs/op`. `ORCAConfig.MaxVerticalDist` (populated from `pathfind3d.NavCrowdConfig.VerticalSeparation`, default `2.0`) skips neighbors on other vertical levels in 3D XZ queries.
5. **Surface-constrained residual separation (`MoveOnSurface`)**:
   - After `MoveWithVelocities`, up to `SeparationIterations` (default 4, early-exiting on the first pass with zero overlaps) spatial-hashed passes resolve residual pairwise overlaps (respecting `Layer`, `Mask`, `Stationary`, `Priority`, and 3D `VerticalSeparation`) by calling `NavAgent.MoveOnSurface`, which steps only across connected walkable shared-edge neighbors, clamps against boundaries without teleporting across walls, updates corridors, and tracks `HeightAt` in 3D.

## Alternatives considered

- **Placing 3D `NavCrowd` in `pkg/world3d` or a new `pkg/ai/crowd3d` package**: `pkg/world3d` cannot import `pkg/pathfind3d` without an import cycle; a new `pkg/ai/crowd3d` package would split 3D crowd management away from `pathfind3d.NavAgent` / `NavAgentGroup` and add a new public package without a distinct dependency boundary. Keeping 3D `NavCrowd` in `pkg/pathfind3d` matches where all 3D navigation types live after the `pkg/pathfind3d` split.
- **Emitting all mesh boundary edges globally into `ORCASolver.Solve`**: Rejected because every agent would filter the whole map's walls on every step (O(agents × map edges)) and 3D multi-level meshes would mix walls from upper and lower floors. Per-agent cached local BFS boundaries scale with local neighborhood size and naturally stay on the walked surface.
- **Resolving residual overlaps via `SetPosition` instead of `MoveOnSurface`**: Rejected because `SetPosition` allows displacing an agent outside the navmesh boundary or across a thin wall onto another polygon or floor.

## Consequences

- **Benefits**: 2D (`ai.NavCrowd`) and 3D (`pathfind3d.NavCrowd`) crowds drive `NavAgent`s over plain and tiled navmeshes through ORCA with doorway-aware boundary walls, budgeted replans, multi-level vertical separation, deterministic fixed-step replays, and `0 B/op`, `0 allocs/op` steady-state stepping (~0.5 ms per step for 1000 agents on desktop).
- **Costs**: `pkg/pathfind3d` now imports `pkg/ai` (Experimental importing Stable, permitted by stability policy). Refreshing local boundaries on `MeshRevision()` changes refreshes all crowd entries on the single frame a mesh or tile mutates, which is cheap for local 64-poly BFS and ensures nearby non-corridor walls are immediately seen by ORCA.
- **Verification**: Covered by `pkg/ai/navcrowd_test.go`, `pkg/pathfind3d/navcrowd_test.go`, and `pkg/pathfind/navagent_velocity_test.go` (64-agent 2D/3D doorway swap with all arriving, <= 10% radius overlap, and zero mesh escapes; head-on corridor passing; bit-identical replay; 3D sloped ramp + multi-level bridge isolation; `TiledNavMesh` dynamic obstacle detour + replan budget; layers/priorities/stationary/off-mesh links; edge cases; 0-alloc checks; and `BenchmarkNavCrowd2DStep1000` / `BenchmarkNavCrowd3DStep1000` wired into `benchmarks/navcrowd-baseline.yaml` and `.github/workflows/quality.yml`), plus playable `examples/crowdroom`.
