### Added

- `game/scenemodel`: `BuildOptions.PickColliders` and `Built.AttachMeshColliders` give built drawing nodes triangle `scene3d.MeshCollider`s, so `Scene.Raycast`, `Pick` and `game3d_raycast` hit the drawn meshes instead of their bounding boxes; the default is unchanged, and the docs now say built nodes pick against `LocalBounds` without it (#3093).
