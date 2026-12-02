# Agent Note: Netplay transport compression and decompression-bomb caps

Status: implemented

## Problem

Netplay transports previously sent every WebSocket message, UDP datagram, and relay payload uncompressed. Full replication snapshots and repetitive game state inflate mobile and metered relay bandwidth and trigger below-MTU UDP fragmentation even when the payload compresses 5x smaller. Adding compression across transports requires standard-library-only codecs, wire-level backward compatibility with uncompressed peers, bounded per-connection memory, and strict protection against decompression bombs.

## Decision

All netplay transports share one opt-in `CompressionConfig` (`Enabled`, `MinSize`, `MaxInflated`, `Level`, off by default) backed by pooled standard-library `compress/flate` writers, readers, and capped scratch buffers (`<= 64 KiB` retained in `sync.Pool`, zero `init()` hooks):

- **WebSocket (`permessage-deflate`, RFC 7692)**: `WebSocketServer` (`Auth.Compression` / `SetCompression`) and native `WebSocketTransport` (`DialOptions.Compression` / `SetCompression`) negotiate `Sec-WebSocket-Extensions: permessage-deflate; server_no_context_takeover; client_no_context_takeover` over `pkg/online/internal/wsproto` (`ClientUpgradeWithExtensions`, `ReadFrameLimitRSV`, `WriteFrameLimitRSV`). Both endpoints reset deflate state per message to keep per-connection memory bounded, accept browser offers such as `permessage-deflate; client_max_window_bits`, decline offers requiring `server_max_window_bits < 15` (since Go's `compress/flate` uses a fixed 15-bit window), and fall back cleanly to uncompressed framing when a peer does not negotiate the extension. `RSV1` is set only on the first frame of a compressed data message (never on control or continuation frames) and `RSV2`/`RSV3` are rejected. Browser WebAssembly builds (`ws_js.go`) rely on the browser's native WebSocket stack transparently.
- **UDP (`UDPServer`, `UDPClient`, `UDPTransport`)**: opt-in per-packet raw deflate runs before below-MTU fragmentation ([UDP reliable channels and MTU fragmentation](../architecture/2026-12-01-udp-reliable-channels-mtu-1440.md)) and sets bit 7 (`wireFlagCompressed = 0x80`) on the channel byte (`b[9]` of `UDPSealedDatagram`, authenticated as AEAD associated data, and `b[4]` of unkeyed `UDPPeerFrame`). All valid channel IDs are `0..66`, leaving bit 7 unambiguous. Reliable retransmissions and out-of-order buffers carry the flag bit on `reliableSegment` / `reliableOOOEntry` without altering stored segment bytes. Receivers always honor bit 7 even when their own `Enabled` is false.
- **Relay (`RelayTransport`)**: opt-in per-packet raw deflate runs once before multi-peer fan-out and sets bit 7 (`relayBodyFlagCompressed = 0x80`) on the `RelayBody` discriminator (`0x81` unreliable, `0x82` reliable, declared in `pkg/online/netplay/wire/relay.wire.yaml`). Out-of-order reliable buffers keep compressed bytes until delivery. Receivers always honor bit 7 even when their own `Enabled` is false.
- **Never expand**: payloads shorter than `MinSize` (`DefaultCompressionMinSize = 256` when zero on a transport) or whose deflated output is not strictly smaller than the input are sent uncompressed with no flag bit / `RSV1=0`.

## Decompression-bomb limits

Every decoder streams inflated bytes through `io.LimitReader(r, int64(max)+1)` into a pooled buffer with a 4 KiB scratch slice before copying the exact output length—never trusting peer-declared sizes or pre-allocating `max` bytes. Default caps match each transport's own payload ceiling (4 MiB on WebSocket, 65000 bytes on UDP, 64000 bytes on relay), further tightened by `CompressionConfig.MaxInflated` when smaller. Exceeding the cap returns `ErrDecompressionLimit`, drops the datagram (or closes the WebSocket connection), discards the message on reliable streams so a bomb cannot stall `recvNext`, and increments `InboxStats.DecompressionRefused`.

## Alternatives considered

- **Context takeover on WebSocket `permessage-deflate`**: keeping a 32 KiB sliding window per direction per connection improves compression slightly on tiny successive messages, but costs 64 KiB of pinned RAM per idle player (64 MiB per 1000 concurrent players). Requiring `server_no_context_takeover` and `client_no_context_takeover` bounds memory and enables global `sync.Pool` reuse.
- **Compressing each UDP fragment independently instead of the whole message**: simpler header plumbing, but misses cross-fragment redundancy and cannot collapse a 2.5 KiB snapshot from 3 datagrams into 1. Compressing before fragmentation reduces a 64-entity full snapshot from 2595 B (3 datagrams at 1200 B MTU) to 463 B (1 datagram at level 1).
- **Adding zstd or brotli dependencies or a non-comparable `Dictionary []byte` field on `CompressionConfig`**: external codecs grow web/mobile binaries and add supply-chain surface, and adding a slice field to `CompressionConfig` would break struct comparability under `apidiffcheck`. Standard-library `compress/flate` keeps zero new dependencies and preserves API compatibility; dictionary or zstd codecs can be added later as separate opt-in APIs if profiling justifies them.

## Consequences

- **Benefits**: Repetitive full snapshots compress >5x with stdlib-only Go, WebSocket browser clients gain compression with zero client code changes, UDP and relay peers can enable compression incrementally without breaking uncompressed peers, and decompression bombs fail in bounded memory with observable `InboxStats.DecompressionRefused` counters.
- **Costs**: Deflate level 1 adds ~49 µs round-trip CPU per 2.5 KiB snapshot (default level 6 adds ~115 µs), and `CompressionConfig.Enabled` defaults to false so games with tiny high-frequency packets opt in explicitly after measuring bandwidth vs. CPU.
