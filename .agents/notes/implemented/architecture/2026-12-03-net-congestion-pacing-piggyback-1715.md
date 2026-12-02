# Agent Note: Congestion pacing, coalescing, and piggybacked ACKs for reliable/unreliable transports

Status: implemented

## Problem

After [reliable lanes and fragmentation](2026-12-01-udp-reliable-channels-mtu-1440.md) landed on `UDPServer` and `UDPClient` alongside the standalone primitives in [deterministic netplay pacing](../feature/2026-11-28-net-congestion.md), reliable endpoints still emitted every segment and unreliable datagram immediately and transmitted standalone ACK frames (`udpAck`, `udpServerAck`, `relayBodyAck`) for every arrival. Under constrained bandwidth (such as 2 Mbit/s uplinks), bursty reliable transfers overflow bottleneck buffers, amplify packet loss via timeouts, starve concurrent 60 Hz unreliable snapshot streams with >100 ms queuing delay, and double packet rates with standalone ACK datagrams. `LoopbackHub` also lacked bandwidth serialization, queue limits, and a toggle (`ImpairReliable`) to subject reliable channels above it to packet loss, duplication, jitter reordering, and queue-overflow tail-drop.

## Decision

Implement transport-level per-peer congestion control, byte-rate pacing, small-message coalescing, 3-SACK fast retransmit, piggybacked ACKs, and delayed standalone idle ACKs across `UDPServer`, `UDPClient` (enabled by default), and `RelayTransport` (opt-in via `RelayTransportConfig.Congestion` or `SetCongestionConfig`), reusing `reliableStream` (`pkg/online/netplay/reliable.go`) and `rateController` (`pkg/online/netplay/congestion.go`).

### Wire framing and packed datagrams

- **UDP sealed datagrams (`pkg/online/netplay/wire/udp_sealed.wire.yaml`)**: add `UDPDatagramType` values `packed = 192` (`0xC0`, client to server) and `server_packed = 193` (`0xC1`, server to client) carrying `UDPPackedPayload`: `acks` (`ack_count(u8)` entries of `UDPPackedAck`: `channel(u8)`, `next(u32)`, `mask(u64)`) and `items` (`item_count(u8)` entries of `UDPPackedItem`: `type(u8)`, `channel(u8)`, `body(u16-prefixed bytes)`). Using `udpPacked`/`udpServerPacked` preserves the 10-byte cleartext AEAD header (`type(1) peer(4) aeadSeq(4) channel(1)`) and single ChaCha20-Poly1305 tag per packed datagram, allocating one monotonic `aeadSeq` per on-wire packet. Standalone `udpData`, `udpReliable`, `udpAck`, and `udpFragment` remain valid for unpaced peers, oversized uncoalesced items, and idle standalone ACKs.
- **Relay frames (`pkg/online/netplay/wire/relay.wire.yaml`)**: add `RelayBody` tag `4` (`RelayPacked`) carrying `acks` (`RelayAck`) and `items` (`RelayPackedItem` with `kind(u8)`, `seq(u32)`, `body(u16-prefixed bytes)`). `RelayTransport` emits `RelayPacked` when `Congestion` is non-zero (while always decoding incoming `RelayPacked` frames), keeping default zero-config relay frames wire-identical to existing capture goldens and mixed-version tests.

### Rate control, pacing, and shared unreliable budget

