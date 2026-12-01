### Added

- `game/pkg/entities`: added deterministic parallel query iteration (`ParEach1`–`ParEach4`), chunk-ordered parallel reductions (`ParReduce1`–`ParReduce4`), `ParOptions`, `DefaultParChunkSize`, and `ErrParallelMutation` with a bounded fixed worker pool on desktop/mobile, an allocation-free inline serial fallback on `js/wasm` and single-worker runs, zero steady-state allocations, and structural mutation refusal (panicking in development builds and refusing cleanly under `-tags release`) (#1638).
