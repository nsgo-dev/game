### Added

- `scenemodel`: a material file's `uv.scale` and `uv.offset` tile and shift its textures on primitives, CSG shapes and models it overrides, on both the regular and the lightmapped draw paths; `render3d.PBRDrawUniform` gains `UVTransform` and `render3d.PBRLightmap` gains `TextureUVTransform` (#3200).
