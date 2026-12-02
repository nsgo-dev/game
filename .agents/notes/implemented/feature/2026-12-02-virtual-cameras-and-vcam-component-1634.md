# Agent Note: 2D and 3D Virtual Cameras, Director Blends, Confiner3D, Impulses, and Scene vcam Components (#1634)

Status: implemented

## Problem

Games using `scene3d` (`OrbitController`, `FPSController`, `ThirdPersonController`) and `tilemap` (`CameraRig`, #1367) had independent camera controllers and cutscene camera tracks (#1633), but no shared priority-arbitrated virtual camera director for smoothly blending between gameplay rigs, boss-room fixed or look-at shots, spline dollies, multi-target group framing, 3D volume confinement, or reduced-motion-aware additive impulse shakes—nor scene-authored `vcam` / `vcam_trigger` components in `.scene.yaml`.

Existing notes checked before implementation: `2026-11-27-repository-layout-2.md` (package stability and layout), `2026-12-02-camera2d-rig-and-trauma-shake-1367.md` (`tilemap.CameraRig` contract), `2026-12-02-cutscenes-3d-timeline.md` (`pkg/cutscene` timeline cameras & `BlendOut`), and `2026-11-29-scene-3d-objects-1393.md` (`Path3DDoc` on `ObjectDoc`).

## Decision

1. **New experimental package `pkg/camera` rather than extending `pkg/tilemap`**:
   - `pkg/tilemap` is marked `Stable` (`docs/en/stability.md`), which prohibits importing experimental packages such as `pkg/scene3d`, `pkg/resource`, `pkg/math3d`, `pkg/tween`, or `pkg/a11y`.
   - Placing `Director`, `VirtualCamera`, `Confiner3D`, `ImpulseSource`, `Path3D`, and `BlendDef` in `pkg/camera` (Experimental) lets a single package unify 2D (`tilemap.Camera`, `tilemap.CameraRig`, `tween.BezierPath`) and 3D (`scene3d.Camera`, `OrbitController`, `FPSController`, `ThirdPersonController`, `math3d.Curve3D`) without violating stability boundaries or introducing import cycles (`sceneformat` and `cutscene` both import `pkg/camera`, while `pkg/camera` imports neither).
2. **Interruptible priority-driven `Director` pipeline (`Director.Step`)**:
   - Arbitrates enabled registered cameras by descending integer priority (`Solo(vcam)` overrides while active; equal priorities break deterministically by registration order in `Add`).
   - Resolves transitions using per-pair overrides (`SetBlendOverride` / `SetBlendOverrideByName`) before `Director.DefaultBlend`, supporting `BlendCut`, `BlendLinear`, `BlendSmooth`, `BlendEaseIn`, `BlendEaseOut`, `BlendEaseInOut`, `resource.Interp`, and `*resource.Curve`.
   - Interrupting an active transition captures the current live blended 2D/3D pose as the new blend origin (`blendFrom3D` / `blendFrom2D`) so chained priority flips never snap backward.
   - Applies confinement (`Confiner3D` supporting axis-aligned `AABB`, oriented box, and convex plane/point hulls with optional exponential smoothing; `Director.Bounds2D` for 2D) **before** post-blend additive impulses so impact shake does not fight room walls or leave permanent drift when decayed.
   - Computes impulses via deterministic SplitMix64 value noise scaled by `ImpulseGain` and reduced-motion accessibility settings (`Director.Assist` takes precedence if non-nil, else `Director.Scope.Env().ReduceMotion()`, else `Director.ReduceMotion`), with zero steady-state heap allocations in `Director.Step`.
3. **Built-in `sceneformat` components (`vcam`, `vcam_trigger`) and `cutscene` integration**:
   - Registered `"vcam"` and `"vcam_trigger"` (`VCamComponentVersion = 1`) in `sceneformat` schema and `editor` inspector, with `BuiltScene.BuildVCamDirector` / `BuildVCamDirector` building a `*VCamSystem` that updates cameras and responds to trigger occupancy (`PhysicsTriggerEvent` or manual `NotifyEnter`/`NotifyExit`).
   - Added `TimelineTarget.Director` and `CutscenePriority` to `pkg/cutscene`, configuring a zero-jump cut override when `BlendOut > 0` so cutscene `blendOut` and `Director` blends never double-blend.

## Alternatives considered

- **Placing `Director2D` in `pkg/tilemap` and `Director3D` in `pkg/scene3d`**: Rejected because shared blend curves (`pkg/resource`), a11y reduced-motion policy (`pkg/a11y`), 2D/3D scene triggers (`pkg/sceneformat`), and `pkg/cutscene` handoffs share identical arbitration and blend-interruption semantics, while `pkg/tilemap` cannot import experimental `pkg/resource` or `pkg/a11y`.
- **Updating starter `template/action3d` or `template/platformer2d` code in the same PR**: Deferred because CI verifies `template/*/template` with `GOWORK=off` against a pinned upstream module revision that does not yet contain `pkg/camera`; templates can adopt `pkg/camera` in a follow-up PR bumping `go.mod.tmpl`.

## Consequences

- **Benefits**: 2D and 3D games share one deterministic virtual camera pipeline covering priority arbitration, interruptible blends, spline dollies, weighted group framing, 3D convex confiners, reduced-motion-scaled impulses, scene-authored `vcam`/`vcam_trigger` workflows, and seamless cutscene handoff.
- **Costs and follow-ups**: Adds `pkg/camera` to the root module and exports `vcam` / `vcam_trigger` definitions to `website/public/schemas/scene.v1.json`–`scene.v4.json`. Follow-up work can adopt `pkg/camera` in `template/action3d` and `template/platformer2d` once a commit containing `pkg/camera` is released, and add viewport gizmo handles for `vcam` frustums/dollies in `pkg/editor`.
