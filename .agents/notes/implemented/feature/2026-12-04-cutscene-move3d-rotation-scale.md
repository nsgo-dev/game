# Agent Note: Cutscene move3d keys rotation and scale and keeps pitch and roll

Status: implemented

## Problem

A 3D `move3d` clip carried only position and yaw, and `writeActor3D` replaced a built node's whole `Local.Rot` with a pure yaw, so an actor's authored `rotX`/`rotZ` vanished as soon as a clip touched it (#3086). No seekable clip could key pitch, roll or scale on a `scenemodel.Built` node either: `kind: animation` writes those fields only onto the scene doc, and only 2D built objects are synced from it.

## Decision

`actorPose3D` in `pkg/cutscene/timeline3d.go` carries the full rotation (`rot`) and `scale` beside `pos` and `yaw`, initialized from the built node's `Local` or from `sceneformat.ObjectLocalTransform3D` of the doc object. `writeActor3D` writes `pos`, `rot` and `scale` to the node.

A yaw change (`fromYaw`/`toYaw` or auto-facing) is applied as a turn around +Y by `newYaw - startYaw` on top of the clip's starting rotation, so pitch and roll survive and an untilted actor gets exactly the pure yaw it got before.

`move3d` gains `fromRot`/`toRot` (`[x, y, z]` degrees in the scene's `rotX`/`rotY`/`rotZ` convention, the quaternion Rz * Ry * Rx, slerped) and `fromScale`/`toScale` (lerped per axis). `toRot` cannot be combined with `fromYaw`/`toYaw`; each `from*` needs its `to*`. A `move3d` clip needs at least one of `toPos`, `path`, `toYaw`, `toRot` or `toScale`, so an actor can turn, tip or grow in place. After a keyed rotation, the actor's yaw is the heading of its forward vector.

The scene doc mirrors the pose: without a keyed rotation it keeps the authored `rotX`/`rotZ` and writes `rotY = yaw` as before; with one it writes all three angles decomposed from the quaternion. Scale pointers are replaced only once a clip keys scale, and `Reset` (or an actor with no clip started yet) restores the original pointers, including nil.

## Alternatives considered

- Letting `kind: animation` drive 3D nodes by syncing `scene3d.Node.Local` from the doc after `applyAnimNumeric`: it reuses an existing track, but that code lives in `timeline_tracks.go`, which #3085 is reworking for 3D animation and activation tracks at the same time, and an animation track keys each Euler angle separately, so it cannot slerp a rotation.
- Reusing the camera's `fromEuler`/`toEuler` names on `move3d`: fewer field names, but the camera convention is intrinsic YXZ `[pitch, yaw, roll]` while scene objects are authored as `rotX`/`rotY`/`rotZ` (Rz * Ry * Rx); the same name meaning two orders would make copying an object's rotation into a clip silently wrong.
- Replacing only the yaw component of the scene Euler angles (`rotY`) instead of turning around +Y: the doc would stay closer to how it was authored, but a node built without a doc has no Euler angles to edit, and with roll the turn would happen about a tilted axis.

## Consequences

Built nodes and docs agree for every keyed rotation and scale. For a tilted actor that is only turned, the doc's `rotY` changes while the node turns around world +Y, which can differ slightly from what the doc's Euler angles describe; the built node is the rendered truth. `pkg/cutscene/timeline3d_transform_test.go` covers pitch and roll surviving a yaw-only clip and a turn in place, and rotation and non-uniform scale matching between `Seek` and stepping at every quarter second. This extends [the 3D timeline note](2026-12-02-cutscenes-3d-timeline.md).
