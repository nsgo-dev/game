### Added

- `gameserver` reads and writes a versioned `server.yaml` for a dedicated server's listeners, TLS, admission, per-peer limits, rooms, match rate and health endpoint, through `DefaultConfig`, `ParseConfig`, `Config.Marshal` and `Config.Validate`; `examples/dedicatedserver` gains `init` and `serve` and runs the configured listeners (#1319).
