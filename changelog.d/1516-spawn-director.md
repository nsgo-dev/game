### Added

- `game/pkg/spawn`: added wave `delay`, clear modes (`timed`, `allDead`, `called`) with `CallWave` and `DrainRewards`, `spawnAt` shapes (`ring`, `point`, `path`, `rectEdge`) with `RectEdgePosition`, keyframed endless `curves` with analytical 30/60 Hz-deterministic rate integration, mix interpolation, live-cap ramps (`Keyframe.MaxLive`) and per-kind `budgets`, `LoadFS`, JSON Schema `https://nsgo.games/schemas/spawn.v1.json`, and `game check` validation for `*.spawn.yaml` files (#1516).
