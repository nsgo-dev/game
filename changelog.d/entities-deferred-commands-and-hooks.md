### Added

- `pkg/entities`: added zero-allocation deferred `Commands` (`World.Commands`, `Commands.Spawn` with reserved handles, `Commands.Destroy`, `Commands.Defer`, `SetLater`, `RemoveLater`, `World.ApplyCommands`), `Scheduler` `FlushAfter()` option with automatic end-of-step command flushing, and lifecycle hooks (`World.OnSpawn`, `World.OnDestroy`, `OnAdd`, `OnRemove`) with query-safe deferral and children-before-parents `RemoveCascade` ordering (#1359).
