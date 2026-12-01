### Added

- `game/pkg/world3d/csg`: pure-Go `float64` BSP constructive solid geometry (`OpUnion`, `OpIntersection`, `OpSubtract`) with T-junction healing, parametric shapes (`Box`, `Sphere`, `Cylinder`, `Cone`, `CylinderCone`, `Capsule`, `Torus`, `FromMesh`), `Polygon` extrusion (`PolygonDepth`, `PolygonSpin`, `PolygonPath` along `math3d.Curve3D`), per-face material IDs, `physics3d.TriMeshCollider` baking, and deterministic `.glb` export (`EncodeGLB`) (#1394).
- `game/pkg/scenemodel`: evaluate CSG subtrees in `Build` with SHA-256 subtree-hash caching, per-shape materials, `Built.CSGColliders` / `Built.AddCSGCollidersToWorld`, and `BakeCSG` (#1394).
- `game/cmd/game`: add `game bake csg <scene.yaml> <object>` to bake a CSG subtree to `.glb` (preserving materials and `extras.collider` metadata) and replace it with a `model:` object (#1394).

### Changed

- `game/pkg/sceneformat`: extend `CSGDoc` with `torus`, `polygon` (depth/spin/path, adding slice field `Points [][2]float32` so `CSGDoc` is no longer comparable), and `mesh` shapes plus `collisionLayer` and `collisionMask`; report `csg.mesh` in `Dependencies`; `game check` reports CSG shapes placed outside a combiner with file and line and validates `csg.mesh` and `csg.path` references (#1394).
