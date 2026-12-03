### Fixed

- `game check`: a CSG primitive outside a combiner is no longer reported as an error, matching `sceneformat.Validate`, which accepts it, and `scenemodel.Build`, which evaluates it on its own with its `op` ignored; `docs/*/world3d.md` and `CSGDoc` document the rule (#3087).
