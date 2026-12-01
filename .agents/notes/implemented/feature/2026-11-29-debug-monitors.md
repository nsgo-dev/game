# Agent Note: Named debug monitors

Status: implemented

## Problem

The profiler exposed timing scopes and fixed frame/GC/memory readouts, but no
bounded series for subsystem or game-defined counters such as live entities,
particles, physics bodies, or network bandwidth. Developers had to add
temporary logging to identify leaks and long-running growth, and neither MCP
agents nor the editor's Profiler panel could inspect or export those series.

## Decision

`gamedebug.Monitors` owns a fixed-size ring per named scalar callback. Every
`gamedebug.Overlay` owns a `Monitors` registry (either supplied through
`Options.Monitors` or allocated with `FrameHistory` in `New`), sampled once per
`RecordFrame` with zero steady-state allocations (`AssertZeroAllocs`). `Series`
returns chronological snapshots in registration order, `Get` fetches one series
without copying the rest, and `Reset` clears samples without removing
registrations. Built-in registration helpers (`MonitorEntities`,
`MonitorParticles`, `MonitorPhysics`, `MonitorRigidPhysics`, `MonitorPhysics3D`,
`MonitorNet`, `MonitorNetBandwidth`, and `MonitorRollback`) register stable
`MonitorName*` constants grouped by prefix (`entities/`, `particles/`,
`physics/`, `physics3d/`, `net/`), and all APIs compile to zero-cost no-op stubs
under `-tags release`.

### Trace, MCP, and Editor integration

- **Chrome/Perfetto counter events**: `gamedebug.Profiler.RecordCounter` records
  named counter samples while recording is active and `WriteChromeTrace` emits
  them as Chrome Trace Event Format `"ph": "C"` counter events keyed by unit (or
  `"value"` when unit is empty). `Overlay.RecordFrame` forwards sampled monitor
  values to an attached recording `Profiler` without allocating closures.
- **MCP surface (`pkg/mcp`)**: `Config.Monitors` (falling back to
  `Overlay.Monitors()`) populates `PerfReadoutResult.Monitors` and
  `PerfSources.Monitors` on `game_perf_readout`, resets samples in
  `game_perf_reset`, and adds `game_perf_monitor` (`name`, optional `limit`) to
  return one series' chronological samples and `min`/`max`/`avg`/`latest` stats.
  `Sources.Monitors` is true only when `Config.Monitors` is set explicitly or at
  least one monitor is registered on the overlay, so games that do not use
  monitors keep existing readout shapes unchanged.
- **Editor Profiler panel (`pkg/editor`)**: adds `ProfilerMetricMonitors`
  (`Monitors` tab). Polling fetches `game_perf_monitor` for each series listed
  in `game_perf_readout` and merges deltas into bounded per-monitor histories.
  The right pane presents a searchable list grouped by prefix (`entities/`,
  `physics/`, `net/`, `game/`, or Other) with checkboxes to toggle series on the
  shared chart. When all ticked series share a unit, the chart uses a shared
  unit-labeled Y axis; when units differ, each series is normalized to its own
  peak so disparate magnitudes remain legible together. `ExportProfilerTrace`
  aligns recorded monitor samples to frame timestamps and emits them through
  `Profiler.RecordCounter`.

## Alternatives considered

- **Adding one hard-coded counter field per subsystem on `PerfReadoutResult`**:
  Rejected because games also need custom counters (`game/*`) and every new
  subsystem would expand the readout schema.
- **Recording unbounded monitor history**:
  Rejected because a debug overlay and live profiler must stay bounded during
  long playtests.
- **Storing monitor samples only from poll-time snapshots in the editor**:
  Could avoid calling `game_perf_monitor` on poll, but would sample at the
  editor's 250 ms poll cadence instead of per-frame and miss short spikes.
  Fetching per-series ring deltas via `game_perf_monitor` preserves per-frame
  resolution and exercises the same MCP contract agents use.
- **Plotting mixed-unit series on a single unnormalized Y axis**:
  Simpler to draw, but a `bytes/s` counter in the thousands flattens an entity
  count of 12 to the baseline. Sharing a Y axis only when units match and
  normalizing mixed units keeps multi-series comparisons readable.

## Consequences

- Named subsystem and game-defined counters now have a deterministic,
  zero-allocation, bounded history that flows end-to-end from `gamedebug` to
  MCP (`game_perf_readout`, `game_perf_monitor`), the editor's Profiler panel,
  and Chrome/Perfetto trace counter events, while compiling out completely under
  `-tags release`.
- Monitor callbacks execute synchronously on the frame recording path, so they
  must remain cheap, allocation-free, and side-effect free.
- `gamedebug` now imports `pkg/entities`, `pkg/particles`, `pkg/physics`, and
  `pkg/physics3d` for built-in helpers; release stubs have empty bodies so
  unused subsystems are still dead-code-eliminated by the Go linker.
