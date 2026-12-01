# Agent Note: Unreliable sequenced channel

Status: implemented

## Problem

Netplay exposed only reliable ordered and unordered unreliable channels, forcing snapshot consumers to implement stale-packet suppression themselves.

## Decision

Add `ChannelUnreliableSequenced` with a stable string name. Transports can map it to newest-packet-wins delivery while preserving existing channel values.

## Alternatives considered

- Reusing `ChannelUnreliable` would make stale-packet behavior transport-specific and ambiguous.
- Adding a transport-specific option would prevent protocol and session code from declaring intent.

## Consequences

Snapshot and telemetry paths can request newest-only semantics. The transport implementations, UDP reliability, independent reliable lanes, and below-MTU fragmentation landed in [2026-12-01-udp-reliable-channels-mtu-1440.md](../architecture/2026-12-01-udp-reliable-channels-mtu-1440.md).
