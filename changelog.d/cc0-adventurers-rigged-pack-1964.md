### Added

- `library/cc0-adventurers`: replace the one-joint placeholders with two CC0-1.0 12-bone rigged low-poly glTF characters (`knight.gltf`, `mage.gltf`) sharing twelve clips with distinct durations, per-clip `.import.yaml` settings (`fps: 30`, `clips` loop flags) and an `adventurer.animgraph.yaml` locomotion state machine with `Spine`-masked one-shot attacks; `tools/clipinventory` now reports triangle counts and supports `-check` in CI, `game credits` collects credits from installed pack sidecars, and `template.yaml` gains `compatiblePacks` with `action3d` listing `cc0-adventurers` (#1964).

### Fixed

- `game library install -dir` rewrites the `model:` path of a pack's animation graph that names one of the pack's own models, so a pack installed outside its default directory still passes `game check` (#1964).
