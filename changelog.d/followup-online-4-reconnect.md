### Fixed

- `game/online/netplay`: `ReconnectSupervisor.Run` now starts every run with a full `MaxAttempts` budget instead of returning at once after an earlier run used it up, returns the last `connect` error instead of `context.DeadlineExceeded` when every attempt fails, and stops without dialing when the context has already ended (#2347).
