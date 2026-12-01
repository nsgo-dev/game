### Added

- `pkg/tooling/gamedebug`: `Overlay` now owns a default `Monitors` registry (`Overlay.Monitors()`), built-in zero-allocation monitor helpers (`MonitorEntities`, `MonitorParticles`, `MonitorPhysics`, `MonitorRigidPhysics`, `MonitorPhysics3D`, `MonitorNet`, `MonitorNetBandwidth`, `MonitorRollback`) register stable `MonitorName*` series with release-tag stubs, and `Profiler.RecordCounter` / `WriteChromeTrace` export monitor series as Chrome/Perfetto counter (`"ph": "C"`) events (#1433).
- `pkg/mcp`: added `Config.Monitors`, latest `monitors` values and `sources.monitors` on `game_perf_readout`, `reset_monitors` on `game_perf_reset`, and the new `game_perf_monitor` tool for reading a single monitor's chronological history and summary stats (#1433).
- `pkg/editor`: added the **Monitors** tab (`ProfilerMetricMonitors`) to the Profiler panel with prefix-grouped searchable monitor selection, multi-series unit-aware charting, and Chrome trace counter event export (#1433).
