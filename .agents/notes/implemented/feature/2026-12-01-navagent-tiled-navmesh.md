# Agent Note: Unify NavAgent corridors over NavMesh and TiledNavMesh in 2D and 3D

Status: implemented

## Problem

`pathfind.NavAgent` and `pathfind3d.NavAgent` previously held a concrete `*NavMesh` and stored corridors as flat `[]int` polygon indices, invalidating only when `NavMesh.Revision()` changed. Dynamic obstacles (`AddObstacle` / `RemoveObstacle`), per-tile rebuilds (`ReplaceTile` / `RebuildTile`), and chunk streaming (`RemoveTile` / `NavTileStreamer`) live on `TiledNavMesh`, leaving games with no way to combine `NavAgent` steering, local corridor repair, off-mesh link callbacks, external avoidance velocity (`DesiredVelocity` / `StepWithVelocity`), and `NavAgentGroup` replan budgets with dynamic tiled worlds. The earlier standalone `pathfind3d.TiledNavAgent` ([tiled navigation agent](./2026-11-28-tiled-navagent.md)) covered basic 3D waypoint following but did not integrate 2D, local corridor repair, carved-polygon recovery, unloaded-tile edge stopping, or `NavAgentGroup` scheduling.

## Decision

Introduce a small unexported `navAgentMesh` interface in both `pkg/pathfind` (`navagent_mesh.go`) and `pkg/pathfind3d` (`navagent_mesh.go`) satisfied by both `*NavMesh` and `*TiledNavMesh`, and store `NavAgent` corridors as salted `[]NavPolyRef` values plus resolved `[]navAgentPortal` transitions (plain `NavMesh` maps polygon index `i` to `NavPolyRef{Poly: int32(i), Salt: 1}`).

1. **Backward-compatible constructors and API**:
   - Keep `NewNavAgent`, `SetMesh`, `Corridor() []int`, `NavAgentGroup.Add`, and `pathfind3d.TiledNavAgent` strictly unchanged.
   - Add `NewNavAgentTiled`, `SetTiledMesh`, `NavAgentGroup.AddTiled`, `CorridorRefs() []NavPolyRef`, `Close()`, `NavAgentConfig.RecoveryRadius`, and `NavLinkEvent.{FromRef, ToRef}` in both `pkg/pathfind` and `pkg/pathfind3d`.
2. **Targeted per-tile invalidation and local repair**:
   - On `TiledNavMesh`, `NavAgent` registers a one-shot `WatchPath` covering the corridor's unique tile coordinates plus a bounded `detourTiles` set (tiles that previously invalidated the corridor for the current target).
   - Unchanged steps skip tile validation completely and run zero-allocation funnel corner evaluation (`nextAgentFunnelCorner`) and fast-path surface movement (`advancePosition` separated from the off-corridor slow path `advancePositionOffCorridor`), keeping 1000 active agents at `0 allocs/op` per step in both 2D and 3D.
   - When a watched tile mutates, only agents whose watch fires run `validateTiledCorridor` on the next `tickPreStep`:
     - If all remaining corridor refs are still valid, ignore tiles already left behind; replan only if a `detourTile` changed so reopening a sealed doorway shortens the path again even when the detour left that tile.
     - Otherwise trim at the first stale reference, attempt bounded local bridging (`repairCorridorStart`, `repairCorridorGap`, or `repairCorridorEnd`) within `MaxRepairDepth`, and fall back to queuing `needsReplan = true` through `NavAgentGroup`'s `MaxReplansPerStep` budget.
3. **Carved-under-foot recovery and unloaded-tile edge stopping**:
   - If the agent's current polygon (`corridor[0]`) is carved away or removed, `recoverToNearestValid` moves the agent to the nearest valid walkable surface point within `RecoveryRadius` (default `max(Radius*4, ArrivalRadius, 2)`), or transitions to `NavAgentUnreachable` recording `failedRev = mesh.Revision()` so it resumes automatically once the mesh changes.
   - If a tile ahead in the corridor is unloaded (`!mesh.hasTile(ref.Tile)`) and no alternate complete path exists, `replanNow` accepts a partial corridor (`PathOptions{AllowPartial: true}`) ending at the closest edge of the loaded mesh, steers cleanly to that edge, stops there with zero velocity and `NavAgentUnreachable`, and resumes automatically when the tile streams back in.

## Alternatives considered

- **Separate `TiledNavAgent` types in 2D and 3D (duplicating `NavAgent` and `NavAgentGroup`)**: Rejected because games would have to duplicate steering, arrival, off-mesh link callbacks, `DesiredVelocity` / `StepWithVelocity`, local corridor repair, and `NavAgentGroup` budgeting across two parallel agent types, and switching between static and tiled meshes would require rewriting callers. Keeping `pathfind3d.TiledNavAgent` intact preserves backward compatibility while `NewNavAgentTiled` provides the unified path.
- **Polling `IsPathValid` or `TiledNavMesh.Revision()` on every agent every step**: Rejected because a single obstacle edit would scan or replan all agents in the world (O(agents) spikes). Indexing via `WatchPath` keeps unaffected agents completely untouched.
- **Exporting the `navAgentMesh` adapter interface publicly**: Rejected because the interface uses internal `vec2` and `navAgentPortal` representations to stay allocation-free; `NewNavAgentTiled` / `SetTiledMesh` / `AddTiled` give callers a clean typed API without exposing internal geometry structs.

## Consequences

- **Benefits**: Both 2D and 3D `NavAgent` and `NavAgentGroup` now react to dynamic obstacles, tile rebuilds, and streamed tiles with O(affected agents) invalidation, local `MaxRepairDepth` repair, budgeted group replanning, carved-polygon recovery, unloaded-tile edge stopping, and `0 allocs/op` steady-state stepping across 1000 active agents. Existing plain `NavMesh` callers and `pathfind3d.TiledNavAgent` stay 100% compatible.
- **Costs**: Callers that discard long-lived tiled `NavAgent` instances should call `Close()` (or `ClearTarget()`) so one-shot `WatchPath` entries are detached immediately instead of waiting for a tile mutation. `findPathRaw` on `TiledNavMesh` adds a boolean flag to skip final path tightening when only the corridor and portal chain are needed.
- **Verification**: Covered by `pkg/pathfind/navagent_tiled_test.go` and `pkg/pathfind3d/navagent_tiled_test.go` (same-tile and cross-tile door obstacle detour + path shortening on removal, local repair within `MaxRepairDepth`, unloaded tile ahead edge stop + reload recovery, carved-under-foot recovery vs unreachable, 500-agent single-tile change targeted replans with bit-identical replay, 2D off-mesh links, 3D `NavTileStreamer` ramp, and `BenchmarkNavAgentTiledCorridorStep1000` / `BenchmarkNavAgent3DTiledCorridorStep1000`), plus the full existing `pkg/pathfind` and `pkg/pathfind3d` suites under `-race`.