- `CongestionConfig` is wired through `Auth.Congestion`, `DialOptions.Congestion`, `RelayTransportConfig.Congestion`, and runtime `SetCongestionConfig` / `CongestionConfig` methods on `UDPServer`, `UDPClient`, and `RelayTransport`.
- Each connected peer owns a `rateController` tracking smoothed RTT, rolling 10-second baseline `minRTT`, queuing delay (`srtt - minRTT`), and a 4-window delivery-rate estimator (`bwEst`) alongside RFC 6298 / Karn RTT measurements:
  - Uncongested ramp increases by `0.5 * ackedWireBytes` when `qDelay < 5ms` and probes gently at `0.05 * ackedWireBytes` once queuing delay appears (`qDelay >= 5ms`).
  - Queuing delay past `targetDelay` (`clamp(minRTT/6, 15ms, 25ms)`) cuts rate to `0.90x` (capped near `0.95 * bwEst`) once per RTT without entering loss recovery.
  - Packet loss triggers multiplicative backoff inside recovery: sustained/congested loss (`qDelay > targetDelay || lossStreak >= 3`) backs off to `0.75x` (capped at `0.92 * bwEst`), while isolated random loss (`qDelay <= targetDelay && lossStreak < 3`) backs off softly to `0.94x`.
  - Total unacknowledged reliable bytes in flight on the peer stay within `inFlightLimit()` (`max(12*MTU, 1.5*bwEst*minRTT)`), preventing window-sized standing queues from inflating bottleneck latency before `bwEst` settles.
- **Shared budget for reliable and unreliable sends (`udp_pacer.go`, `relay.go`)**: all reliable segments and unreliable messages draw from the same `rateController` pacing schedule (`maxPacerBurstWindow = 20ms`). When outbound sends exceed the pacing rate:
  - Reliable messages remain queued in `reliableStream` / `pending` up to the 1024-segment reliable window, failing with `ErrReliableBacklog` only when the window is full.
  - Unreliable sends (`ChannelUnreliable`, `ChannelUnreliableSequenced`) exceeding `MaxUnreliableQueueBytes` (`max(8*MTU, rate/10)` when zero) either drop silently (`UnreliableDrop`, default) or return `ErrCongestionBudget` (`UnreliableRefuse`). Unqueued unreliable packets emit strictly ahead of or alongside packed reliable items so 60 Hz state/input updates experience sub-RTT scheduling latency even during a 5 MB reliable transfer.
- **Coalescing**: `pollSend` (and `RelayTransport` pacing) packs queued small reliable items (and an eligible unreliable item) into one `udpPacked`/`RelayPacked` datagram up to `CongestionConfig.MTU` (accounting for encryption/frame overhead and any piggybacked ACK headers), while items too large to benefit or fragmented payloads send in single-item frames.

### Piggybacked ACKs, delayed idle ACKs, and 3-SACK fast retransmit

- Receiving a reliable segment marks the lane's `ackDue = true` and records `ackDueAt` and `unackedRecv`. Whenever an outbound packet (reliable, unreliable, or packed) leaves toward that peer, `peekPiggybackAcks` attaches due `AckHeader`s up to MTU and `commitPiggybackAcks` clears `ackDue` only for the headers actually emitted.
- Standalone ACKs are suppressed while return traffic piggybacks them, firing only via `shouldSendIdleAck` when out-of-order gaps exist (`len(ooo) > 0`), `unackedRecv >= 8` (`udpAckEveryN`), or `25 ms` (`udpAckDelay`) elapses without an outbound packet.
- `reliableStream.ackAt` triggers immediate fast retransmit (`fastDue`) once a missing segment has at least `fastRetransmitThreshold = 3` later selectively acknowledged segments (tracked once per recovery fence `fastRetxFence`), using `udpMinRTO = 70ms` and `udpAckSlack = 40ms` on paced transports so delayed ACKs never trigger spurious RTOs while true drops recover within one RTT.

### Loopback bandwidth/queue simulation and telemetry

- `LoopbackConfig` adds `Bandwidth` (bytes/s serialization clock per directional `(from, to)` queue), `MaxQueueBytes`, `MaxQueuePackets` (tail-drop on queue overflow), and `ImpairReliable` (apply `LossRate`, `DuplicateRate`, `Jitter` reordering, and queue-overflow drops to reliable channels as well). When `ImpairReliable` is false, existing deterministic reliable-ordering guarantees remain untouched.
- `LinkStats` adds `SendRate int64`, `QueuedBytes int64`, and `DrainTime time.Duration`; `gameserver.LinkCollector` emits `nsgo_net_link_send_rate_bytes_per_second`, `nsgo_net_link_queued_bytes`, and `nsgo_net_link_drain_seconds`.

