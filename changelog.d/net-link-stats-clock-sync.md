### Added

- `pkg/online/netplay`: added `LinkReporter` (`LinkStats(peer PeerID) (LinkStats, bool)`) across every transport (`WebSocketServer`, `WebSocketTransport` native and browser `js/wasm` via application-level ping/pong, `UDPServer`, `UDPClient`, `UDPTransport`, `WebTransportServer`, `WebTransportTransport`, `RelayTransport`, and `LoopbackTransport`) with forwarding on `Router`, `SubTransport`, and `NewCaptureTransport` (#1441).
- `pkg/online/netplay`: added `ClientWorld.ServerTick()`, `ClientWorld.RenderTick(RenderTickOptions)`, `ClientWorld.SetTickRate`, and `ClientWorld.SetClock` for RTT-compensated server clock estimation and jitter-adaptive interpolation delay (#1441).
- `pkg/online/netplay`: added frame-advantage exchange (`InputSync`, tag 15) and `RollbackSession.SuggestedWait()` for rollback clock synchronization (#1441).
- `pkg/online/gameserver`: added `LinkCollector(name, transport)` to export per-peer `nsgo_net_link_*` RTT, RTT variance, loss ratio, and byte/packet counters to Prometheus (#1441).
- `pkg/tooling/gamedebug`: populated `NetPeerStats.Link` and `HasLink` in `NetMonitor` (zero steady-state allocations) and rendered per-peer RTT and packet loss in the network inspector overlay (#1441).
