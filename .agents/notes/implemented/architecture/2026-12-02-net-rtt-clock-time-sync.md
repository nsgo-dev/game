# Agent Note: Per-peer link telemetry, ClientWorld clock, and rollback time sync

Status: implemented

## Problem

While [netplay link statistics](./2026-11-29-link-stats-1441.md) introduced the shared `LinkStats` struct, no transport reported live RTT, jitter, or loss through a common interface. As a result, `ClientWorld` callers had to hardcode fixed interpolation delays, `RollbackSession` peers with slight clock skew eventually drifted into `ErrRollbackStalled` or `ErrRollbackWindowExceeded`, `gamedebug`'s network overlay showed only throughput rates, and `gameserver` had no Prometheus export for per-peer link health.

## Decision

Expose a single `LinkReporter` interface (`LinkStats(peer PeerID) (LinkStats, bool)`) on every `netplay` transport and wrapper (`WebSocketServer`, `WebSocketTransport`, `UDPServer`, `UDPClient`, `UDPTransport`, `WebTransportServer`, `WebTransportTransport`, `RelayTransport`, `LoopbackTransport`, `Router`, `SubTransport`, and `NewCaptureTransport`), and build server-clock estimation (`ClientWorld.ServerTick`, `ClientWorld.RenderTick`) and rollback time sync (`RollbackSession.SuggestedWait`) directly on top of it.

## Wire and timing contracts

### Ping tokens and direction separation

- **UDP sealed datagrams (`pkg/online/netplay/wire/udp_sealed.wire.yaml`)**: Client-initiated pings (`udpPing = 0xBC` -> `udpPong = 0xBD`) and server-initiated pings (`udpServerPing = 0xBE` -> `udpClientPong = 0xBF`) carry either an empty payload (legacy keepalive) or an 8-byte big-endian `UDPPingPayload` monotonic token. Any other payload length is dropped before updating link stats. Separate server-ping / client-pong tags preserve the differential wire suite's strict one-direction-per-tag invariant established with [UDP reliable channels](./2026-12-01-udp-reliable-channels-mtu-1440.md).
- **UDP ping cadence vs. fake clocks**: `UDPClient` captures an immediate initial RTT sample from the handshake cookie round trip (when zero retries occurred). Both `UDPClient` and `UDPServer` initialize `lastPing = now` and wait `pingInterval` (`1s`) before sending their first post-handshake ping, avoiding interference with crypto/sequence tests that seal synthetic sequence numbers immediately after `DialUDP`. `UDPServer.pumpPeers` paces server pings with wall-clock `time.Now()` rather than `Auth.Now` so fake-clock idle-timeout tests do not emit spurious pings.
- **WebSocket and WebTransport**: Native WebSocket peers carry an 8-byte monotonic token inside RFC 6455 control `Ping`/`Pong` frames. Browser `js/wasm` WebSocket clients cannot access RFC 6455 control frames, so they send strict 13-byte application-level ping frames (`wsAppPingChannel = 0xFE`, `len = 8`, 8-byte token) that `WebSocketServer` echoes as `wsAppPongChannel = 0xFF` without enqueuing into `inbox`. WebTransport uses the same 13-byte framing on its reliable stream on both native and `js/wasm` peers.
- **RTT and loss invariants**: `rttEstimator` follows RFC 6298, ignores negative or `> 1h` samples (protecting against clock rewinds and stalled tests), and matches tokens through an 8-slot single-use ring (`pingTracker`) so duplicate or forged pongs are rejected. Unreliable loss uses a 256-bit sliding sequence-gap window (`seqLossWindow`) on UDP and WebTransport datagrams, combined unreliable+reliable loss on `RelayTransport`, and a 256-entry outcome ring on `LoopbackTransport`. All reported `Loss` ratios are clamped to `[0, 1]` with `NaN` mapped to `0`.

### ClientWorld server clock and adaptive interpolation

