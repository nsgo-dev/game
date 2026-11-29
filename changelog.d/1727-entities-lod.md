### Added

- `game/pkg/entities`: simulation level-of-detail helpers: an `LOD` component, `LODBand` distance bands resolved by `ResolveLOD` with a hysteresis margin, and `NearestViewerDistance` over a list of `Viewer`s, all deterministic and allocation-free (#1727).
