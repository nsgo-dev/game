# Agent Note: platformer2d's level is its scene file

Status: implemented

## Problem

Issue #1760 asks that a project made from a 2D template opens in the editor on its first level, with every tile paintable and every object selectable, and that the game plays what the scene holds. platformer2d drew its level as a character grid in `data/level.yaml`, a format its own `level.go` defined ([platformer2d template](2026-11-25-template-platformer2d.md)). Its `scenes/level1.scene.yaml` held only three marker objects, the player start, the lamp and the beacon, whose positions the run read on top of the grid. The tiles, the spikes and the sparks lived only in the grid, so the editor's tile palette and object placement had nothing to edit, and the two files could disagree.

## Decision

The scene is the level, and `data/level.yaml` is gone.

- `scenes/level1.scene.yaml` (scene format version 2, the main scene `game.yaml` autoloads) has one layer with an inline tilemap, `terrain`, whose `ground` tile layer places tiles of the YAML tileset `tilesets/terrain.tileset.yaml` (`tilemap.TilesetDoc` version 1), and an `actors` layer of objects.
- The tileset says what a tile does with fields the editor and `game check` already know: `solid: true` is ground, `oneWay: true` is a ledge, and the custom property `hurt: true` is spikes. Any other tile is drawn only.
- Each object has a `kind` property, `player`, `checkpoint`, `spark` or `goal`, and stands in the tile its `x` and `y` fall in. The player object carries the run's `lives`, since a scene has no properties of its own and the lives belong to the level, not to the controller tuning in `data/player.yaml`.
- `levelFromScene` in `level.go` reads the scene through an `embed.FS` of `scenes` and `tilesets`, by the path `game.yaml` gives the main scene, into the same `Level` a run plays: the glyph grid `world.go` builds its `physics.Grid` and sensors from, plus the `tilemap.Tilemap` (`AddTilesetDoc` over the decoded `tilesets/terrain.png`) the painter draws. It refuses a scene with no or two tilemaps, a tilemap offset from the scene's origin (objects' positions would no longer fall in the tiles the editor shows under them), non-square or out-of-range tiles, a missing tileset, a cell placing a tile the tileset lacks (which `sceneformat`'s builder and the editor refuse too), an object of unknown kind, outside the map, or in a tile that already holds a rule tile or another object, a player without whole-number lives, and the grid rules the old parser kept: one player, one goal, lives from 1 to 9, and a solid or one-way tile under the player and every checkpoint.
- The player's `x` is the left edge of its box and its tile's floor gives its `y`, as the marker runtime already did (the earlier marker note, `2026-11-30-platformer-scene-runtime.md`, is absorbed here and deleted). The lamp and beacon take their tiles.
- The tiles are `tilesets/terrain.png`, a 64 by 16 image with the same pixels the code drew before, so the editor shows the art the game draws; the player's frames stay drawn by code. The image is listed in the template's `CREDITS.md` (CC0-1.0, as the visualnovel template's shipped images), and `game.index.yaml` records it and the tileset, as every media file under `template/` must be credited and indexed. Painted tiles are drawn as painted: the game no longer chooses grass or dirt from the neighbouring cell.
- The glyph grid stays as the in-memory form, so `world.go`, the playthrough bot's `obstacleAhead`, the playtest adapter and the rules tests, which write small levels as text, run unchanged; only `testWorld` lost the removed `Version` field.

## Testing

`TestLevelFromSceneReadsTilesAndObjects` and `TestLevelFromSceneRefusesInvalidLevels` cover the mapping and each refusal; `TestLevelSceneIsCanonical` and `TestDataFilesAreCanonical` keep the scene and the tileset in their encoders' form; `TestProjectPassesAssetCheck` runs `assetcheck.Check`, what `game check` runs, over the project directory. A one-off check during the change confirmed that the scene yields the old `data/level.yaml` grid byte for byte and the old tile IDs cell for cell, and that the PNG's pixels equal the old `tilesetImage`.

## Alternatives considered

- **Keep the grid and generate the scene from it**: the grid stays the smallest readable level. Rejected: the editor would edit a copy the game ignores, which is the problem the issue names.
- **Build the level with `sceneformat.Build` and the built-in `collider2d`, `trigger2d` and `platform` components, so play-in-editor runs the same rules**: the end state #1760 describes. Not in this change: the run's rules (lives, respawn at the last lamp, rooms that freeze the player during a slide, the win) have no built-in components, and moving them onto a `ComponentRegistry` is its own reviewable change; reading the scene into the existing world first makes the scene the single source without touching the rules the playthroughs pin.
- **Sparks as instances of a `scenes/spark.scene.yaml` prefab**: the issue proposes prefabs. Not yet: an instance only helps once the spark carries components or a sprite of its own, which comes with the component port; a plain object with `kind: spark` is selectable and movable now.
- **Lives in a scene parameter or in `data/player.yaml`**: a scene parameter is a value exposed for instancing, not level data, and `platformer.Config` refuses unknown fields, so the player object's property is the smallest home.
- **Keep the tileset drawn by code and give the tileset an atlas**: no image file to keep. Rejected: the editor cannot resolve an atlas built by Go code, so the palette would show nothing to paint with.

## Consequences

- The editor opens the level with its tiles in the palette and its objects on the `actors` layer, and what it saves is what the game plays; `game check` validates the scene, the tileset and its image.
- A level edit now shows in review as a scene diff, cells as space-separated tile IDs rather than glyphs, which is wider than the old grid (one row of 70 cells is 139 characters).
- A new kind of rule still needs Go: a tileset property, a case in `levelFromScene` and one in `newWorld`.
- Play-in-editor shows the level but does not run its rules until the component port; rpg2d and the other 2D templates still use their own grid formats. Both remain under #1760.
