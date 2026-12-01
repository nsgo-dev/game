### Added

- `pkg/tooling/gamedebug`: add `Summarize` (backed by `github.com/google/pprof/profile`) for flat and cumulative function-level CPU/heap summaries with `file:line`, run `runtime.GC()` before `WriteHeapProfile`, report `ErrCPUProfileUnsupported` on WebAssembly, and compile all runtime profiling helpers to zero-cost no-ops under `-tags release` (#1434).
- `pkg/mcp`: add `Config.ProfileDir` and the `game_profile_cpu` (async `Start` tool, capped at 60 s, refuses concurrent profiles) and `game_profile_heap` tools writing raw `.pprof` files through `os.Root` and returning JSON function summaries (#1434).
- `pkg/editor`: add **Record CPU (5 s)**, **Heap snapshot**, the **Profiles** tab with a sortable function table, external-editor navigation via `Editor.OpenCodeReviewInExternalEditor`, and desktop **Open in pprof** (`go tool pprof -http`) to the Profiler panel (#1434).
