### Fixed

- `pkg/scenemodel`: a material file's `alpha.mode` now reaches 3D surfaces. `opaque` draws solid even below opacity 1, `cutout` discards pixels below `alpha.cutoff` (0.5 when unset), and `blend` blends at opacity 1 so a texture's alpha shows; an omitted mode keeps inferring blending from opacity, and `hash` is not drawn yet and behaves like an omitted mode (#3215).
