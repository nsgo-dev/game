### Fixed

- `game/pkg/tooling/gamedebug`: setting `MemoryTracker.OnBudget` builds under `-tags release`, where the callback is never called (#2346).
- `game/pkg/tooling/refs`: `MergeIndex` reports a UID that both branches moved to different paths as a conflict and keeps ours' path, instead of failing the merge (#2367).
