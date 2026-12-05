### Added

- `cutscene`: parse and validate 3D `simulation` track clips for deterministic rigid-body timelines; `game check` reports simulation tracks on 2D or pre-version-4 scenes and warns when the scene has no `body3d` object. `TimelinePlayer` does not play them yet and refuses them with an error naming the track (#3264).
