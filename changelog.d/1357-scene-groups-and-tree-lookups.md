### Added

- `game/entities`: `Groups` component and zero-allocation indexed group queries on `World` (`InGroup`, `FirstInGroup`, `AddToGroup`, `RemoveFromGroup`) in deterministic spawn order, safe under destroy/remove during iteration, plus `Hierarchy2D` navigation (`MoveChild`, `Index`, `EachDescendant`, `IsAncestor`) (#1357).
- `game/sceneformat`: optional `groups` field on `ObjectDoc` and `ObjectOverride` (sorted and deduplicated by `Encode`, validated across overrides, instancing, inheritance, 3-way merge, and `game check`), `BuiltScene.InGroup` and relative-path `BuiltObject.Find`, plus `entities.Groups` attachment in `SpawnEntities` and `scene3d.Node` tag attachment in `BuildNodes3D` (#1357).
- `game/editor`: Inspector `GROUPS` section (`SetObjectGroups`, `AddObjectGroup`, `RemoveObjectGroup`) with inline validation, single-step undo/redo, and per-field override revert (#1357).
