# Agent Note: 3D frame debugger, GPU debug groups, and live GPU resource accounting (#1637)

Status: implemented

## Problem

`render3d.RenderStats` and the GPU pass profiler (#1439) only report aggregate frame totals and per-pass durations. When an object disappears, renders twice, or texture memory spikes, developers and agents had no pass-by-pass / draw-by-draw tree, no per-pass render target preview, no "draw up to here" scrubber, no labeled GPU debug groups in Xcode/RenderDoc, and no live list of GPU textures and buffers backing `RenderStats.TextureBytes` and `RenderStats.BufferBytes`.

## Decision

1. **GPU debug groups (`pkg/render3d/debug_groups.go`, `pkg/scenemodel/renderer.go`)**:
   - Label every `render3d` pass and draw group (`render3d.viewport`, `render3d.scene`, `render3d.shadows`, `render3d.shadow.*`, `render3d.sky`, `render3d.opaque`, `render3d.transparent`, `render3d.post`, `render3d.post.*`) via NSGo `gpu`'s `PushDebugGroup`/`PopDebugGroup` (strictly paired in the same function scope) and `InsertDebugMarker` on caller-ended shadow passes. Forward debug groups through `timedPassRecorder` and `timedShadowTarget`. NSGo compiles debug groups to zero-cost no-ops in release builds.

2. **Live GPU resource registry and `RenderStats` parity (`pkg/render3d/resources.go`, `pkg/render3d/queue.go`)**:
   - Maintain a lock-safe package registry (`liveGPUResources`, zero `init()` hooks) plus atomic `textureBytes`/`bufferBytes` totals updated whenever tracked `render3d` textures, render targets, and buffers are created, resized, or closed.
   - Attach `cx.Cleanup(...)` when a non-nil `*core.Scope` owns the resource so scope disposal never leaks entries even if `.Close()` is not called explicitly; `.Close()` untracks idempotently.
   - `render3d.Resources()` returns a deterministic slice of `GPUResource{Label, Kind, Bytes, Format, Owner}` sorted by `Bytes` descending (then `Kind`, `Owner`, `Label`, `Format` ascending).
   - `Queue.BuildWithOcclusion` reads `ResourceTotals()` (O(1), 0 allocs) whenever `Queue.TextureBytes == 0 && Queue.BufferBytes == 0`, guaranteeing `RenderStats.TextureBytes` and `RenderStats.BufferBytes` exactly equal the sums of `Resources()`.

3. **`render3d.FrameCapture` and JSON contract (`pkg/render3d/frame_capture*.go`, `pkg/scenemodel/renderer.go`)**:
   - Versioned JSON schema (`version: 1`) for `CapturedFrame`:
     - Top-level fields: `version`, `frame`, `width`, `height`, `max_draws`, `total_passes`, `total_draws`, `executed_draws`, `total_triangles`, `texture_bytes`, `buffer_bytes`, `passes`, `resources`.
     - Per-pass (`CapturedPass`): `index`, `label`, `kind`, `duration_ms`, `target` (`label`, `width`, `height`, `color_format`, `depth_format`, `sample_count`, `load_color`, `load_depth`, `thumbnail_width`, `thumbnail_height`, `png`), `draws`, `total_triangles`, `total_draws`.
     - Per-draw (`CapturedDraw`): 1-based `index`, `object_id`, `object_name`, `mesh`, `material`, `shader`, `keywords`, `pipeline_key`, `blend_state`, `depth_state`, `instance_count`, `triangles`, `vertices`, `skipped`.
   - Armed one-shot via `Arm(FrameCaptureOptions)`; unarmed checks use a single `atomic.Bool` (0 allocs).
   - "Draw up to here" scrubbing: when `MaxDraws > 0`, `RecordDraw` marks draws past `MaxDraws` with `skipped: true` and returns `false` so renderers skip issuing those GPU draw calls while preserving the full frame tree.
   - Target readback: after submission, `FinishFrame(dev)` / `CapturePassTarget(dev, ...)` invokes `dev.ReadTexture` (or `dev.ReadSurface` for swapchain passes), converts RGBA8 / RGBA16Float (Reinhard + sRGB) / Depth32Float (grayscale) into aspect-preserving bounded thumbnails (default `256x144`, hard cap `512x512`), and PNG-encodes them. `scenemodel.Renderer.CaptureFrame` submits one encoder per pass so shared color targets capture exact intermediate images after each pass.
   - Release builds (`//go:build release` in `frame_capture_release.go`): all `FrameCapture` methods compile to zero-cost no-ops (`FrameCaptureEnabled() == false`) without linking `image/png` readback logic.

4. **Editor Profiler Frame Debug tab and `game_frame_capture` MCP tool (`pkg/editor`, `pkg/editor/editormcp`)**:
   - Append `MetricFrameDebug` (`ProfilerMetricFrameDebug`) after `MetricGPU` so existing enum values remain unchanged (`apidiffcheck` safe).
   - Render a 3-column Spec-themed **Frame Debug** tab (pass & draw tree, pass target preview + draw-up-to-here scrubber + draw state bar, and GPU resources sorted by size) using `theme.Palette` tokens only and canonical EN/ZH locales.
   - Register `game_frame_capture` (`ActionRead`) in `pkg/editor/editormcp` accepting `max_draws`, `pass`, and `include_images` (default `true`), returning the `CapturedFrame` JSON text, structured result, and pass target PNG `ImageContent` entries (`Result.PNG` + `Result.Images`).

## Alternatives considered

- **Using `Encoder.CopyTextureToTexture` between passes inside one encoder**: NSGo's `CommandBuffer` stores `copies` and `passes` in separate slices rather than interleaving copies between passes, so copies cannot snapshot a shared render target mid-encoder. Rejected in favor of `FinishFrame` reading distinct pass targets plus `scenemodel.Renderer.CaptureFrame` submitting one encoder per pass with `CapturePassTarget` for exact per-pass intermediate thumbnails.
- **Adding `FrameCapture` to `pkg/mcp` directly**: `pkg/mcp` intentionally avoids importing `pkg/render3d` to preserve 2D binary size (see [GPU pass timing from NSGo timestamp queries (#1439)](2026-12-02-gpu-pass-profiler.md)). Exposing `game_frame_capture` on `pkg/editor/editormcp` backed by `Editor.CaptureProfilerFrame` keeps `pkg/mcp` 2D-clean while allowing both the editor's open 3D scene and custom `Editor.OnCaptureProfilerFrame` hooks to supply captures.
- **Re-using `MetricFrame` for the Frame Debugger tab**: `MetricFrame` already displays the Frame Time chart (`profiler-tab-frame`). Appending `MetricFrameDebug` (`profiler-tab-frame-debug`) preserves backwards compatibility for existing tests and API consumers.

## Consequences

- **Benefits**: Developers and MCP agents can inspect exact pass/draw ordering, shader/pipeline/blend/depth state, per-pass target previews, incremental draw-up-to-here build-up, and live GPU resource memory matching `RenderStats`, with zero steady-state overhead when unarmed and zero-cost no-ops under `-tags release`.
- **Costs**: Creating or closing tracked `render3d` resources acquires a short registry mutex once per allocation/destruction (never on per-frame hot paths); `CaptureFrame` runs one encoder submission per pass only when explicitly requested by the debugger or `game_frame_capture`.
