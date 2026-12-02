# Agent Note: Deterministic netplay pacing boundary

Status: implemented

## Problem

Reliable UDP and relay endpoints emit every message immediately as its own datagram and send acknowledgements as standalone datagrams (`RelayTransport.Send` in `pkg/online/netplay/relay.go`). Bursts fill mobile uplink queues, retransmissions add pressure, and reliable traffic delays the unreliable stream.

## Decision

`pkg/online/netplay` exposes `Pacer`, a queue of messages no larger than the MTU that schedules datagrams from a caller-provided time. `CongestionConfig` bounds the byte rate in bytes per second. `Acked` adds an eighth of the acknowledged bytes and `Lost` multiplies the rate by 0.7, keeping it between the configured minimum and maximum. A pacer whose queue ran empty restarts its schedule at the next `Poll` instead of spending the idle time as a burst, because a burst after idle is exactly the queue-filling the pacer exists to prevent.

Coalesced datagrams frame every message with a 2-byte big-endian length, and `SplitDatagram` reverses it. Plain concatenation, which the first draft used, cannot be split by the receiver. A fixed 2-byte prefix was chosen over a uvarint because the MTU is far below 64 KiB and a fixed width keeps the budget arithmetic exact; the MTU is clamped so every message length fits the prefix. Unreliable messages are framed the same way but never coalesced, so a receiver handles one datagram format.

`AckTracker` emits a 32-bit next sequence and a 64-bit selective mask in which bit i means sequence Next+1+i arrived. Filling the hole at Next shifts the mask once per advanced sequence, so later holes keep their positions.

The component is independent of `RelayTransport` and UDP framing because the shared reliable endpoint extraction (#1440) is not merged yet. Transport implementations can wrap `Poll` output and attach `AckHeader` without changing gameplay code. No goroutines or wall-clock reads occur in the component, so replay tests drive exact timestamps.

## Alternatives considered

- Leave pacing to each transport implementation. That avoids a new shared API, but duplicates coalescing and AIMD behavior and makes relay and UDP diverge.
- Use a timer goroutine to pace sends. It smooths sends in production, but introduces races and wall-clock dependence into tests and rollback.
- Document the current boundary only, with no component (#2188). It is accurate, but leaves #1440 without the pieces it needs; its clarification of today's transports was folded into the docs here instead.

## Consequences

Reliable endpoint implementations gained a reusable queue, rate telemetry, and piggyback-ready ack state (`Pacer`, `AckTracker`). Transport-level pacing, coalescing, 3-SACK fast retransmit, piggybacked ACKs, and shared reliable/unreliable send-budget enforcement on `UDPServer`, `UDPClient`, and opt-in `RelayTransport` later landed in [transport congestion pacing and piggybacked ACKs](../architecture/2026-12-03-net-congestion-pacing-piggyback-1715.md); `Pacer` and `AckTracker` remain exported as deterministic building blocks for explicit-clock callers.

## Verification

`congestion_test.go` covers gap tracking including a hole that stays open after an earlier one fills, framing and MTU-bounded coalescing, pacing deadlines, no burst after idle, AIMD bounds, and malformed datagrams; `FuzzSplitDatagram` checks that every accepted datagram reframes to the same bytes.
