### Added

- `game/scenemodel`: material files can reference `.ktx2` textures (detected by magic bytes in `Assets`, with a new `KTX2Resolver` interface and `Texture.KTX2` field) and glTF models using `KHR_texture_basisu` (required or optional) now route KTX2 textures through `render3d.LoadKTX2` with their `game.filter` honored and resident `RenderStats.TextureBytes` accounted (#1484).
- `game/render3d`: `KTX2Upload.ColorSpace` (`KTX2ColorSpaceAuto`, `KTX2ColorSpaceSRGB`, `KTX2ColorSpaceLinear`) controls sRGB vs linear sampling for `LoadKTX2` and `StartLoadKTX2`, and `UploadGLTFMaterials` / `UploadGLTFUnlitMaterial` upload `KHR_texture_basisu` KTX2 textures directly (#1484).
- `game/tooling/assetbuild`: `assets.models` targets and model `.import.yaml` sidecars accept `textureFormat: uastc` to pack a glTF model's PNG/JPEG textures into `KHR_texture_basisu` UASTC KTX2 (honoring per-image sidecar `filter`, `mipmaps`, and `srgb` settings) (#1484).

### Changed

- `game/gltf`: `Document.DecodeImage` returns an error naming `KHR_texture_basisu` on KTX2 images, `Document.ImageKTX2` also accepts `data:image/ktx2;base64,...` and extensionless Basis Universal sources, and `LoadFS` bounds external file reads and rejects unsafe URIs (#1484).
- `game/tooling/assetcheck`: `game check` validates `.ktx2` material texture headers and `game.filter` metadata and checks all material texture map fields (`normalMap`, `ormMap`, `metallicMap`, `roughnessMap`, `emissiveMap`) (#1484).
- `examples/lantern3d`: ships its embedded diorama textures as UASTC KTX2 via `KHR_texture_basisu` (#1484).