## Alternatives considered

- **Replace `Pacer` in place and force `RelayTransport` pacing on by default**: reduces two congestion types (`Pacer` vs `rateController`) to one, but breaks deterministic unit expectations in `congestion_test.go` (`Pacer.Acked` = `+1/8` bytes, `Lost` = `0.7x`) and changes wire bytes on existing `RelayTransport` capture goldens (`capture_relay.golden.yaml`) when callers do not configure congestion control. Keeping `Pacer` intact for direct callers while defaulting `RelayTransportConfig.Congestion` to opt-in preserves backwards compatibility and golden determinism; we can flip `RelayTransport` default to paced in a later breaking wire milestone.
- **Classic AIMD (`+1/8`, `*0.7` on every loss) without delay/delivery-rate awareness**: simpler to tune, but under 1% random packet loss at 2 Mbit/s a 30% cut on isolated random drops halves utilization before recovering, whereas blind additive increase fills deep buffers and pushes concurrent 60 Hz unreliable latency well past 100 ms. Distinguishing isolated loss (`0.94x`) from queuing/sustained loss (`0.75x`) plus `qDelay` control meets both >=80% goodput and <100 ms added unreliable latency targets simultaneously.
- **Unfragmented packed payloads vs fragmenting large messages at enqueue time**: deferring reliable/unreliable fragmentation or keeping >MTU messages on existing fragment headers keeps large snapshot/blob memory bounded without inflating the packed item header.

## Consequences

- **Benefits**: 5 MB reliable transfers alongside 60 Hz unreliable updates over simulated 2 Mbit/s, 50 ms RTT, 1% loss links sustain >=80% goodput with <100 ms added unreliable latency and <5% retransmits; bidirectional 60 Hz reliable streams achieve <=1.1x total-to-data packet ratios via piggybacked ACKs; small reliable bursts coalesce into MTU-sized encrypted datagrams; `LinkStats` and Prometheus metrics surface pacing backlog directly.
- **Costs**: Adds two sealed UDP datagram types (`0xC0`, `0xC1`), one relay body tag (`0x04`), three fields on `LinkStats`, and `Congestion` fields on `Auth`, `DialOptions`, and `RelayTransportConfig`. Existing Go and TypeScript wire codecs and golden vectors update accordingly, and unpaced `Pacer` + paced `rateController` coexist in `congestion.go` until `Pacer` consumers migrate.

## Verification

- Wire schema & codecs (`Go` and `TypeScript`): `go tool nsgo test ./pkg/online/netplay/wire` and `bun test pkg/online/netplay/wire/testdata/ts`, plus differential tests (`wire_differential_internal_test.go`) and fuzz tests (`sealed_fuzz_internal_test.go`).
- Transport integration & acceptance suites: `congestion_integration_test.go` (5 MB reliable + 60 Hz unreliable over 2 Mbit/s / 50 ms / 1% loss on `LoopbackHub` with `ImpairReliable: true` across `RelayTransport` and simulated `udpPeerState`, 60 Hz packet ratio <= 1.1x, 3-SACK fast retransmit, coalescing, `UnreliableDrop`/`UnreliableRefuse`) and `congestion_native_integration_test.go` (end-to-end `UDPServer`/`UDPClient` 60 Hz ratio, 3-SACK fast retransmit, over-budget policy).
- Metrics and repo gates: `GOFLAGS=-race go tool nsgo test ./pkg/online/netplay`, `./pkg/online/gameserver`, `./pkg/tooling/gamedebug`, `go tool nsgo check` + `-target web`, `./internal/repocheck`, `gameschema -check`, `changelog check`, and `bun run verify-notes`.
