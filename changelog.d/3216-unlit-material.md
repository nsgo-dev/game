### Added

- `pkg/scenemodel`: parts whose material file sets `unlit: true` or `shading: unlit`, or whose glTF material uses `KHR_materials_unlit`, draw at their textured base color plus emissive without lights, shadows or image-based lighting, still fogged and tone mapped, next to lit parts in the same frame (#3216).
