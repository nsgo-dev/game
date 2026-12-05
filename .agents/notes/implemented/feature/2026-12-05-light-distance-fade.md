# Agent Note: Light distance fade

Status: implemented

## Problem

Scene light `fade` fields (`sceneformat.FadeSettings` on `LightDoc.Fade`) parsed and validated but had no runtime effect, so point and spot lights stayed fully bright at every camera distance, and the single spot and point shadow slot stayed on the first caster in document order however far it was (#3234).

## Decision

- **Curve**: `scenemodel.LightFade(f, d)` follows Godot's `Light3D` distance fade. The light factor is `1 - smoothstep(begin, begin + length, d)`, a hard cut at `begin` when `length` is 0, and stays 1 when `begin` and `length` are both 0. The shadow factor uses the same curve from `shadow` (or `begin` when `shadow` is 0) times the light factor, so a shadow never outlives its light. A fade with only `shadow` set is a hard shadow cut and leaves the light at full strength: an earlier draft let that case fall into the `length: 0` branch at distance 0, which turned the light off everywhere.
- **Camera**: `Renderer.PrepareScene` passes its `cam.Pos` to `appendSceneLightsFiltered` and `shadowLights`, the same position the lightmap rig (`lightRigNear(cam.Pos, true)`) already used, so the clustered, shadow and lightmap paths of one frame fade from one camera. The editor viewport, probe baking and screenshots pass cameras that are not the scene's camera object. Only the public `SceneLights`, `LightRig`, `DynamicLightRig` and `ShadowLights` fall back to the active camera object (or the origin).
- **Shadow slot**: one predicate, `Shadows && shadowFactor > 0`, decides whether a point or spot light is a caster in `lightRigNear`, `appendSceneLightsFiltered` and `shadowLights`. A caster whose shadow has faded out but whose light has not is lit like any other light, so slot 0 of the rig stays the light whose shadow map is rendered.
- **Skipping**: only a light factor of 0 drops a light; lights without `fade` keep exactly the rig and cluster entries they had before, including lights of intensity 0.
- **Directional lights**: parsing refuses a non-zero `fade` with a field error at `light.fade`, as it refuses `range`, because a directional light has no position to measure from.

## Alternatives considered

- **Fade in the shader**: rejected because light selection (rig slots, cluster list, shadow caster) happens on the CPU, and only CPU-side fading frees a faded light's slot.
- **Fade off whenever `begin` and `length` are both 0, ignoring `shadow`** (the issue's wording): rejected because it silently ignores a document that sets only `shadow`; treating it as a shadow-only cut keeps every set field meaningful.

## Consequences

- Spot and point shadows are still on or off: the shadow factor only decides which light holds the shadow slot. Partial shadow strength (`Strength` on `render3d.SpotShadowUniform` and `PointShadowUniform`, and reading `shadow.opacity` for local lights) needs a uniform and WGSL change and stays open in #3234.
- Golden renders of the issue's FadeRow scene are not added yet; `light_fade_test.go` checks the same scene's rig, cluster and shadow-slot results on the CPU.

## Verification

- `pkg/scenemodel/light_fade_test.go`: the helper table (including shadow-only fades), FadeRow rig and cluster intensities (near full, mid about half, far absent, lights without fade unchanged), and slot 0 matching `ShadowLights` when a caster's shadow fades before its light, from both the scene camera and a passed camera position.
- `pkg/sceneformat/scene3d_test.go`: a directional light with `fade` is refused at `light.fade`.
