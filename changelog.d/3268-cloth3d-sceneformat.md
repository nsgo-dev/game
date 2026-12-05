### Added

- `sceneformat`: built-in `cloth3d` scene component schema for an XPBD cloth grid in the object's local XZ plane, with `cols`/`rows` bounded to 1..128, corner and edge `pins`, named `layer`/`mask`, `substeps`, `iterations`, wind and a fixed `rate`; loading validates it, but `scenemodel` does not build or draw it yet (#3268).
- `sceneformat`: a `FieldStringList` field can set `Enum` to restrict every element (#3268).
