### Added

- `pkg/cutscene`: a built-in `ik` track kind for 3D timeline cutscenes poses a two-bone chain of scene objects (`upper`, `lower`, `end`) so its end reaches a clip's `target` object or `targetPos` world point, bending towards `pole`, with optional `easeIn`/`easeOut`; it is solved with `anim3d.SolveTwoBoneIK` after actor, animation and activation tracks on every `Update` and `Seek`, writes only the joints' local rotations, and is validated by `Parse`, `NewTimelinePlayer` and `game check`, with the regenerated `cutscene.v2.json` schema (#3147).
- `pkg/tooling/refs`: `Project.CutsceneObjects` lists every scene object ID a cutscene names (track and clip targets, clip paths, and ik tracks' `upper`, `lower` and `end`) with file, line and column (#3147).
