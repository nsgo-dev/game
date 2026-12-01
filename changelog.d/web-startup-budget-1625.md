### Added

- `game/pkg/assets`: record per-group load duration via `Group.LoadDuration()` and `GroupStats.LoadDuration`, and forward the first completed group's load duration to development startup timings (#1625).
- `game/pkg/tooling/gamedebug`: include browser navigation start (`performance.timeOrigin` / `GoInit`), `nsgo:*` browser performance marks, the first completed asset group load duration, and a one-time `game startup: ...` development log line in `StartupTimings()` and `game_perf_readout` (#1625).
- `ci`: enforce web time to first frame and time to first playable for Starburst under slow-4G throttling against `benchmarks/startup-budget.json` in `quality.yml`, with a Markdown step summary (`tools/startupcheck`) (#1625).
