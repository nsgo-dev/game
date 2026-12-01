# Agent Note: Sampled CPU and heap profiling across gamedebug, MCP, and the editor

Status: implemented

## Problem

Earlier work added thin `runtime/pprof` byte/writer helpers in `pkg/tooling/gamedebug` ([profiler profiles](../architecture/2026-11-29-profiler-profiles-1434.md) and [runtime sampling](2026-11-29-profiler-sampling-1434.md)), leaving function-level summarization, `-tags release` zero-cost stubbing, WebAssembly error reporting, MCP tools with `os.Root` path confinement, and the editor Profiler panel's sampling workflow unimplemented (#1434).

## Decision

Complete end-to-end sampled CPU and heap profiling across three layers:

1. **`pkg/tooling/gamedebug` (`profile*.go`, `profile_release.go`)**:
   - Guard CPU profiling with a process-local mutex and active flag so concurrent `StartCPUProfile` / `ProfileCPU` calls return `ErrCPUProfileActive`, and return `ErrCPUProfileUnsupported` on `js` and `wasip1` targets rather than failing silently.
   - Run `runtime.GC()` before `pprof.WriteHeapProfile(w)` so live `inuse_*` samples are current alongside `alloc_*` samples.
   - Add `Summarize(data []byte, top int) (ProfileSummary, error)` using `github.com/google/pprof/profile` (already in the module graph; promoted to a direct dependency) to aggregate flat (leaf frame) and deduplicated cumulative (stack) cost per function with `file:line` locations, preferring `inuse_space` with `alloc_space` fallback on heap profiles.
   - Reverse the earlier decision in [runtime sampling](2026-11-29-profiler-sampling-1434.md) regarding release builds: compile `ProfileCPU`, `ProfileHeap`, `StartCPUProfile`, `StopCPUProfile`, `WriteHeapProfile`, and `Summarize` to zero-cost no-ops under `-tags release` so release binaries never link `github.com/google/pprof/profile` or runtime profiling overhead.
2. **`pkg/mcp` (`profile.go`, `mcp.go`)**:
   - Add `Config.ProfileDir` as a sibling to `Config.ScreenshotDir` and register `game_profile_cpu` and `game_profile_heap`.
   - Implement `game_profile_cpu` using `automation.Tool.Start` (asynchronous deferred reply) rather than synchronous `Handler` so the game loop continues executing on the graph goroutine during the sampling window (default 5 s, capped at 60 s) instead of profiling a blocked sleep; update `Bridge.CallTool`, `editor.remote`, and `profiler.NewBridgeClient`/`scopeClient` (`automation.CallAsync`) to support `Start` tools seamlessly.
   - Confine all profile writes inside `Config.ProfileDir` via `os.OpenRoot`, validating relative slash-separated `.pprof`/`.prof`/`.pb.gz` paths and refusing explicit `path` arguments when `ProfileDir` is empty.
3. **`pkg/editor` (`internal/profiler/`, `profiler.go`, `play.go`)**:
   - Add **Record CPU (5 s)** and **Heap snapshot** actions and a **Profiles** tab (`ProfilerMetricProfiles`) with a sortable function table (`Function`, `Flat`, `Cum`).
   - Clicking a function row maps project-internal absolute paths back to project-relative paths and delegates to `Editor.OpenCodeReviewInExternalEditor` so project-root containment and external IDE hooks remain centralized.
   - **Open in pprof** launches `go tool pprof -http=localhost:0` on desktop builds (injectable via `Editor.OnOpenProfilerPprof` for tests) and reports a desktop-only error on mobile/WebAssembly.
   - Configure Play-in-editor's local `mcp.Bridge` with `ProfileDir` under `<project>/.nsgo/profiles` (or a temp fallback) so Play mode saves `.pprof` artifacts automatically.

## Alternatives considered

- **Hand-writing a pprof protobuf decoder instead of importing `github.com/google/pprof/profile`**: rejected because pprof's string table, gzip framing, location/line inlining, and sample-type defaults are subtle and `github.com/google/pprof` was already present as an indirect dependency in `go.mod`.
- **Implementing `game_profile_cpu` as a synchronous `automation.Tool.Handler` with `time.Sleep`**: rejected because `Handler` runs on the owning scope's graph goroutine, which would freeze the game loop during the entire 5 s profile and sample idle sleep instead of gameplay.
- **Keeping `gamedebug` profiling active in `-tags release`**: rejected because issue #1434 explicitly requires `-tags release` builds to compile the profiling API to no-ops and avoid linking `google/pprof/profile` into shipped binaries.

## Consequences

- Agents and developers can pinpoint hot functions and allocation sites with `file:line` without adding manual `Profiler.Begin` scopes or rebuilding.
- Release binaries (`-tags release`) pay zero binary-size or runtime cost for profiling; tests in `pkg/tooling/gamedebug/debug_release_test.go` verify `google/pprof/profile.ParseData` is not linked.
- Existing `pkg/tooling/gamedebug` callers that previously relied on `ProfileCPU`/`ProfileHeap` working under `-tags release` now receive empty no-op results in release builds (server-side production pprof remains available via `pkg/online/gameserver.Inspector.Pprof`).
- `pkg/mcp` and `pkg/editor` now support deferred `automation.Tool.Start` handlers consistently across `Bridge.CallTool`, remote MCP servers, and `scopeClient`.
