# Agent Note: Scene color modulate, per-object visibility, layer tint/transform/autoscroll, and visibility layers

Status: implemented

## Problem

Authors and runtime code needed four closely related 2D scene presentation controls (#1368) that previously required per-sprite workarounds or custom render hooks:

1. Hierarchical color tinting (`modulate`) and non-inherited self tinting (`selfModulate`) across sprites, skeletal rigs, and particle emitters, plus whole-scene tinting (`Scene.Tint` / `SceneDoc.Modulate`).
2. Per-object visibility (`ObjectDoc.Visible`) that hides an entire object subtree from both drawing and hit testing without mutating layer visibility or removing objects.
3. Layer-level presentation (`Tint`, `Opacity`, `Scale`, `Rotation`, `AutoscrollX`/`AutoscrollY` wrapping cleanly across `RepeatX`/`RepeatY`) for parallax clouds, atmospheric overlays, and stylized passes.
4. Visibility layer masks (`VisibilityLayers` on layers and objects, `CullMask` on `Scene`, `BuiltScene`, and `SplitViewport`, backed by project-named layers in `game.yaml`) so split-screen cameras and minimaps can show or hide specific layers and objects without duplicating scenes.

Implementing these naively ran into four cross-package constraints:
- `core.Drawing.SetAlpha` replaces global alpha rather than multiplying it, and `sprite.Sprite.Tint == 0` (transparent black) means *untinted* in `pkg/sprite`, while `DrawAtlas` only supports untinted sprites.
- Existing callers construct `&scene.Layer{Name: "fg"}` struct literals with zero-valued `Opacity` and `Scale` expecting full opacity (`1`) and unit scale (`1`).
- Bumping `sceneformat.CurrentVersion` would break `apidiffcheck` (exported constant change) and published schema tests in `tools/gameschema`.
- `LayerOverride` and `ObjectOverride` must distinguish "omitted (inherit base)" from "explicitly cleared (`visibilityLayers: []`)".

## Decision

### Additive v4 scene schema and `game.yaml` visibility layers

- `sceneformat.CurrentVersion` remains `4`, and all new YAML fields are strictly optional with deterministic defaults so existing v1–v4 scene files load unchanged and round-trip byte-for-byte.
- `SceneDoc` adds `modulate`; `LayerDoc` adds `tint`, `opacity`, `autoscrollX`, `autoscrollY`, `scale`, `rotation`, and `visibilityLayers`; `ObjectDoc` adds `modulate`, `selfModulate`, `visible`, and `visibilityLayers`.
- `LayerOverride` and `ObjectOverride` mirror every new field as pointers, using `*[]string` for `VisibilityLayers` so `nil` keeps the base value while `&[]string{}` (`visibilityLayers: []`) clears it and round-trips losslessly through `yaml.v3`.
- Color fields require strict `#rrggbb` or `#rrggbbaa` hex strings (matching `sceneformat` color validation), numeric fields reject `NaN`/`Inf` (and opacity must be in `[0, 1]`), and `visibilityLayers` rejects empty or duplicate names.
- `project.File` adds `visibilityLayers: [{name, bit}]` (unique non-empty names, unique bits `0..31`) in `game.yaml`. `project.Resolver.VisibilityLayers()` implements `sceneformat.VisibilityLayerResolver`, and `pkg/tooling/assetcheck` validates every scene's `visibilityLayers` names against the project's `game.yaml` with YAML line/column diagnostics.

### Hierarchical `WorldModulate` and `WorldVisible` propagation

- `BuiltObject` exposes `WorldModulate core.Color` (final RGBA color applied to the object's own drawables) and `WorldVisible bool` (`parent.WorldVisible && doc.IsVisible()`), while keeping an unexported `inheritedModulate` color that multiplies parent `inheritedModulate × doc.Modulate` without `doc.SelfModulate`.
- `WorldModulate` is `inheritedModulate × doc.SelfModulate`. Children inherit `inheritedModulate` only, so `selfModulate` never leaks to descendants.
- When syncing `WorldModulate` onto `sprite.Sprite`, `particles.Emitter`, and `skeletal.Skeleton`, the RGB and alpha channels are split: alpha multiplies into `WorldAlpha`, and RGB is encoded as `rgb | 0xff`—or left as `0` when RGB is white (`0xffffff`) so untinted sprites remain on the `DrawAtlas` fast path and fully transparent black tints never collide with the `Tint == 0` untinted sentinel.
- When `WorldVisible` is `false`, `BuiltObject` hides its sprite, skips emitter and skeleton drawing, and is skipped along with its entire subtree by `BuiltScene.HitTest` / `HitTestAll` and the 2D editor viewport. `SpawnEntitiesWith` and `BuildNodes3D` also propagate `!o.IsVisible()`.

### Zero-value-safe `scene.Layer`, tint/transform rendering, and `CullMask`

- `scene.Layer` tracks unexported `opacitySet` and `scaleSet` booleans. `NewLayer` and `NewParallaxLayer` initialize `Opacity: 1, Scale: 1, opacitySet: true, scaleSet: true`; zero-value struct literals default to `EffectiveOpacity() == 1` and `EffectiveScale() == 1`, while `SetOpacity(0)` / `SetScale(0)` explicitly allow zero.
- `Layer.Step(dt)` (called automatically by `Layer.update`) advances `OffsetX`/`OffsetY` by `AutoscrollX`/`AutoscrollY` and wraps into `[0, RepeatX)` / `[0, RepeatY)` whenever repeat period is finite and positive, guarding against `NaN`/`Inf` `dt`.
- `Scene.Tint`, `Layer.Tint`, and `Layer.Opacity` compose multiplicatively in `pkg/scene`: untinted opaque layers take the existing zero-allocation fast path, while modulated layers temporarily modulate batches/sprites/tilemaps/drawables (restoring sprite fields immediately after draw and post-multiplying emitted `core.Drawing.Ops` for custom drawables).
- `Layer.Rotation` and `Layer.Scale` apply around the camera view center on both draw and hit-test inversion (`invertLayerRotScale`).
- `Layer.VisibilityLayers`, `Scene.CullMask`, `BuiltScene.CullMask`, and `SplitViewport.CullMask` use `uint32` bitmasks where `0` means "all layers" (`layerMask == 0 || cullMask == 0 || (layerMask & cullMask) != 0`). `SplitScreen.Draw`, `HitTest`, and `HitTestAll` save, apply, and restore `Scene.CullMask` per viewport.

## Alternatives considered

### Bump `sceneformat.CurrentVersion` to 5

Creating `scene.v5.json` for the new fields would cleanly mark the addition in the file header, as v2–v4 did earlier. It was rejected because changing the exported `CurrentVersion` constant breaks `apidiffcheck` and existing v4 tooling/tests; recent additive scene sections (CSG, sound zones, decals, lightmaps, parameters, connections) all extend v4 with optional fields and regenerate `scene.v4.json`.

### Multiply modulate via `core.Drawing.SetAlpha` / a canvas-level tint op

Applying layer or object tint solely through `core.Drawing` state would avoid touching `pkg/skeletal` and `pkg/particles`. It was rejected because `core.Drawing.SetAlpha` replaces rather than multiplies active alpha, `sprite.Sprite.draw` overwrites `SetAlpha` per sprite, and `core.Drawing` has no stackable RGB tint state—so `Skeleton.Tint`, `Emitter.Tint`, and per-draw modulation with restore are required for exact multiplicative semantics.

### Use `[]string` (non-pointer) on `LayerOverride` / `ObjectOverride`

Using a plain slice on override structs is simpler in Go, but `yaml.v3` with `omitempty` cannot distinguish "field omitted (keep base layers)" from "`visibilityLayers: []` (clear base layers to all)". Using `*[]string` preserves lossless round-trip and matches how pointer overrides work for booleans and floats.

## Consequences

- **Benefits**: Sprites, skeletons, particles, tilemaps, and custom drawables compose modulate, layer tint/opacity, transforms, autoscroll, visibility, and split-screen cull masks consistently across `pkg/scene`, `pkg/sceneformat`, `pkg/project`, `pkg/tooling/assetcheck`, and `pkg/editor`, with zero breaking API changes and zero steady-state allocations on untinted layers.
- **Costs**: Modulated custom `scene.Drawable`s require scanning the `core.Drawing.Ops` slice appended by that drawable, and `SceneDoc`/`LayerDoc`/`ObjectDoc` merge and override tests must cover the expanded field set.
