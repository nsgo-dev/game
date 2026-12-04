# Agent Note: rpg2d's maps are its scene files

Status: implemented

## Problem

Issue #1760 asks that a project made from a 2D template opens in the editor on its first level, with every tile paintable and every object selectable, and that the game plays what the scene holds. rpg2d drew its two maps as rows of one-character tile keys in `data/world.yaml`, with each map's exits, people, foes with patrols as `[column, row]` lists, and items beside the rows ([rpg2d template](2026-11-25-template-rpg2d.md)). Its `scenes/town.scene.yaml` held only marker objects for the town's people, item and exit, which a test kept on the cells `data/world.yaml` gave them, and two benches the game did read. The field had no scene. The editor's tile palette and object placement had nothing the game used, and moving an object changed nothing. platformer2d made the same move first ([platformer2d's level is its scene file](2026-12-03-platformer2d-scene-level.md)); this note follows its shape.

## Decision

Each map is a scene file, and `data/world.yaml` keeps only what is not a map.

- `scenes/town.scene.yaml` (the main scene `game.yaml` autoloads, same UID) and the new `scenes/field.scene.yaml` are scene format version 2. Each has a `terrain` layer with an inline tilemap whose `ground` tile layer places tiles of the YAML tileset `tilesets/overworld.tileset.yaml`, and an `actors` layer of objects.
- The tileset's ten tiles are the old legend in its order (grass, path, flowers, bridge, tree, water, wall, roof, door, fence), so a tile's ID is the old key's index, and the six that blocked walking are `solid: true`. `AddTilesetDoc` sets `tilemap.TileSolid` from it, which `Game.blocked`, the save check and the playtest adapter read through `World.solidAt`. The tiles are drawn from `tilesets/overworld.png`, 160 by 16, with the pixels `art.go` painted before; `art.go` keeps only the figures and portraits. The image is in the template's new `CREDITS.md` (CC0-1.0) and `game.index.yaml`, as every media file under `template/` must be.
- Each object has a `kind` property and stands in the tile its `x` and `y` fall in: `start` (one in the world), `entry`, `exit` (`map` and `entry`, an entry object's ID on that map), `person` (`art` and `node`; the object ID is the cast ID), `foe` (`foe`, a kind of `data/world.yaml`), `waypoint` (`patrol`, the foe object's ID; a foe's stops are its waypoints in the scene's order), `item` (`item`, optional whole `count` of at least 1) and `bench` (a smart object at its exact point). Any other kind, or a missing property, is refused with the object's ID.
- `data/world.yaml` is version 2: the foe kinds (`id`, `art`, `boss`) and `maps`, each an `id` and the `scene` file. It is still the template's own format in `world.go`, with unknown fields and second documents refused and `EncodeWorld` writing back what `ParseWorld` read. Version 1 files are refused: the template is copied into a new project, so no game loads an old one.
- `loadWorld` reads each scene from an `embed.FS` of `scenes` and `tilesets` (the same FS the asset group loads the town scene from, so it now resolves the tileset and image too), links exits to entries and waypoints to foes, and builds the same `World`, `MapDef`, `Exit`, `Person`, `Foe` and `Item` the game ran on, with the tilemap kept on `MapDef`. `MapDef.Rows`, `TileDef` and `buildTilemap` are gone. It refuses a scene that inherits a base scene or has an object with children or a scene instance, whose objects it would not read, a scene with no or two tilemaps, a tilemap offset from the origin, non-square tiles or maps of different tile sizes, a cell placing a tile the tileset lacks, and then every rule the old `Validate` kept, now naming objects: walkable tiles inside the map for every object and arrival, no person sharing a tile, no two foes starting on one tile, patrols walked columns first that never cross a solid tile, a person or a still foe, and person, foe and item IDs unique across the maps, as saves name them.
- The benches move from a second parse of the town scene in `loadContent` to `MapDef.Benches`, read with the rest of the map.

## Testing

`TestLoadWorldReadsTilesAndObjects`, `TestLoadWorldRefusesBrokenMaps` and `TestLoadWorldRefusesAnOffsetTilemap` cover the mapping and each refusal on a small scene over the real tileset; `TestParseWorldRoundTrips`, `TestParseWorldRefusesBrokenWorlds` and `FuzzParseWorld` the new `data/world.yaml`. `TestMapScenesAreCanonical` keeps both scenes and the tileset in their encoders' form, `TestShippedWorld` pins every object, exit link, patrol and a sample of solid cells, and `TestProjectPassesAssetCheck` runs `assetcheck.Check`, what `game check` runs. The rules, playthrough, save and playtest tests are unchanged. A one-off test during the change confirmed that both maps' tile IDs and solid cells equal the old rows cell for cell and that the PNG's pixels equal the old painted tiles.

## Alternatives considered

- **Exits with the arrival tile as properties (`toX`, `toY`)**: the old format's shape. Rejected: the editor cannot show or drag a number in a property; an entry object is visible on the target map and moves with it.
- **Patrols as a list property or a `path2d` component**: a list property cannot be edited in the inspector, and `path2d` is a Bézier curve the tile walk would have to snap. Waypoint objects are placed and dragged like everything else; their order in the scene is the stop order.
- **The map list from `game.yaml`'s autoload scenes**: the editor's autoload would have to load the field at start-up, and the world's map IDs would depend on project settings. `data/world.yaml` lists them explicitly.
- **Rules on `sceneformat` components, events from #1755**: the end state #1760 describes. Not in this change, as in platformer2d's: the tile walk, battles and dialogue have no built-in components, and reading the scenes into the existing world first makes them the single source without touching the rules the playthroughs pin.

## Consequences

- The editor opens the town with its tiles in the palette and its objects on the `actors` layer, opens the field the same way, and what it saves is what the game plays; `game check` validates both scenes, the tileset and its image.
- A map edit shows in review as a scene diff, cells as space-separated tile IDs, wider than the old rows.
- A new kind of tile needs only the tileset and the image; a new kind of object still needs a case in `mapFromScene`.
- Play-in-editor shows the maps but does not run their rules; shmup2d, roguelike2d, towerdefense2d and rts2d still use their own grid formats. Both remain under #1760.
