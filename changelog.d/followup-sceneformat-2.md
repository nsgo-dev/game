### Fixed

- `sceneformat`: scene `sound` emitters, `soundZone` records and `lightmap` settings refuse a missing sound or bus, a non-finite or negative distance, cutoff, fade or texel scale, and a reverb send outside [0, 1], in objects and overrides (#1402, #1396).
- `sceneformat`: an override that replaces an inherited CSG combiner's `csg` no longer fails with "CSG combiners require at least one child", and a `terrain` override in a scene below version 4 is refused as on an object (#1394, #1501).
- `scenemodel`: a glTF material's metallic-roughness, normal, occlusion or emissive texture that fails to load names the material and slot; the never-set `Material.VertexColors` field is removed (#1382).
- `world3d`: hand-placed foliage `instances` with a non-finite position or yaw or a negative scale fail validation (#1640).
