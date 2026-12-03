### Changed

- The `platformer2d` template's level is now its scene file: `scenes/level1.scene.yaml` holds the tiles on a tile layer painted with the YAML tileset `tilesets/terrain.tileset.yaml` and the player, sparks, lamp and beacon as objects with a `kind` property, so the editor paints and places what the game plays; `data/level.yaml` and its character grid are gone, and the tiles are drawn from `tilesets/terrain.png` (#1760).
