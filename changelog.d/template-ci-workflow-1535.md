### Added

- `template`, `cmd/game`: ship a GitHub Actions workflow (`.github/workflows/ci.yml`) in every project template and `game new` (opt out with `-ci=none`) that runs `go tool nsgo test ./...` across Linux, macOS and Windows, checks `game project check`, `game check`, `game index -check`, `game assets -check` and `game replay ./...`, and publishes `dist/` via `game release` on `v*` tags with configurable `RUNNER_LINUX`, `RUNNER_MACOS` and `RUNNER_WINDOWS` variables (#1535).
