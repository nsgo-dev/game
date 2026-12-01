### Added

- `game/pkg/render3d`: `GPUTimer` (`NewGPUTimer`, `Pass`, `BeginFrame`, `Last`, `TotalDuration`, `TotalMs`, `Supported`, `Reset`, `Close`) and `PassTime` for zero-allocation steady-state per-pass GPU timing via NSGo timestamp queries (`gpu.Device.CreateTimestampQuery`), plus `PostStack3D.SetGPUTimer` / `GPUTimer` to automatically label `post.ssao`, `post.dof`, `post.bloom`, and `post.blit` passes (#1439).
- `game/pkg/scenemodel`: `Renderer.SetGPUTimer` / `GPUTimer`, `DrawOpaque`, `DrawTransparent`, and `RecordScene` to automatically time `shadows`, `sky`, `opaque`, and `transparent` passes and populate `RenderStats.GPUMs` and `RenderStats.Passes` (#1439).
- `game/pkg/tooling/gamedebug`: `Overlay.NoteFrameGPU` and `FrameSample.GPU` / `HasGPU` for per-frame GPU duration history, plus `Profiler.RecordGPUPass` emitting a dedicated `"GPU"` track in `WriteChromeTrace` (#1439).
- `game/pkg/mcp`: `PerfPassTime`, `PerfSources.GPUTiming` (`sources.gpu_timing`), `Config.GPUTimingSupported`, `PerfFrameSample.GPUMs` (`gpu_ms`), and top-level `PerfReadoutResult.GPUMs` / `LatestGPUMs` in `game_perf_readout` (#1439).
- `game/pkg/editor`: Profiler **GPU** tab (`ProfilerMetricGPU`, `ProfilerGPUPass`) with stacked per-pass GPU chart against the 8.3 ms / 16.7 ms lines, color-matched per-pass table, CPU vs GPU overlay and bound badge on the 60 s frame strip, explicit `"GPU timing not supported on this device"` notice when unsupported, and `"GPU"` track in Chrome/Perfetto trace export (#1439).

### Changed

- `game/pkg/render3d`: replaced the placeholder CPU wall-clock `GPUTimer` ledger (`NewGPUTimer()`, `Begin`, `End`, `NextFrame`) with the NSGo timestamp-query `GPUTimer` API (`NewGPUTimer(cx, dev)`, `Pass`, `BeginFrame`, `Last`, `TotalDuration`, `TotalMs`, `Supported`, `Reset`, `Close`), and added `GPUMs float64` and `Passes []PassTime` to `RenderStats` (making `RenderStats` no longer comparable with `==`) (#1439).
- `game/pkg/mcp`: added `GPUMs float64` (`gpu_ms`) and `Passes []PerfPassTime` (`passes`) to `PerfRender3DStats`, matching `render3d.RenderStats` without importing `game/pkg/render3d` (making `PerfRender3DStats` no longer comparable with `==` or directly convertible via `mcp.PerfRender3DStats(stats)`) (#1439).
