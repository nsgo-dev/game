### Fixed

- `game/pkg/sceneformat`: `capsule` and `segment` 2D colliders and triggers build real capsule and segment bodies that follow their objects and honor `offsetX`/`offsetY`; a zero-length segment and a segment on a dynamic body are refused, and `chain`, which built a box, is no longer accepted.
- `game/pkg/sceneformat`: `RegisterInputBehaviorComponents` registers the eight input behavior schemas, which had no registration helper.
- `game/pkg/sceneformat`: scene light shadow and fade settings and sky `rotation`, `horizonCurve` and `sunDiskScale` refuse non-finite values, sky `top` must be a color on a procedural or physical sky, a decal's `layers` must be non-negative, color and asset scene parameter defaults must be a color and a project-relative path, and 3D render setting errors name their field in a stable order.
- `game/pkg/sceneformat`: CSG records drop the duplicate `useCollision` flag in favor of `collision`.
