### Added

- `pkg/render3d`: post-tone-map `ColorAdjust` (brightness, contrast, saturation, and 2D horizontal strip LUTs with manual trilinear slice interpolation), Adobe `.cube` 3D LUT parser (`ParseCubeLUT`, `LoadCubeLUT`, `IdentityLUT`, `UploadCubeLUT`, `UploadLUTImage`), fragment-only `AutoExposurePass` (64×64 -> 1×1 log-average luminance reduction and GPU-resident 1×1 temporal adaptation), and `SSRPass` integrated into `PostStack3D` (view-space strided + binary-refinement ray marching, optional normal/roughness target, roughness cutoff, edge fade, and probe fallback) (#1389).
- `pkg/sceneformat`, `pkg/scenemodel`, `pkg/quality`, `pkg/tooling/refs`, `pkg/tooling/assetcheck`: added `lutStrength`, `autoExposure.enabled`, `ssr.enabled`, and `ssr.roughnessCutoff` to `version: 4` scene environments, resolved them in `scenemodel.Build` (with `LUTResolver` / `Assets.LUT` and `Environment.ForQuality`), added `quality.Preset.AllowSSR` / `AllowAutoExposure` (disabled on `Low`), tracked `.cube`/strip LUT references in `refs` (`FieldColorLUT`), and validated LUT files in `assetcheck` (#1389).

### Changed

- `pkg/render3d`: expanded `ToneMapUniformSize` from 48 to 80 bytes and added `@binding(3)` (LUT texture), `@binding(4)` (LUT clamp sampler), and `@binding(5)` (1×1 auto-exposure state texture) to `ToneMapWGSL` to support color grading, 2D strip LUTs, and GPU-resident auto exposure (#1389).
- `pkg/sceneformat`: an `autoExposure` block that leaves out both `minEV` and `maxEV` now adapts over `[-4, 4]` instead of pinning exposure at 0 EV, and `ssr.maxSteps` must be `0` or in `[4, 128]` (#1389).
- `pkg/render3d`: 2D strip LUT textures are limited to 64 points (`MaxLUTStripSize`, 4096 texels wide); `CubeLUT.StripImage` resamples 65-point `.cube` files down to 64 (#1389).
