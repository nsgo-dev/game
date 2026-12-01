# Agent Note: Netplay request/response RPC wire format and deduplication contract

Status: implemented

## Problem

`pkg/online/netplay` only offered one-way packets (`Send`/`Recv` and `Router.Handle`). Request/response traffic such as lobby commands, shop purchases, inventory moves, and room joins forced every game to build its own correlation IDs, deadlines, and status codes. The hardest failure mode is session resume: while a peer is inside `Auth.GracePeriod`, `Send` to it returns `ErrDisconnected`, and the peer later reconnects with the same `PeerID`. Without server-side request deduplication and client-side retry with the original request ID, a client cannot distinguish a dropped request from a dropped response and risks double purchases or duplicate state mutations.

## Decision

We add non-blocking, tick-driven request/response RPC (`Serve`, `ServeRaw`, `Call`, `CallRaw`, `Code`, `Status`, `CallOptions`, `RPCStats`) directly onto `netplay.Router` (`pkg/online/netplay/rpc.go`), building on the router envelope and reserved ID space from [2026-12-01-netplay-message-router.md](2026-12-01-netplay-message-router.md).

## Wire format and reserved IDs

- RPC reserves two router envelope IDs inside `1..ReservedMessageIDMax` (`15`): `KindRPCRequest = 6` and `KindRPCResponse = 7`. Both always travel on `ChannelReliableOrdered`.
- **Request payload** (`AppendRPCRequest` / `DecodeRPCRequest`, immediately after `uvarint(KindRPCRequest)`):
  - `methodID` (`uvarint`): must be strictly greater than `ReservedMessageIDMax` (`>= 16`); `0..15` is rejected as `ErrInvalidPacket`.
  - `requestID` (`uvarint`): per-peer monotonic counter starting at `1`; `0` is rejected as `ErrInvalidPacket`.
  - `body`: remaining raw bytes, decoded via `WireDecoder.DecodeWire` with trailing bytes refused as `CodeInvalidArgument`.
- **Response payload** (`AppendRPCResponse` / `DecodeRPCResponse`, immediately after `uvarint(KindRPCResponse)`):
  - `requestID` (`uvarint`): echoes the request's `requestID` (`0` is rejected as `ErrInvalidPacket`).
  - `code` (`uvarint`): encodes `Code` (`uint16`, values `> 65535` rejected). Built-in codes are `CodeOK = 0`, `CodeInvalidArgument = 1`, `CodeNotFound = 2`, `CodePermissionDenied = 3`, `CodeRateLimited = 4`, `CodeUnavailable = 5`, `CodeDeadlineExceeded = 6`, and `CodeInternal = 7`; game-defined codes start at `CodeCustomMin = 1000`.
  - `msgLen` (`uvarint`) followed by `msgLen` UTF-8 bytes: optional error message, truncated on a valid UTF-8 rune boundary to `MaxStatusMessageBytes` (`1024`).
  - `body`: remaining raw bytes (encoded `WireEncoder.AppendWire` response when `code == CodeOK`; empty on error).
- **Error hiding**: returning a `*Status` (with `Code != CodeOK`) from a `Serve` handler sends its `Code` and truncated `Message` to the client. Returning any other non-nil `error` (or `*Status{Code: CodeOK}`) sends `CodeInternal` with an empty message so server internals never leak, while still reporting the original error to `Router.SetOnError` and `RouterStats.HandlerErrors`.
- **Middleware interaction**: `KindRPCRequest` and `KindRPCResponse` pass through `Router.Use` middleware. If middleware short-circuits a `KindRPCRequest` by returning a `*Status` (such as `CodeRateLimited` or `CodePermissionDenied`), the router immediately sends that error response without caching it so the caller can retry once allowed.

## Deduplication, `PeerLeft`, resume retries, and clock contract