- `ClientWorld.ServerTick()` advances smoothly from snapshot arrival timestamps using a windowed tick-rate estimate (or explicit `SetTickRate`, defaulting to `60 Hz`), compensated by `0.5 * LinkStats.RTT`, clamped against negative `dt` and extrapolation beyond `2s`, and snapped when clock error exceeds `max(8, 0.5*rate)` ticks.
- `ClientWorld.RenderTick(opts)` computes `targetDelay = clamp(MinDelay + JitterMultiplier * max(arrivalJitter, RTTVar) * rate, MinDelay, MaxDelay)` with fast attack (`0.5`) and slow decay (`0.1`), and places the render cursor at `(ServerTick() - oneWayTicks) - interpDelay` so `Interpolate(renderTick)` stays inside the buffered snapshots even as RTT varies.
- `ClientWorld` defaults its clock to `LoopbackHub.Now` when attached to `*LoopbackTransport` (including through [message router](./2026-12-01-netplay-message-router.md) `Router`/`SubTransport` and capture wrappers via an internal `clockProvider` interface) so loopback tests remain deterministic.

### Rollback time sync (`InputSync` and `SuggestedWait`)

- `RollbackSession` broadcasts local input bundles using `syncMsgInputSync = 15` (`InputSync` in `pkg/online/netplay/wire/rollback.wire.yaml`), adding a 2-byte big-endian `int16` `frame_advantage` (`localTick - latestRemoteTick`, or `math.MinInt16` when no input has arrived from that peer yet). Legacy `syncMsgInputBundle` (tag 11) remains accepted untouched for backward compatibility with existing captures, `LockstepSession`, and membership sync.
- Each peer's `peerTimeSync` averages the last 8 local and remote advantage samples and clamps incoming wire values to `[-maxTimeSyncAdvantage, +maxTimeSyncAdvantage]` so a malicious peer cannot stall honest peers with extreme numbers.
- To prevent RTT-induced oscillation when a fast peer skips a tick (which pauses outgoing input updates for one RTT), `SuggestedWait()` tracks `skipCredit` and `shiftForLocalSkip`: once a skip is suggested, the local side accounts for the expected 1-tick reduction immediately and credits it against incoming remote advantage samples until the peer observes the pause.

## Alternatives considered

- **Reuse `udpPing`/`udpPong` bidirectionally for server-initiated UDP pings**: Rejected because `wire_differential_native_internal_test.go` enforces one direction per `UDPDatagramType` and bidirectional reuse complicates packet capture classification.
- **Add `frame_advantage` directly to `syncMsgInputBundle` (tag 11)**: Rejected because existing golden vectors, membership transfers, and `LockstepSession` tests depend on tag 11's exact layout. Introducing tag 15 (`InputSync`) keeps tag 11 lossless and backward-compatible.
- **Put `LinkStats` onto the core `Transport` interface**: Rejected because adding a required method to `Transport` would break custom user `Transport` implementations; an optional `LinkReporter` interface matches `InboxReporter`, `OutboxReporter`, and `Multicaster`.
- **Measure browser WebSocket RTT via `performance.now()` on application messages**: Rejected because application traffic may be sparse or asymmetric; a dedicated server-echoed `0xFE`/`0xFF` frame works identically whether the game sends snapshots every tick or is idle.

## Consequences

- **Benefits**: Every transport reports consistent RTT, RTT variance, loss, and byte/packet counters; `ClientWorld` games get smooth jitter-adaptive interpolation out of the box; `RollbackSession` stays synchronized under continuous clock skew without desyncs or stalls; `gamedebug.NetMonitor` stays zero-alloc in steady state; `gameserver.LinkCollector` exports per-peer `nsgo_net_link_*` series to Prometheus.
- **Costs**: Periodic ping frames add ~13 bytes every `1s–2s` per peer on UDP, WebSocket, and WebTransport; `InputSync` adds 2 bytes per outgoing rollback input packet; `udp_sealed` and `rollback` wire schemas gain new tags (`190`/`191` and `15`) requiring regenerated Go and TypeScript codecs and golden vectors.
