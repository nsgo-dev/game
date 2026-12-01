# Crowd Room

A playable 2D navmesh crowd demo driving 64 agents through a doorway between two rooms on a `pathfind.TiledNavMesh` using `ai.NavCrowd` (ORCA local avoidance against neighboring agents and cached navmesh boundary segments, budgeted replans, and surface-constrained overlap separation).

## Controls

- **Space** — swap all 64 agents to the opposite room
- **O** — toggle a dynamic carved pillar obstacle in the doorway hall
- **R** — reset the room and crowd

## Running and testing

```bash
cd examples/crowdroom
go tool nsgo dev
go tool nsgo test ./...
```
