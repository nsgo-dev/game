### Added

- `scenemodel`: `Environment.Bloom` and `HasBloom` resolve a scene's `environment.glow` onto `render3d.DefaultBloomConfig`, so an omitted glow field keeps its default and an explicit `0` is kept; `scenemodel.Renderer` does not draw it yet (#3237).
- `quality`: `Preset.Bloom` (`bloom` in the quality file) and `AllowBloom`; `Environment.ForQuality` turns bloom off when the preset does not allow it, which is the default on Low (#3237).

### Changed

- `sceneformat`: the `GlowDoc` fields are now pointers (`*float32`, `*int`, `*bool`), so an omitted field and an explicit zero are told apart (#3237).
