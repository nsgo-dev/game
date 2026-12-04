### Fixed

- `game/sceneformat`: `Validate`, `Parse` and `game check` refuse a CSG polygon whose outline is self-intersecting, has zero area or, in spin mode, has a point left of the Y axis, with a `*FieldError` at `csg.points` or the point at fault, instead of leaving it to fail when the scene loads; `game/world3d/csg` adds `ValidatePolygon` and `PolygonPointError` for the same rules (#3090).
- `game/scenemodel`: a CSG error found while `Build` or `BakeCSG` evaluates a subtree is a `*sceneformat.FieldError` at the failing object's `csg` field (or its `op`, `path` or `mesh`), so tools can map it to a line; the messages are unchanged (#3090).
