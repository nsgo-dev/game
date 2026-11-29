### Fixed

- `gltf`: a texture whose `KHR_texture_basisu` extension has a negative, missing or non-integer `source` no longer loads as a texture without a Basis Universal image; `Load` refuses it, as it already refused an out-of-range one (#1484).
