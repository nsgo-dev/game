### Changed

- The `rpg2d` template's maps are now its scene files: `scenes/town.scene.yaml` and the new `scenes/field.scene.yaml` hold the tiles on a tile layer painted with the YAML tileset `tilesets/overworld.tileset.yaml` and the start, entries, exits, people, foes, patrol waypoints, items and benches as objects with a `kind` property, so the editor paints and places what the game plays; `data/world.yaml` (version 2) keeps only the foe kinds and the scene of each map, and the tiles are drawn from `tilesets/overworld.png` (#1760).
