### Added

- `pkg/online/gameserver/loadtest`: added a headless network load-test bot runner (`Client`, `Config`, `Load`, `Run`, `RunWith`, `Main`, `Report`) that opens concurrent WebSocket or Noise NK UDP sessions with real handshake tokens, records handshake and RTT percentiles, per-channel packet/byte counters, rejection reasons, disconnects, and periodic `/metrics` scrapes into a deterministic YAML report (#1330).
- `game loadtest`: added `game loadtest check` and `game loadtest run` subcommands to validate `loadtest.yaml` and build/run a project's `cmd/loadtest` binary (#1330).
- `examples/netarena`: added `cmd/loadtest`, `-metrics` and `-token-prefix` flags on `cmd/server`, `loadtest.yaml` / `loadtest-udp.yaml`, and recorded 16-client WebSocket and UDP reports under `examples/netarena/reports/`, verified by CI (#1330).
