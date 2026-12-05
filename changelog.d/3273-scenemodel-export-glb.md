### Added

- `scenemodel`: `ExportGLB` writes a built (or cutscene-posed) scene to a deterministic binary glTF 2.0 file with its node hierarchy and local transforms, one mesh per distinct part set with shared accessors per `MeshID`, PBR materials with embedded PNG base color textures, and an `ExportReport` listing the maps, LOD levels, lightmaps and terrains it leaves out (#3273).
