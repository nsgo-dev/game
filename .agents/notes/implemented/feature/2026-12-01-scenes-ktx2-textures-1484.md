# Agent Note: KTX2 Scene Textures, glTF KHR_texture_basisu, and Model Packing

Status: implemented

## Problem

`game assets` already encoded textures to KTX2 and `render3d.LoadKTX2` transcoded and uploaded UASTC and BasisLZ/ETC1S textures directly into device-native block formats ([direct KTX2 transcoding](2026-12-02-ktx2-direct-transcoding-and-stepped-loading.md)), but the scene rendering pipeline (`pkg/scenemodel`, `pkg/render3d/gltf_material.go`, `pkg/render3d/unlit.go`) only called `image.Decode` over PNG and JPEG. Material files naming `.ktx2` failed with `"image: unknown format"`, glTF models using `KHR_texture_basisu` either rendered white (when `texture.source` was omitted) or fell back to CPU-decoded PNG/JPEG, `game assets` model targets had no option to convert a model's PNG/JPEG textures into `KHR_texture_basisu` KTX2 when packing a GLB, and `examples/lantern3d` still shipped embedded PNG textures.

## Decision

Connect the compressed KTX2 pipeline end to end across `pkg/gltf`, `pkg/render3d`, `pkg/scenemodel`, `pkg/project`/`pkg/importsettings`/`pkg/tooling/assetbuild`, `pkg/tooling/assetcheck`, and `examples/lantern3d`:

1. **`pkg/gltf` (`KHR_texture_basisu` accessor and safety contract)**:
   - `ExtensionsRequired` accepts `KHR_texture_basisu`, `Texture.ImageIndex()` prefers `BasisSource` over `Source`, and `basisSource` rejects non-object or out-of-range payloads.
   - `Document.DecodeImage` detects `image/ktx2` MIME or KTX2 magic bytes and returns an error explicitly naming `KHR_texture_basisu` and `ImageKTX2`, keeping PNG/JPEG decoding unchanged.
   - `Document.ImageKTX2` accepts any image whose MIME is empty or `image/ktx2` (including `bufferView`, `data:image/ktx2;base64,...`, and external URIs) and requires the 12-byte KTX2 identifier, refusing PNG/JPEG bytes. `LoadFS` enforces `fs.ValidPath` (rejecting backslashes, URI schemes, and traversal) and caps external reads and data URIs at `maxLoadDecodedBytes` (128 MiB).

2. **`pkg/render3d` (slot-driven sRGB vs linear color-space contract)**:
   - `KTX2Upload.ColorSpace` (`KTX2ColorSpaceAuto` zero default, `KTX2ColorSpaceSRGB`, `KTX2ColorSpaceLinear`) lets callers enforce GPU sRGB vs linear format selection in both `LoadKTX2` and `StartLoadKTX2` without breaking callers that rely on the KTX2 header/DFD (`KTX2ColorSpaceAuto`).
   - `UploadGLTFMaterials`, `UploadGLTFExtendedMaterials`, and `UploadGLTFUnlitMaterial` resolve `Texture.ImageIndex()` and route KTX2 images through `LoadKTX2` with `KTX2ColorSpaceSRGB` for color slots (`baseColorTexture`, `emissiveTexture`) and `KTX2ColorSpaceLinear` for data slots (`normalTexture`, `metallicRoughnessTexture`, `occlusionTexture`, clearcoat, transmission).

3. **`pkg/scenemodel` (dual Image/KTX2 `Texture`, magic-byte `Assets`, and `Renderer` accounting)**:
   - `scenemodel.Texture` adds `KTX2 *KTX2Data` (wrapping `Bytes []byte` behind a pointer so `Texture` remains comparable and `apidiffcheck` reports zero breaking changes) alongside `Image image.Image`. `Texture` pointers remain shared across material slots of the same `(doc, image, sampler)` in `Build`; sRGB vs linear format selection happens at GPU upload time per slot.
   - `scenemodel.Assets` implements `KTX2Resolver` (`KTX2(path) ([]byte, error)` with concurrency-safe caching and header/KVD validation) and detects KTX2 by magic bytes in its internal `textureDataResolver` fast path so material files naming `.ktx2` (or extensionless KTX2 files) load without CPU pixel decoding while honoring `game.filter`. `Assets.Image` refuses KTX2 files with a clear error so `ImageResolver` keeps its exact signature. `pkg/editor/scene3d.go` forwards `KTX2Resolver` and `pkg/editor/asset_import_model.go` reads `KHR_texture_basisu` so the editor 3D viewport and model preview draw KTX2 textures identically.
   - `scenemodel.Renderer` routes `t.KTX2 != nil && len(t.KTX2.Bytes) > 0` through `render3d.LoadKTX2` with `KTX2ColorSpaceSRGB`, shares uploaded `*render3d.GPUTexture` and resolved `SamplerOptions` per `*Texture`, releases all textures in `Close()` / `core.Scope`, and populates `RenderStats.TextureBytes` with resident GPU texture memory (`GPUTexture.ByteSize`, cubemaps, and shadow depth maps).

