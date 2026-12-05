### Added

- `game/cutscene`: `TimelinePlayer` evaluates 3D `copy` tracks: each clip copies its source's world location, rotation or scale on the listed axes onto the track's object, with `mix`, `offset`, `influence` and `easeIn`/`easeOut`, in one file-ordered pass with `aim` tracks before `ik` and camera tracks; `NewTimelinePlayer` and `game check` now accept copy tracks and refuse a 2D or pre-v4 scene, a missing object or source, and a source that is the object or below it (#3247).
