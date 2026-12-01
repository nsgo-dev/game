# Agent Note: GPU pass timing from NSGo timestamp queries (#1439)

Status: implemented

## Problem

CPU frame timings (`frame_ms`, `update_ms`, `draw_ms`) only measure how long the Go CPU takes to update state and record draw calls, not how long the GPU spends executing shadow maps, skyboxes, opaque/transparent geometry, or post-processing. A mobile or 3D scene can show 4 ms of CPU `draw_ms` while missing 60 fps on the GPU, leaving developers blind to which side of the frame is the bottleneck.

This note extends and partly supersedes the earlier ledger placeholder in [Render pass timing ledger](2026-11-29-gpu-timer-1439.md) by wiring NSGo's actual `gpu.Device.CreateTimestampQuery` / `RenderPassDesc.TimestampQuery` API end to end through `pkg/render3d`, `pkg/scenemodel`, `pkg/tooling/gamedebug`, `pkg/mcp`, and `pkg/editor`.

## Decision

1. **Per-label, per-occurrence query pool in `render3d.GPUTimer`**:
   - `NewGPUTimer(cx, dev)` probes `dev.CreateTimestampQuery(cx, ...)` so `gpu.ErrUnsupported` (and `gpu.ErrDeviceLost`) passes directly through from NSGo when `dev.Capabilities().TimestampQueries` is false.
   - Each distinct pass label owns a reusable slice of `*gpu.TimestampQuery` handles (`slot.queries[occurrence]`), allocated lazily on warm-up and never again in steady state.
   - Because NSGo defaults `RenderPassDesc.TimingLabel` to `TimestampQuery.Label()` when `TimingLabel` is empty, passing `gpu.RenderPassDesc{TimestampQuery: timer.Pass("shadows")}` labels the pass automatically with a single call.
   - Repeated uses of the same label in one frame (such as directional + spot + 6 point-light shadow passes, or multi-stage bloom) use separate occurrence queries and sum their `LastDuration()` values under one `PassTime` entry, then call `q.Reset()` so query slices never grow unboundedly.
   - Harvesting reads `q.LastDuration()` (zero allocations) and reuses `GPUTimer.last []PassTime`, keeping `BeginFrame`, `Pass`, `Last`, and `TotalDuration` at 0 allocs/frame in steady state. Only when every pass in a frame finishes in 0 ns (for example on a coarse software timer) does `collect()` fall back to checking `len(q.Timings()) > 0` on the first query.

2. **Renderer and post-processing integration (`scenemodel`, `render3d.PostStack3D`)**:
   - `scenemodel.Renderer.SetGPUTimer(t)` wires `Prepare`/`PrepareScene` to advance `t.BeginFrame()` and populate `RenderStats.GPUMs` and `RenderStats.Passes`, wraps `RecordShadows` target with a zero-alloc `timedShadowTarget` labeled `"shadows"`, and provides `RecordScene` + `DrawOpaque`/`DrawTransparent` to time `"shadows"`, `"sky"`, `"opaque"`, and `"transparent"` passes while preserving color and depth across split passes (`gpu.LoadLoad` / `gpu.StoreStore`).
   - `render3d.PostStack3D.SetGPUTimer(t)` wraps `RenderPassRecorder` per active stage with a zero-alloc `timedPassRecorder` labeling `"post.ssao"`, `"post.dof"`, `"post.bloom"`, or `"post.blit"`.

3. **Zero-coupling telemetry and trace contract (`gamedebug`, `mcp`, `editor`)**:
   - `render3d.RenderStats` gains `GPUMs` and `Passes []PassTime`; `mcp.PerfRender3DStats` mirrors them as `gpu_ms` and `passes []PerfPassTime` without `pkg/mcp` importing `pkg/render3d` (preserving 2D binary size).
   - `gamedebug.FrameSample` adds value fields `GPU time.Duration` and `HasGPU bool` (keeping `[FrameHistory]FrameSample` zero-alloc and comparable), fed via `Overlay.NoteFrameGPU(d)`. `mcp.PerfFrameSample` exposes `gpu_ms,omitempty` as a value `float64` (keeping `slices.Equal` history deduplication in the editor profiler working by value!). `PerfSources.GPUTiming` (`sources.gpu_timing`) reports device support via `mcp.Config.GPUTimingSupported` or inferred from observed GPU timings.
   - `gamedebug.Profiler.RecordGPUPass(label, dur)` records pass spans with zero steady-state allocations and emits a dedicated `"GPU"` thread track (`thread_name` metadata + `"cat": "gpu"` `"X"` complete events) in `WriteChromeTrace`.
   - The editor Profiler adds `ProfilerMetricGPU` (appended after `MetricProfiles` so existing enum values remain unchanged), a stacked pass chart against the 8.3 ms / 16.7 ms lines with CPU overlay, a color-matched per-pass table, a CPU-vs-GPU bound pill + GPU curve on the 60 s frame strip (placed in the axis row so narrow viewports never clip `profiler-strip-open`), explicit `"GPU timing not supported on this device"` messaging when `sources.gpu_timing` is false, and GPU track export.

## Alternatives considered

- **Single shared `*gpu.TimestampQuery` across all passes**: Using one query for every pass requires calling `q.Timings()` (`slices.Clone`, allocating every frame) to separate pass labels, and fails to label passes when callers only set `RenderPassDesc.TimestampQuery` without also duplicating `TimingLabel`. Rejected in favor of a lazily-warmed per-label/per-occurrence query pool that reads `LastDuration()` with 0 allocations.
- **Pointer `*float64` for `PerfFrameSample.GPUMs`**: A pointer distinguishes explicit `0.0` from absent in JSON, but breaks value equality in `editor/internal/profiler.historyDelta`'s `slices.Equal(prev[...], cur[...])` ring-buffer overlap detector. Rejected in favor of `float64` with `omitempty` paired with `sources.gpu_timing` for capability reporting.
- **Putting the GPU bound pill in the Play-mode strip's top header row**: The top header row already occupies ~774 pt of the 796 pt strip width at `1440x900`, pushing the `Profiler` toggle button off-screen. Rejected in favor of placing the compact GPU bound pill in the strip's bottom axis row beside `−60 s`, `−30 s`, and `now`.
- **Keeping GPU timings outside `RenderStats` (original 2026-11-29 note)**: Issue #1439 specifies `RenderStats` gaining `GPUMs` and `Passes []PassTime` so `scenemodel.Renderer.PrepareScene`, `mcp.PerfRender3DStats`, and game HUDs consume one unified stats struct. Accepted the experimental comparability change and documented it in `changelog.d/`.

## Consequences

- **Benefits**: Developers get per-pass GPU timings (`shadows`, `sky`, `opaque`, `transparent`, `post.*`) alongside CPU timings in `RenderStats`, MCP `game_perf_readout`, the editor's 60 s strip, the Profiler GPU tab, and Chrome/Perfetto traces with zero per-frame allocations from `GPUTimer`. Unsupported devices show an honest notice instead of misleading zeros.
- **Costs**: Adding `Passes` slices to `render3d.RenderStats` and `mcp.PerfRender3DStats` makes both structs non-comparable with `==` and ends direct `mcp.PerfRender3DStats(stats)` struct conversion; both are experimental packages and the change is documented under `### Changed` in `changelog.d/gpu-pass-profiler.md`. Splitting `sky`/`opaque`/`transparent` into separate passes in `scenemodel.Renderer.RecordScene` adds two lightweight `LoadLoad` render pass transitions only when a `GPUTimer` is attached.
