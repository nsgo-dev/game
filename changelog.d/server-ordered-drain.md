### Added

- `pkg/online/gameserver`: `Drain`, `DrainStep`, `DrainTransport`, `DefaultDrainDeadline`, and `Health.SetDraining` for ordered, deadline-bounded server shutdown (not ready -> refuse new sessions -> notice -> wait for active rooms -> cancel runner -> kick remaining peers with `"shutdown"` -> close transports), wired into `examples/dedicatedserver` with second-signal short-circuiting (#1327).
- `pkg/online/netplay`: `SetDraining(reason, retryAfter)` on `WebSocketServer`, `UDPServer`, and `WebTransportServer` to refuse new handshakes with `RejectMaintenance` (default reason `"draining"`) while allowing connected peers and grace-period resumes to finish; `WebSocketServer.Close` now also waits for recently kicked peers to flush their kick close frame (#1327).
