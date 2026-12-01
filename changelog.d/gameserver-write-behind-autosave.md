### Added

- `pkg/online/gameserver`: `Autosave`, `Store`, and `FileStore` provide write-behind persistence for persistent server worlds—coalescing dirty keys, snapshotting on the match goroutine between ticks, writing plain-text YAML/JSON atomically with `.bak` backups on a background goroutine, retrying failures with exponential backoff, and honoring context deadlines in `Flush`—while sharing core-free atomic file staging with `pkg/save` (#1332).
