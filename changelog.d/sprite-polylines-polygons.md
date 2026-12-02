### Added

- `game/pkg/sprite`: added `Line` (textured and gradient-colored thick polylines with `WidthCurve`, `Gradient`, `LineTextureMode`, `LineJoint`, `LineCap`, and `Closed` loops) and `Polygon` (convex, concave, self-touching, and inverted polygons with `Color`, `VertexColors`, explicit or derived tiled UVs, and cached `DrawVertices` triangle meshes) (#1371).
- `game/pkg/sceneformat`, `game/pkg/editor`: added built-in `line2d` and `polygon2d` scene components (`version: 1`) with `FieldPointList` vertex handles, Z-ordered rendering in `BuiltScene.Draw`, `image` dependency extraction, and published JSON schemas (#1371).
- `game/pkg/gametest`: added `core.DrawVertices` triangle mesh rasterization to `RenderOps` for headless golden-image testing (#1371).
