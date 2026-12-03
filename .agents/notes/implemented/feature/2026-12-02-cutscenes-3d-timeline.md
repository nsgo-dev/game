# Agent Note: 3D timeline cutscenes, camera actions, blendOut and anim3d state binding

Status: implemented

## Problem

Version 2 timeline cutscenes (`pkg/cutscene`, introduced in [cutscenes-timeline-yaml](./2026-11-25-cutscenes-timeline-yaml.md)) only drove 2D scenes (`sceneformat.BuiltScene` / `SceneDoc`, `vec2` positions, and 2D `CameraDoc` `x`/`y`/`zoom`). Scene files have supported 3D transforms, lights, cameras (`Camera3DDoc`), models (`scenemodel`), and `Path3D` curves since scene version 4, so 3D games had to script intro fly-overs, camera cuts, and actor choreography in Go against `scene3d.Camera` and `anim3d` by hand (#1633).

## Decision

Extend `pkg/cutscene`'s version 2 schema (`cutscene.v2.json`) and `TimelinePlayer` backward-compatibly to run 3D timeline cutscenes on version 4+ 3D scenes, enforce 2D/3D scene separation in both `TimelinePlayer` and `pkg/tooling/assetcheck`, and expose `Camera3D()` / `ActorPose3D()` alongside `Scene3DTarget`:

- **Backward-compatible v2 schema (`pkg/cutscene/format.go`)**: keep `CurrentVersion = 2` and leave `cutscene.v1.json` untouched (`BlendOut` is added to `cutsceneV2Fields` in `tools/gameschema/main.go` and refused in version 1 and video cutscenes). Add top-level `Cutscene.BlendOut` and optional 3D `Clip` fields (`pos`, `lookAt`, `euler`, `fromPos`, `toPos`, `fromLookAt`, `toLookAt`, `fromEuler`, `toEuler`, `offset`, `fov`, `fromFov`, `path`, `radius`, `height`, `startAngle`, `endAngle`, `fromYaw`, `toYaw`, `fromRot`, `toRot`, `fromScale`, `toScale`, `crossfade`) with `omitempty` (and `flow` on `*[3]float32` vectors) so existing 2D timeline files round-trip byte-for-byte unchanged.
- **3D actions & strict validation**:
  - Camera actions: `shot` (fixed `pos` plus one of `target`+optional `offset`, `lookAt`, or `euler` degrees, optional `fov`), `move` (smooth pose easing via `scene3d.Camera.Lerp`), `orbit` (circling `target` or `lookAt` at `radius`, `height`, `startAngle -> endAngle`), `dolly` (arc-length parameterized Bezier follow along a `Path3D` object with optional `target`/`lookAt` or tangent facing), and `useCamera` (live world transform + projection of a scene `Camera3DDoc` object).
  - Actor actions: `move3d` (straight line or `Path3D` with explicit `fromYaw`/`toYaw` or automatic XZ motion facing, keyed `fromRot`/`toRot` and `fromScale`/`toScale` as [the move3d rotation and scale note](2026-12-04-cutscene-move3d-rotation-scale.md) describes, optional `state` + `crossfade`) and `state` (shared between 2D and 3D, with optional `crossfade`).
  - `Validate` refuses mixing 2D-only actions (`hold`, `pan`, `follow`, `walk`, `drop`, `patrol`) and 3D-only actions (`shot`, `move`, `orbit`, `dolly`, `useCamera`, `move3d`) within one cutscene, refuses non-finite numbers, invalid `fov`/`radius`/negative durations, and wrong fields per action.
- **Runtime 3D binding (`pkg/cutscene/timeline3d.go`)**: `TimelineTarget.Scene3D` (`*Scene3DTarget`) binds `scenemodel.Built`, `scenemodel.Renderer`, optional `SceneDoc` / custom `scene3d.Node` lookup, `anim3d.StateMachine` / `anim3d.Graph` callbacks, `GameplayCamera` callback, and `OnActorPose3D`. Over `[Length - BlendOut, Length]`, `evalCamera3D` blends the cutscene camera into `GameplayCamera()` via `scene3d.Camera.Lerp`, making `Seek(t)` and stepped `Update(dt)` mathematically identical at every timestamp. `Skip()` applies the final `Length` pose (completing `BlendOut`) while reporting the skipped timestamp in `Result.Position`.
- **Cross-file `game check` validation (`pkg/tooling/assetcheck/cutscene.go`)**: `SceneIs3D` classifies version 4+ scenes carrying 3D features (`environment`, 3D cameras/lights, meshes/models/gridMaps/CSG/`Path3D`/decals/3D particles/sprites/labels/probes/occluders, or 3D transforms). `assetcheck` refuses 2D-only actions in 3D scenes and 3D-only actions in 2D or `< v4` scenes naming the clip, and checks `useCamera` targets have `camera` and `dolly`/`move3d` `path` targets have `path3d`.

### On-the-spot audit of related notes

- [cutscenes-timeline-yaml](./2026-11-25-cutscenes-timeline-yaml.md): partial overlap (owns the v2 timeline schema, `Player`, `refs`, and `assetcheck` foundation; this note extends it for 3D scenes without reversing any v2 invariants).
- [editor-cutscene-timeline-review](./2026-11-25-editor-cutscene-timeline-review.md): partial overlap (editor timeline labels updated for the new 3D clip actions; editor 3D viewport scrubbing remains separate).

## Alternatives considered

1. **Bump `cutscene.CurrentVersion` to 3 for 3D cutscenes**: cleanest version boundary, but would force publishing and maintaining a third schema (`cutscene.v3.json`) for purely additive clip actions on the same track/clip timeline model, and would require migrating existing v2 tooling and tests. Extending v2 with `omitempty` fields preserves 100% byte-for-byte v2 2D compatibility while keeping one timeline schema (`cutscene.v2.json`).
2. **Create a separate `pkg/cutscene3d` package to avoid importing `scenemodel` / `anim3d` in `pkg/cutscene`**: keeps `pkg/cutscene`'s dependency list smaller, but splits `TimelineTarget.Scene3D`, `TimelinePlayer.Camera3D()`, and `Player.PlayTimeline` across two packages contrary to issue #1633's unified API. Because `pkg/cutscene`, `pkg/scenemodel`, and `pkg/anim3d` are all Experimental and zero 2D examples (`examples/caverun`) import `pkg/cutscene`, keeping the 3D binding in `pkg/cutscene` avoids package fragmentation without bloating 2D binaries.
3. **Wire the 3D intro directly into `template/action3d/template` in this PR**: directly demonstrates the intro in a shipped template, but CI runs `Test template action3d` under `GOWORK=off` against the older pinned `github.com/nsgo-dev/game` version in `template/action3d/template/go.mod.tmpl`, so referencing newly added `pkg/cutscene` symbols inside `template/action3d/template` fails CI until a release bumps the template pin. The 3D cutscene shot, dolly, actor moves, anim3d state crossfade, blendOut, and rendered golden frames are verified in `pkg/cutscene` tests and ready to wire into `template/action3d` once the template module pin advances.

## Consequences

- **Benefits**: 3D games author camera choreography (`shot`, `move`, `orbit`, `dolly`, `useCamera`), `blendOut`, 3D actor paths, and `anim3d` state crossfades in deterministic YAML validated by `cutscene.v2.json` and `game check`, with lossless `Seek`/`Skip`/`Reset` and zero breaking changes to 2D cutscenes.
- **Costs**: `pkg/cutscene` now imports `pkg/scenemodel` and `pkg/anim3d` (all Experimental; portable to `-target web`; no impact on `examples/caverun`). `Clip` carries optional 3D pointer fields checked on every `Validate` call.
