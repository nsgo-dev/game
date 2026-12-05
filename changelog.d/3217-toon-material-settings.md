### Added

- `pkg/scenemodel`: `Material.Shading` and `Material.Toon` carry a material file's `shading` and `toon.bands`/`toon.rim`, and `Build` rejects `toon.bands` that is not a whole number from 2 to 8 with a `*sceneformat.FieldError` ending at `material`, `toon`, `bands`; `Renderer` does not draw toon or unlit shading yet (#3217).
