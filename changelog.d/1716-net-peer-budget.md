### Added

- `online/netplay`: `ServerWorld.SetPeerBudget(bytesPerSecond, ticksPerSecond)` caps the replication bytes each peer receives on average with a per-peer token bucket, holding back whole snapshots the bucket cannot cover and counting them in `ReplicationStats.SnapshotsDeferred` and `BytesDeferred` (#1716).
