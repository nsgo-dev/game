### Fixed

- `game/editor`: a release build writes `build/last-release.yaml` before it stops reporting as running, so `Editor.WaitReleaseBuild` no longer returns a finished build whose baseline is still missing.