- **Server deduplication cache**: the server keeps the last `N` encoded RPC response payloads per peer (default `DefaultRPCCacheSize = 64`, configurable via `Router.SetRPCCacheSize`; negative disables caching) keyed by `requestID` with FIFO eviction of the oldest entry. The encoded response is stored **before** calling `SendRaw`, so even if `SendRaw` fails with `ErrDisconnected` or the reply is lost on a broken socket, a repeated `requestID` from that peer returns the cached response without executing the handler again. Unknown methods (`CodeNotFound`) and middleware rejections are not cached so probes or rate-limited floods cannot evict real results.
- **Clearing on `PeerLeft`**: `Router` implements `PeerEvents` (`Router.NextEvent()`) and also exposes `Router.HandlePeerEvent(ev)` for callers that drain `NextEvent` on the underlying transport directly (or tests on `LoopbackHub`). On `PeerLeft`, the server deletes that peer's entire dedup cache and a client fails any pending outgoing calls targeting that peer with `CodeUnavailable`.
- **Client resume resend**: client transports (`WebSocketTransport` native/js, `WebTransportTransport` native/js, `UDPClient`) track a monotonic `resumes` counter (`rpcResumes()`) alongside `admissions` (`relayAdmissions()`). On each `Router.Poll()`, if `resumes` advances while `State() == ConnOpen` (or `HandlePeerEvent(PeerResumed)` is called), the client resends every unexpired pending call in ascending `(peer, requestID)` order with its original `requestID` and payload—covering both synchronous native `Reconnect()` and asynchronous browser reconnects, as well as calls whose initial send returned `ErrDisconnected`. If `admissions` advances past an established session (`Resumed() == false`), pending calls fail with `CodeUnavailable` ("session reset") instead of resending under a new `PeerID` where the old dedup cache no longer exists.
- **Deterministic deadlines and tick execution**: `Call` never blocks and never invokes `done` synchronously; every callback runs from `Router.Poll()` on a later tick. Deadlines (`CallOptions.Timeout`, default `DefaultRPCTimeout = 5s`, negative disables timeout) use the router's clock (`Router.Now()`, overridable via `Router.SetClock`), which defaults to `LoopbackHub.Now()` when wrapping `*LoopbackTransport` and `time.Now` otherwise. `Router.Poll()` drains incoming packets before expiring deadlines so replies already waiting at the deadline boundary succeed rather than timing out, and keys pending calls by `(PeerID, requestID)` so forged responses from another peer are ignored.

## Alternatives considered

### Putting RPC method IDs directly in the router envelope instead of `KindRPCRequest` / `KindRPCResponse`

Using the application's `methodID` directly as the outer router envelope ID saves one byte on requests. Rejected because an unregistered RPC method would be indistinguishable from an unknown one-way message (forcing callers to wait for `DeadlineExceeded` instead of receiving an immediate `CodeNotFound`), and client-only or server-only routers could not reject unsolicited `KindRPCRequest` or `KindRPCResponse` frames as `UnknownIDs` or filter RPC traffic in middleware by envelope ID.

### Draining `PeerEvents.NextEvent()` inside `Router.Poll()`

Having `Router.Poll()` automatically drain `tx.NextEvent()` would clear `PeerLeft` caches without any call to `Router.NextEvent()`. Rejected because `PeerEvents.NextEvent()` is destructive: draining it inside `Poll()` would steal `PeerJoined`, `PeerDropped`, `PeerResumed`, and `PeerLeft` events from game loops and `gameserver.Host` that drain the server transport themselves. Wrapping `NextEvent()` on `Router` and providing `HandlePeerEvent(ev)` preserves every event for the caller while keeping cache cleanup one call away.

### Watching only `ConnState` transitions to detect client resumes

Detecting resume by observing `ConnDisconnected -> ConnOpen` avoids adding a `resumes` counter to client transports. Rejected because native `WebSocketTransport.Reconnect()`, `WebTransportTransport.Reconnect()`, and `UDPClient.Reconnect()` run synchronously between ticks, leaving `State()` at `ConnOpen` both before and after `Reconnect()` so a state-only observer would miss the resume completely.

## Consequences

### Benefits

- Games get non-blocking, tick-aligned typed RPC with structured status codes, internal-error hiding, deterministic `LoopbackHub` deadlines, and idempotent retry across grace-period resumes without hand-rolling correlation maps.
- Existing non-RPC `Router` users keep zero steady-state dispatch allocations (`rpcActive` atomic fast path).
- Both native (`WebSocket`, `UDP`, `WebTransport`) and `js/wasm` client transports automatically resend pending calls on session resume and safely fail calls on session reset.

### Costs

- Each RPC request adds one envelope byte (`KindRPCRequest`) plus `uvarint(methodID)` and `uvarint(requestID)` before the body; each response adds `KindRPCResponse` plus `requestID`, `code`, and `msgLen`.
- Server memory grows by up to `N` encoded response payloads per active peer (bounded by `SetRPCCacheSize`, default 64, and released on `PeerLeft` or `Router.Close`).
- Servers that drain `NextEvent()` directly on the underlying transport instead of `Router.NextEvent()` must forward events to `Router.HandlePeerEvent(ev)` so `PeerLeft` clears per-peer caches.
