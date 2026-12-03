### Added

- `game/pkg/scenemodel`: `RendererOptions.ShadowResolution` and `RendererOptions.PointShadowResolution` size the shadow maps (defaults 512 and 256, as before) (#3084).

### Fixed

- `game/pkg/scenemodel`: `Renderer` reads a scene light's `shadow.bias`, `normalBias`, `opacity` and `maxDistance`, so `maxDistance` fits the directional shadow map to the scene near the camera instead of the whole scene, and `RenderStats.TextureBytes` counts shadow maps at their real size when render3d tracks no resources (#3084).
