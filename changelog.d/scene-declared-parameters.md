### Added

- `sceneformat`: `Resolve` applies declared reusable-scene parameters from `ObjectDoc.Parameters` and inheriting `SceneDoc.ParameterValues` before raw overrides, validates unknown names, wrong types, asset kinds and missing bindings with file/line errors (`LocateError`), and supports deep `Clone`, 3-way `Merge` and whole-float round-trips (#1936).
- `editor`: inspector fields on local objects can be promoted to scene parameters in one undo step (`PromoteFieldToParameter`), bound fields show a parameter chip and edit the parameter's default (`SetSceneParameterDefault`), scene instances list declared parameters above raw overrides (`SetInstanceParameter`), and `SetObjectID` updates parameter bindings (#1936).
- `editor/editormcp`: `scene_read` reports inheriting `parameterValues`, `instanceParameters`, and per-instance `parameters` / `declaredParameters`; `scene_edit` adds `set_parameter` and `promote_parameter` ops (#1936).
- `tooling/refs` & `tooling/assetcheck`: parameter asset paths and inner-object bindings are tracked on asset moves (`PlanMove`), object renames (`PlanRenameSceneObject`), and project checks (#1936).
