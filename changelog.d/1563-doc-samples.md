### Added

- `repocheck`: type-check fenced Go samples across `docs/en` against the current module and NSGo APIs with `go/types`, enforce non-rotting `<!-- go: excerpt -->` opt-out markers, and verify `docs/zh` Go block parity against `docs/en` (#1563).

### Fixed

- `docs`: fix stale and shadowing Go samples in `small-downloads.md`, `netplay.md`, `tween.md`, `pathfind.md`, `render3d.md`, `editor.md`, `navbake3d.md`, `dialogue.md`, `expr.md`, `modding.md`, and `zh/testing.md` caught by the new documentation type-checker (#1563).
