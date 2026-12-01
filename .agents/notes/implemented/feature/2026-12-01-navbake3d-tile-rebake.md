# Agent Note: Named geometry sources and a tile rebaker

Status: implemented

## Problem

`Geometry` was append-only, so a game that placed a building or destroyed a wall had to rebuild the whole level geometry before it could rebake the affected navigation tiles. The level-wide rebuild was cheap next to the bake, but `BakeTile` still had no way to name the object whose triangles changed, and nothing scheduled the tiles a change invalidated (#1719, following the geometry index of [2026-11-28-navbake3d-geometry-index](2026-11-28-navbake3d-geometry-index.md)).

## Decision

Every public `Add` method opens a source, appends its triangles and off-mesh links, and returns a `SourceID` (zero invalid, never reused). A nested `Add` call made while another one runs joins the enclosing source, so `AddSceneFile`, `AddScene`, `AddPrimitive` and `AddGLTF` report one ID for the whole call instead of one per mesh. `AddSceneFile`, `AddPrimitive`, `AddScene`, `AddTerrainFile` and `AddGridMapFile` return the ID beside the error they already returned, including the partial source a failed call left behind.

`Remove(id)` compacts the triangle, bounds, solid and link stores around the removed range, remaps the surviving sources, and rebuilds the XZ grid index; `Replace(id, build)` does that and then runs `build` under a fresh source, which the nested `Add` calls fill and `Replace` returns. The bake output of the surviving triangles is unchanged, which `TestRemoveSourceRebakesLikeGeometryBuiltWithoutIt` pins by comparing tiles against the same geometry built without the object. Removing or replacing is linear in the level's triangle count, so the contract is to collect changes between frames rather than one call per object per frame.

`TilesAffected(id, settings, agent, tileSize, origin)` walks only the source's own triangles and reports, sorted, the tiles whose `BakeTile` padded bounds they overlap, using the same radius-and-cell erosion border `BakeTile` computes. Because a removed source no longer exists, callers query the old source before `Remove`/`Replace` and the replacement after.

`NavTileRebaker` keeps a FIFO of marked tiles. At `MarkDirty` time, on the game goroutine, it computes each tile's padded bounds and candidate triangle list and keeps the triangle slices by header, so workers never read the live index. Later `Add` calls append past the header lengths and `Remove`/`Replace` build new slices, so a snapshot stays valid while it is baked. Results install in queue order under `ReplaceTile` (falling back to `AddTile` for a tile the mesh does not hold yet), whatever order the workers finish in, and `Update` stops at its time budget. With `Workers` 0 everything runs inside `Update`, which keeps tests and replays exact.

`bakeMeshInBounds` sizes its per-triangle tables by the tile's candidate count, never by the highest candidate index, and finds the solids a tile fills by walking those candidates through the ordered solid ranges (`sort.Search` to start, one pass after that) instead of scanning every solid in the level. A tile whose own triangles were appended after unrelated level geometry — every `Replace`, and every tile marked after an `Add` — therefore costs the tile alone rather than the level, which `BenchmarkBakeTileIndexed`'s `million-before-tile` and `solids-before-tile` cases pin.

## Alternatives considered

- Rejecting removal and only appending: the level would grow with every replaced object, and the index would accumulate dead triangles, so a long session would bake slower and slower.
- Rebuilding the whole `Geometry` in the game after a change: it moves the level-sized cost into the game loop on every change, which is the problem the index was meant to remove; `Remove` still rebuilds the store, but only the store, and the tile bakes stay local.
- Per-triangle sources from `AddTriangle`: 1M triangle calls would hold 1M source records for no benefit; a single `AddTriangle` still names its triangle, but a loop belongs in one `AddMesh` call.
- Baking the rebaker's tiles on the game goroutine: a 32 m tile is milliseconds, which a frame cannot spend several times; workers keep the frame cost to installs.
- A separate `Source` handle type instead of a `SourceID`: the triangle data lives in the geometry's flat stores, and a handle would have to own or shadow it for no gain.

## Consequences

A game names the geometry it adds, removes objects without rebuilding the level, and rebakes only the tiles their change touched, in a deterministic order. The API additions change the experimental `navbake3d` exported signatures, which `changelog.d/navbake3d-tile-rebake-1719.md` records. The benchmark gate holds `BenchmarkBakeTileIndexed` to the same budget for a tile alone and in a million-triangle level, with the tile's triangles added before and after the level and with a million triangles of solid colliders, so a tile bake that walks the level again fails CI. Links removed with a source are not put back by a later rebake; the source that owns them must add them again.
