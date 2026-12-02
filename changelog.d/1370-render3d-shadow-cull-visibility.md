### Added

- `game/render3d`: per-object shadow casting modes (`ShadowOn`, `ShadowOff`, `ShadowDoubleSided`, `ShadowOnly`), `DrawItem.Layer` / `ExtraCullMargin` / `SkipOcclusion`, light and shadow cull masks (`LightMask`, `ShadowMask`) across direct/clustered/shadow/extended material shaders and CPU references, distance `VisibilityRange` with hysteresis and 4x4 Bayer screen-door dithering, `Queue.Visible`, `Queue.BuildShadowCasters`, `DrawCasterWithMode`, and zero-allocation re-entrancy-safe `VisibilityTracker` (#1370).
- `game/scene3d`: `VisibleOnScreenNotifier3D` for multi-camera frustum and distance-range on-screen enter/exit notifications with hysteresis, re-entrancy safety, and zero steady-state allocations (#1370).
- `game/sceneformat`, `game/scenemodel`: scene v4 YAML fields `castShadow`, `layers`, `visibilityRange`, `skipOcclusion`, `extraCullMargin` on objects/overrides and `lightMask`, `shadowMask` on 3D lights, updated `scene.v4.json`, and `scenemodel.Renderer` shadow-mode/mask/dither rendering plus per-object visibility tracking (`SetLayerMask`, `Visible`, `EnteredObjects`, `ExitedObjects`, `DispatchVisibility`, `ResetVisibility`) (#1370).

### Changed

- `game/render3d`: extended `LightUniformSize` (1056 -> 1168), `PBRDrawUniformSize` (176 -> 192), `MaterialUniformSize` (64 -> 80), `ExtendedMaterialUniformSize` (96 -> 112), `ClusterLightGPUSize` (64 -> 80), and `ClusteredFallbackUniformSize` (1040 -> 1296) with 16-byte-aligned `u32` layer/light bitmasks and fixed-point visibility dither dissolve parameters (#1370).
