### Added

- `game/online/netplay`: add per-peer interest management to `ServerWorld` via `SetInterest`, `SetInterestProvider`, `InterestProvider`, and the uniform spatial grid `GridInterest` (`Visible`, `Prepare`, `Query`). Filtered peers track per-tick sent entity IDs within the snapshot history window so entities leaving view despawn only on that peer and re-entering entities arrive with full state, without changing `ReplicationVersion` or wire bytes (#1325).
