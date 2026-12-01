# Agent Note: 2D CameraRig, Trauma Shake, and CameraDoc Follow Schema (#1367)

Status: implemented

## Problem

`tilemap.Camera` previously exposed only `Follow(target, smoothing, dt)` (single exponential position smoothing plus a hard `Clamp` to `Bounds`) and `Shake(intensity, duration)` (one-shot random displacement without roll, smooth noise, or additive stacking). Platformers and top-down games needed drag margins (dead zones), target offset, velocity look-ahead, separate position/rotation/zoom smoothing, eased bounds transitions when entering a new camera zone, and additive trauma-driven offset + roll shake—both in Go and authored in plain-text `.scene.yaml` files (`sceneformat.CameraDoc`) while keeping `pkg/tilemap` 100% backward-compatible as a Stable package and deterministic for replays.

## Decision

1. **Additive `tilemap.CameraRig` beside `tilemap.Camera`** (`pkg/tilemap/camera_rig.go`):
   - `CameraRig` wraps `*Camera` with `Offset`, `DeadZone` (view-fraction `core.Bounds` centered on `Origin`, with `DragMargins(left, right, top, bottom)` for asymmetric margins), `LookAhead` + `MaxLookAhead`, `PositionSpeed`, `RotationSpeed`, `ZoomSpeed`, `LimitSpeed`, and `FollowRotation`, plus `Step`, `SetZoom`, and `Snap`.
   - `Camera.Follow` and `Camera.Clamp` remain untouched so every existing caller keeps identical behavior and `apidiffcheck` reports zero incompatible changes on the Stable `pkg/tilemap` package.
   - `Step` advances zoom and shortest-arc rotation (`math.Remainder`) first so dead-zone and bounds extents reflect the current frame, updates an internal dead-zone anchor in camera-local axes (yielding exact silence for movements inside the dead zone), smooths look-ahead and position with `1 - exp(-speed*dt)` (guarded for `dt <= 0`, huge `dt`, and non-finite inputs), and eases an internal effective bounds rectangle toward `*Camera.Bounds` at `LimitSpeed` before clamping—avoiding both bounds-switch jumps and wall-lag when leaving a clamped edge. `Step` performs zero heap allocations.
2. **Additive deterministic trauma shake on `tilemap.Camera`** (`pkg/tilemap/camera.go`):
   - `Camera.AddTrauma(amount)` accumulates trauma in `[0, 1]` instead of replacing active hits; `Camera.SetTrauma`, `Camera.Trauma`, `Camera.ShakeRoll`, `ShakeProfile`, and `DefaultShakeProfile` configure and inspect it.
   - `Camera.Update(dt)` decays trauma linearly at `ShakeProfile.Decay` per second and samples three independent SplitMix64-seeded 1D quintic smoothstep value-noise channels (X, Y, roll) scaled by `trauma²` with zero heap allocations and zero new package imports.
   - `WorldToView`, `ViewToWorld`, `VisibleBounds`, `Apply`, `ShakeOffset`, and `Parallax` include both legacy `Shake` and trauma offset/roll, while `Clamp` and `ApplyPinchPan` continue ignoring transient shake so shake never permanently drifts `Camera.X`/`Y`/`Rotation`.
3. **Optional `camera.follow` and `camera.shake` blocks on `sceneformat.CameraDoc`** (`pkg/sceneformat/format.go`, `build.go`, `resolve.go`, `merge.go`):
   - `CameraDoc` gains optional `Follow *CameraFollowDoc` (with `DeadZone *CameraDeadZoneDoc` using `left`/`right`/`top`/`bottom` fractions where `left+right <= 1` and `top+bottom <= 1`) and `Shake *CameraShakeDoc`, both omitted when nil so existing scenes round-trip byte-identically across schema versions 1–4.
   - `Validate` rejects non-finite values, negative speeds/limits/shake parameters, and out-of-range dead-zone margins with exact `FieldError` paths; `Parse` refuses unknown keys; `Merge` merges sub-fields cleanly; `CameraDoc.BuildCamera`, `CameraDoc.BuildRig`, `BuiltScene.NewCamera`, and `BuiltScene.NewCameraRig` wire scene settings into `tilemap.Camera` and `tilemap.CameraRig`.
   - `pkg/editor` preserves `Follow` and `Shake` through deep cloning, undo/redo, and merge conflict resolution, and draws the `camera.follow.deadZone` dashed rectangle inside the 2D camera frame overlay using palette tokens.
   - `template/platformer2d` is intentionally not updated in this change because CI tests `template/platformer2d/template` with `GOWORK=off` against the module version pinned in `go.mod.tmpl` (not the PR checkout); adopting `CameraRig` in the template happens in a follow-up commit once this API is merged and pinned.

## Alternatives considered

- **Adding dead zone, look-ahead, and limit smoothing fields directly onto `tilemap.Camera`**: Rejected because `Camera` is a lightweight view/projection value copied by `Parallax` and `rooms.Director`; keeping follow-rig state (`anchor`, `lookAhead`, smoothed `effBounds`, `targetZoom`) on `CameraRig` keeps `Camera` small, preserves zero-value simplicity, and avoids carrying rig state onto parallax camera copies.
- **Replacing legacy `Camera.Shake` with trauma shake**: Rejected because `pkg/tilemap` is a Stable package and existing callers and tests depend on `Shake(intensity, duration)`'s exact cancellation and duration semantics.
- **Smoothing an unclamped raw camera position instead of smoothing the bounds rectangle**: Rejected because letting an unclamped target drift deep outside a room wall creates noticeable lag when the player turns around and leaves the wall; smoothing the effective bounds rectangle gives jump-free room transitions with zero wall lag inside a room.
- **Authoring `deadZone` in YAML as `{x, y, width, height}` instead of `{left, right, top, bottom}`**: Rejected because `x`/`y` is ambiguous between top-left and center offset for authors, whereas `left`/`right`/`top`/`bottom` view fractions match Godot's `Camera2D` drag margins and map cleanly via `tilemap.DragMargins`.

## Consequences

- **Benefits**: 2D games get deterministic, zero-allocation drag margins, look-ahead, offset, shortest-arc rotation smoothing, zoom smoothing, smoothed bounds transitions, and additive noise-based trauma shake (with roll) in both Go and YAML scenes, with zero breaking changes to `pkg/tilemap` and zero new dependencies.
- **Costs and follow-ups**: `CameraDoc` JSON schemas (`scene.v1.json`–`scene.v4.json`) grow by three optional definitions (`CameraFollowDoc`, `CameraDeadZoneDoc`, `CameraShakeDoc`). Updating `template/platformer2d` to use `CameraRig` must follow in a post-merge commit that also bumps `template/platformer2d/template/go.mod.tmpl` to a commit containing `tilemap.CameraRig`.
