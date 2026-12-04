# Agent Note: Cutscene ik track poses two-bone chains of 3D scene objects

Status: implemented

## Problem

A 3D timeline cutscene could move actors, play `resource.Animation` clips and drive the camera, but it could not pose a limb by its end (#3147). `anim3d.SolveTwoBoneIK` exists, yet only the `anim3d` modifier stack uses it, on glTF skeleton poses, while procedural rigs built from scene objects (CSG parts, primitives, models parented joint to joint) have no skeleton. A game could register a namespaced custom track kind, but then every tool that does not register the same kind (a renderer, the editor, CI, `game check`) fails to parse the file.

## Decision

`ik` is a built-in track kind (`cutscene.TrackIK`). The track names a chain with `upper`, `lower` and `end` (scene object IDs, each the direct child of the one before); each clip names exactly one goal, `target` (a scene object) or `targetPos` (a world point), a required `pole` world point, and optional `easeIn`/`easeOut`/`easing`. `hold` is refused: outside clips the joints keep what other tracks give. The kind is 3D only, so `cutsceneHasDimensions` counts an ik track as 3D and `Parse` refuses it next to 2D actions.

Evaluation lives in `pkg/cutscene/timeline_ik.go`:

- `applyPose` in 3D mode first restores every ik track's `upper` and `lower` to their transforms at construction (`restoreIKJoints`), so each frame solves from the pose that actor, animation and activation tracks give at that time, never from the previous frame's solution. This is what makes `Seek(t)` equal stepping to `t`; without it, stepping accumulates solutions and the stepped pose differs.
- `applyPose3D` runs `evalIK` after actors, animations and activations and before cameras. Tracks solve in file order, so a later chain sees an earlier one's result, and a target or chain ancestor moved in the same frame is followed.
- `solveIK` reads world positions from the scene3d node when there is one and from the scene document otherwise, calls `anim3d.SolveTwoBoneIK`, and moves its world-space deltas into each joint's parent frame the way `anim3d.applyTwoBoneIKIndices` does (`P⁻¹·Δ·P·local`, with lower's parent rotated by upper's delta). A blend weight below 1 slerps each joint's local rotation from its pre-solve value. The result is written to the node's `Local.Rot` and to the object's `rotX`/`rotY`/`rotZ`, as `writeActor3D` writes both.

`NewTimelinePlayer` (when it has a scene) and `game check` refuse a missing object, a chain whose joints are not each the direct child of the one before, and a clip `target` that is part of the chain or below it. `game check` additionally refuses an ik track against a 2D or pre-v4 scene, with file and line. `tooling/refs` gains `Project.CutsceneObjects`, every scene object ID a cutscene names (track and clip targets, clip paths, ik joints), since refs listed only file references before.

## Alternatives considered

- Leaving IK to game-registered custom track kinds: no new built-in surface, but such files fail `Parse` and `game check` in every tool that does not register the kind, which is the problem the issue names.
- Solving from the previous frame's pose (no restore): marginally cheaper and how a live IK modifier behaves, but it makes the pose depend on the playback path, breaking the cutscene contract that `Seek` and stepping agree.
- Making `pole` optional and defaulting to the knee's current position, as the `anim3d` `TwoBoneIK` modifier does: shorter files, but a straight chain then has no defined bend plane and the knee can flip between frames; an explicit pole keeps the bend side reviewable in the file.
- Reusing the track-level `target` for the goal: one field fewer, but a goal can change from clip to clip (pedal, then lever), and track `target` means "the object this track drives" on every other kind.

## Consequences

Procedural rigs can be posed by their ends in shared cutscene files that every tool parses. The cost is an extra restore and solve per ik track per frame, and joints touched by an ik track are reset to their construction pose at the start of each frame, like animation targets already are. Scale on joints is assumed uniform when moving deltas into parent frames, as in `anim3d`. The editor has no dedicated ik track UI yet. `pkg/cutscene/timeline_ik_test.go` covers reach, out-of-reach stretch, knee on the pole side, a target moved by an actor or animation track and an ancestor moved by an actor track in the same frame, blending, `Seek` against stepped `Update`, `Reset`, the scene-document path, and the `Parse` and `NewTimelinePlayer` refusals; `pkg/tooling/assetcheck` and `pkg/tooling/refs` cover `game check` and the object listing. This extends [the 3D timeline note](2026-12-02-cutscenes-3d-timeline.md).
