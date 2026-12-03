### Added

- `game/sceneformat`, `game/scenemodel`: scene CSG `cylinder` and `cone` primitives take `topRadius`, building tapered cylinders, frustums and inverted cones with `csg.CylinderCone`; `radius` stays the bottom radius and leaving `topRadius` out keeps today's shapes (#3091).
