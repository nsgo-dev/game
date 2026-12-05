# Agent Note: Evaluate 3D copy cutscene tracks

Status: implemented

## Problem

#3403 fixed the `copy` track's file format (#3247) but left `NewTimelinePlayer` and `game check` refusing it until the player evaluates it. The evaluation has to copy world-space channels between objects with arbitrary parents, mask single Euler axes in the scene's `rotX`/`rotY`/`rotZ` convention, blend by `influence` times the clip's ease weight, and stay deterministic under `Seek` in any order, with cameras and `ik` chains seeing the result in the same frame.

## Decision

`pkg/cutscene/timeline_copy.go` adds `copyTrackRuntime` and evaluates copy tracks in `applyPose3D` after actor, animation and activation tracks and before `ik` and camera tracks, in one file-ordered pass with `aim` tracks (`evalAimAndCopy`; `aimTrackRuntime` gained its track index for the merge). `solveCopy` reads world matrices through `worldMatrix3D`, maps the wanted world pose into the object's parent space through the inverse of `parentWorldMatrix3D`, and writes both the `scene3d.Node` and the scene object, as `ik` and `aim` do. Location uses the matrices' translations, so it is exact under any parent chain; rotation and scale need the matrices to decompose and are skipped for a frame in which one cannot (a rotated child of a non-uniformly scaled parent). `rotation: xyz` copies the full quaternion; a subset decomposes both rotations with `sceneEuler`, which picks, of the two `rotX`/`rotY`/`rotZ` decompositions every rotation has, the one with the smaller X and Z turns, so copying `y` from an object turned 180° about Y copies 180° rather than a half turn about X and Z. `mix: add` adds location and Euler angles, composes the full quaternion after the object's own, and multiplies scale.

`restoreCopyTracks` resets, at the start of every frame, only the channels some clip of the track writes to their values at `NewTimelinePlayer`, like `restoreIKJoints`, so `Seek(t)` equals stepping to `t` and the object keeps what other tracks give outside clips. `init3D` resolves copy track objects, `initCopyTrack` refuses a missing object or source and a source that is the object or below it, and the dimension and version checks refuse copy tracks in 2D or pre-v4 scenes. `game check` (`checkCopyTrack` in `pkg/tooling/assetcheck/cutscene.go`) reports the same scene problems instead of the old "cannot play yet" problem. A golden render of the issue's repro (`testdata/golden/copy3d.png`) shows the lamp riding the cart.

## Alternatives considered

- Evaluate copy tracks in the 2D `applyPose` path by blending scene object `X`/`Y`. It was the branch's first attempt; #3247 is 3D only, the format refuses copy tracks in 2D cutscenes, and it never restored the object, so `Seek` depended on the previous frame.
- Always decompose rotation with `sceneRotFromQuat`. Its Y stays within ±90°, which turns a single-axis copy of a large yaw into X and Z half turns and copies the wrong angle.
- Restore every channel of the constrained object each frame. It would undo channels the track never writes, such as an unrelated `animation` clip's scale, outside the copy track's clips.

## Consequences

`TimelinePlayer` plays copy tracks, and the file-ordered pass lets `aim` and `copy` feed each other. Rotation and scale copies silently skip a frame under sheared parent chains; location still applies.
