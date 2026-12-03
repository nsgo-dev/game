### Fixed

- `editor`: picking another generated candidate for the same target removes the earlier pick's secondary files that the new `.source.yaml` no longer lists, in the same undoable step, and `SetGeneratorServerConfigs` refuses an invalid generator list without changing the in-memory settings (#1748).
- `game release`: write `GENERATED_CONTENT.md` into every preset's output directory, not only the first (#1748).
- `importsettings`: the published `source.v1.json` schema no longer restricts `kind` to the version 2 families (#1748).
