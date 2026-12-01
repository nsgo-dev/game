# Agent Note: Cave Run polyline terrain and the action3d camera spring arm

Status: implemented

## Problem

Issue #1490 found three acceptance items from closed issues that no runnable example covered: Cave Run kept the system bars while playing, no example or template level had a Tiled polyline colliding as terrain, and the `action3d` camera kept clear of walls with a center ray, which still lets the lens clip a wall corner beside the line. The first item landed separately in #2387 (`Cave Run` sets `Loop.Immersive` while a run plays). The other two had no example or template coverage: the only polyline in the repository was the loader's fixture in `pkg/tilemap/testdata`, and `template/action3d/template/render.go` cast `RaycastFirst` from the hero's head to the camera.

## Decision

- **The Cave Run level has a hidden polyline collision layer.** `examples/caverun/tools/genassets/main.go` (`generateLevel`) adds a hidden `collision` object group with one `ground` polyline object: from `(192,192)` at the first lava pit's ledge to `(240,176)` and `(256,176)`, the landing flush with the central island's top. `tilemap.ObjectLayer.PhysicsBodies` turns its three points into an open chain, which the game adds as a static rigid body.
- **Cave Run moves the player through a `physics.World`, not a bare tile grid.** `examples/caverun/level.go` builds `physics.World{Tiles: tm, RigidWorld: rig}` and calls `World.MoveAndSlideInto` instead of `physics.MoveAndSlideInto`, so both the tile layers and the collision layer's shapes stop the player. One-way tiles, layer and mask filtering and the platformer's coyote-time code behave as before; `Body.Grounded` carries the contact state that `MoveResult.Grounded` used to.
- **The action3d camera sweeps a sphere along its arm.** `template/action3d/template/render.go` casts a 0.25 m `physics3d` sphere from the hero's head along the orbit arm with `World.ShapeCast` and pulls the camera to `cameraDistance * hit.T`, never closer than 0.5 m. A center ray misses a corner 0.05 m off the line; the sphere of the lens's size catches it.
- Both templates' copies under `internal/gamecli/_templates/projects/action3d` stay byte-identical to `template/action3d/template`, as the template README requires.

## Testing

- `TestPolylineRampIsTerrain` in `examples/caverun/caverun_test.go` checks the level's collision layer holds one Tiled polyline, that the game builds one static chain from it, and that a box dropped over the ramp's landing rests at `y = 176` with full hearts. That point is over the lava pit, where both tile layers are empty, so only the polyline can hold the body up.
- `TestTheCameraSpringArmClearsACorner` in `template/action3d/template/game_test.go` (and its internal copy) builds a pillar corner 0.05 m off the arm's line beside the camera, asserts a ray along the arm misses it, and then asserts the camera pulls in and sits at least the probe's radius away from the pillar. Without the sphere cast the camera stays at the unpulled distance and the second assertion fails.

## Alternatives considered

- **Keep `physics.MoveAndSlideInto` and resolve the polyline with a second pass.** It would preserve the tile-only movement code exactly. Rejected because two movement resolvers would drift apart and the `physics.World` API is the documented way to combine tiles with static shapes; the playthrough tests pass unchanged on `World.MoveAndSlideInto`.
- **Draw the ramp with generated slope tiles or a vector fill.** It makes the collision visible at the cost of new tileset art or a world-space drawable whose flat shading clashes with the pixel-art tiles. Rejected as scope beyond the issue: hidden collision object layers are Tiled's convention for collision geometry, and the issue asks for the collision and its test, not art. The layer is documented as hidden in `examples/caverun/DESIGN.md`.
- **Keep the ray and only pull the camera in by the hit distance minus a margin.** It is the smaller diff. Rejected because the margin cannot help when the ray misses the corner entirely, which is the case the issue names.

## Consequences

- **Benefits**: an example level now contains a Tiled polyline that collides through the tilemap helper, the first lava pit has a forgiving ramp, and the action3d camera keeps its whole lens volume out of walls. Both behaviours have tests that fail without the change.
- **Costs and known limits**: Cave Run now depends on `physics.World.MoveAndSlide` instead of the simpler tile move; the ramp is collision-only and invisible, so a player who falls short of the wooden bridge lands on unseen terrain. The camera probe treats every static body as a wall, the door included, and the 0.25 m radius is a fixed lens approximation rather than a value derived from the near plane and FOV.
- **Verification**: `go tool nsgo check` and `go tool nsgo test` on `./examples/caverun`, `./template/action3d/template` and `./internal/gamecli/_templates/projects/action3d`, plus `bun run verify-notes` for this note.