4. **`game assets` model packing (`textureFormat: uastc`) and cross-arch determinism**:
   - `project.ModelTarget` and `importsettings.Model` add optional `textureFormat` (`project.ModelTextureFormats = ["uastc"]`, synced to `website/public/schemas/game.v1.json` and `import.v1.json`).
   - When set, `assetbuild` converts each PNG/JPEG image (external URI, data URI, or embedded GLB bufferView) to ZLIB-supercompressed UASTC KTX2 with automatic sRGB/linear classification from glTF material slot usage, applies external image sidecars (`filter`, `mipmaps`, `srgb`, refusing non-Basis-Universal `format` values), rewrites textures to `extensions.KHR_texture_basisu`, adds `KHR_texture_basisu` to `extensionsUsed` and `extensionsRequired`, and verifies the resulting GLB with `gltf.Load`.
   - `pkg/ktx2` UASTC fitting and box mipmap filtering wrap multiply-add products in explicit `float64(...)` conversions to prevent arm64 FMA rounding drift from breaking cross-architecture byte-identical GLB generation (`examples/lantern3d`).

5. **Tooling and example**:
   - `pkg/tooling/assetcheck` validates `.ktx2` headers and `game.filter` KVD in `checker.image` and checks all material texture map fields (`normalMap`, `ormMap`, `metallicMap`, `roughnessMap`, `emissiveMap`), with `pkg/tooling/refs` indexing those map paths as `FieldTexture`.
   - `examples/lantern3d` generates and ships its `lantern_shrine.glb` diorama with embedded UASTC KTX2 textures (`KHR_texture_basisu`).

## Alternatives considered

### Changing `ImageResolver.Image` / `Assets.Image` to return a wrapper type
Replacing `(image.Image, error)` on `ImageResolver` with a new union type would avoid a second interface, but would break existing callers and `apidiffcheck`. Adding `KTX2Resolver` alongside `ImageResolver` (matching `HDRResolver`, `GridMapResolver`, and `LightProbeGridResolver`) plus an internal magic-byte fast path on `*Assets` preserves full backwards compatibility.

### Allowing arbitrary block formats (`bc7`, `astc4x4`, `etc2`) or ETC1S in `ModelTarget.TextureFormat`
Allowing platform-specific block formats in `KHR_texture_basisu` violates the Khronos `KHR_texture_basisu` specification, which requires Basis Universal (UASTC or BasisLZ/ETC1S). `pkg/ktx2` currently encodes UASTC in pure Go and refuses `FormatETC1S` encoding, so `ModelTextureFormats` starts with `["uastc"]` and can add `"etc1s"` without breaking changes once a pure-Go ETC1S encoder lands.

### Splitting `scenemodel.Texture` by color space during `Build`
Creating separate `*scenemodel.Texture` instances for sRGB vs linear slots would duplicate CPU-held KTX2 bytes and break `TestBuildKeepsGLTFMaterialMaps`, which verifies shared `*Texture` identity when multiple slots reference one glTF image and sampler. Passing `KTX2ColorSpace` at GPU upload time keeps CPU data shared and enforces exact sRGB/linear GPU views per slot.

## Consequences

- **Benefits**: 3D scenes using material `.ktx2` textures or glTF `KHR_texture_basisu` models skip Go PNG/JPEG decoding and upload block-compressed GPU textures directly (~4x less GPU memory on BC/ASTC/ETC2 devices, reflected in `RenderStats.TextureBytes`). `game assets` can produce portable KTX2 GLBs from standard Blender PNG/JPEG exports without external tools, `game check` catches corrupt `.ktx2` assets before runtime, and `examples/caverun` remains unaffected (zero imports of `pkg/scenemodel`, `pkg/render3d`, or `pkg/ktx2`, zero new `init()` hooks).
- **Costs**: `ModelTarget.TextureFormat` currently supports `"uastc"` only until pure-Go ETC1S encoding is added to `pkg/ktx2`. `scenemodel.Renderer` continues to sample `BaseColorTexture` only in its built-in shader (carrying the other KTX2/PNG maps on `scenemodel.Material` for custom renderers and `render3d.UploadGLTFMaterials`).

## Verification

- `pkg/gltf/extensions_test.go`: `KHR_texture_basisu` required/optional, embedded GLB bufferView, data URI, `LoadFS` external URI + traversal/scheme rejection, `DecodeImage` KTX2 error, and malformed extension payloads.
- `pkg/render3d/ktx2_test.go`: `KTX2ColorSpace` overrides in `LoadKTX2` / `StartLoadKTX2`, and `UploadGLTFMaterials` / `UploadGLTFUnlitMaterial` with `KHR_texture_basisu` verifying sRGB vs linear GPU texture formats.
- `pkg/scenemodel/ktx2_test.go`: `.ktx2` and magic-byte material textures (`game.filter` honored, concurrent `Assets.KTX2` caching, corrupt/truncated KTX2 errors), required and optional `KHR_texture_basisu` glTF models, golden `nsgotest` renders in both full and `nsgotest.NoGPUCompute` profiles (`testdata/golden/ktx2_scene.png`), and compressed `RenderStats.TextureBytes` verification on a BC-capable software GPU.
- `pkg/tooling/assetbuild/model_ktx2_test.go`: `ModelTarget.TextureFormat: "uastc"` with sRGB/linear slot classification, external image sidecar overrides and cache invalidation, unsupported sidecar format rejection, and end-to-end `scenemodel.Build` + `Renderer` verification.
- `pkg/tooling/assetcheck/model_test.go`: valid and corrupt `.ktx2` material textures and `KHR_texture_basisu` glTF models.
- `examples/lantern3d`: regenerated deterministic KTX2 GLB verified by `TestCommittedGLBMatchesGenerator`, `TestGLBAssetLoadsWithTexturesAndHierarchy`, and `TestSceneDrawsOnFullAndWebGL2Profiles`.
