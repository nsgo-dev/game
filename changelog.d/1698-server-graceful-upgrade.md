### Added

- `pkg/online/netplay`: `ServeWebSocketWith` with `WebSocketOptions` serves TLS and browser Origin checks on a caller-owned or inherited `net.Listener`, and `NewUDPServer` serves encrypted UDP sessions on a caller-owned `net.PacketConn` (#1698).
- `pkg/online/gameserver`: `Handoff`, `Inherited`, `Handoff.SignalReady`, and `Handoff.Upgrade` support zero-downtime Unix server restarts via inherited TCP/Unix listeners (including systemd `LISTEN_PID`/`LISTEN_FDS`/`LISTEN_FDNAMES` socket activation) with a ready-signal pipe and `ErrUpgradeUnsupported` on non-Unix platforms (#1698).
- `examples/dedicatedserver`: handle `SIGUSR2` on Unix to hand off `"ws"` and `"health"` listeners to a replacement process, stop accepting once the replacement is ready, drain active rooms before exiting, and keep serving if an upgrade fails (#1698).
