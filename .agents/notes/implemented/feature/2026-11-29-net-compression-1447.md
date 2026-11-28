# Agent Note: Capped netplay compression

Status: implemented

## Problem

Netplay payloads were sent uncompressed, and future compression needed explicit output caps to avoid decompression bombs.

## Decision

Add standard-library deflate helpers with minimum-size bypass, configurable level and maximum inflated output. Compression is used only when it reduces payload size.

## Alternatives considered

- Compressing every packet wastes CPU on small real-time messages.
- Unbounded decompression allows a small packet to allocate arbitrarily large memory.

## Consequences

WebSocket, UDP and relay integrations can share one bounded compression contract. Frame flags and transport negotiation remain follow-up work.
