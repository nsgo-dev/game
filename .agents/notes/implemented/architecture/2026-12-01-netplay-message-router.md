# Agent Note: Netplay message router wire envelope, reserved IDs, and schema ID rules

Status: implemented

## Problem

A `netplay.Transport` has a single consumer: `ServerWorld`, `ClientWorld`, `LockstepSession`, `RollbackSession`, `Relay`, and `RelayTransport` each drain every packet from `Recv` and discard whatever is not theirs. Games sharing one WebSocket, WebTransport, or UDP connection across replication, lockstep/rollback, and application messages (chat, lobby, inventory, RPC) had to invent ad-hoc demultiplexers, message ID assignments, and auth/guard hooks. Implicit IDs derived from handler registration order silently corrupt the wire contract whenever two `Register` calls are reordered across client and server builds.

## Decision

We add `netplay.Router` and per-consumer `netplay.SubTransport` views (`pkg/online/netplay/router.go`) on top of an explicit `uvarint`-framed envelope, extend `pkg/online/netplay/wire` (`*.wire.yaml`, schema `wire.v1.json`) with `module`, per-message `id`, and permanent `retired` lists, and enforce the ID rules in `pkg/tooling/assetcheck` (`game check`). This builds directly on the YAML wire schema and codegen contract in [2026-11-27-net-wire-schema.md](2026-11-27-net-wire-schema.md).

## Wire envelope and reserved range

- Every routed packet on the wire starts with an unsigned LEB128 varint (`encoding/binary.AppendUvarint` / `binary.Uvarint`) carrying `netplay.MessageID`, followed immediately by the raw payload bytes (`AppendEnvelope` / `DecodeEnvelope`).
- `MessageID(0)` is invalid; empty packets, truncated or overflowing varints, and ID `0` are counted in `RouterStats.Malformed` and dropped.
- IDs `1` through `ReservedMessageIDMax` (`15`) are reserved for `pkg/online/netplay`'s own consumers (`KindReplication = 1`, `KindLockstep = 2`, `KindRollback = 3`, `KindMembership = 4`, `KindRelay = 5`, `KindRPCRequest = 6`, `KindRPCResponse = 7` — see [2026-12-01-netplay-rpc.md](2026-12-01-netplay-rpc.md); `8..15` remain reserved for upcoming package-owned protocols). `Router.Sub` accepts any non-zero ID including `1..15`; `Handle` and `HandleRaw` refuse IDs `<= 15`.
- Any packet with a valid envelope whose `MessageID` has no registered handler or open `SubTransport` is counted in `RouterStats.UnknownIDs` and dropped without running middleware or handlers.

## Explicit schema IDs and `game check` rules

- A routed `*.wire.yaml` file declares `module: {name, base, range?}` (`base >= 16`; `range` defaults to `wire.DefaultModuleRange = 1000`, giving `[base, base+range)`), explicit `id` values on routed `messages`, and a permanent `retired` list. When `module` is set, top-level `package` may be omitted and defaults to `module.name`; helper structs embedded by other messages omit `id`.
- `game wire` emits untyped Go constants (`const SayID = 3001`) and TypeScript constants (`export const SayID = 3001;`), plus `AppendWire` and `DecodeWire` methods on every generated message and union pointer. Untyped Go constants pass directly to `netplay.Handle` and `netplay.Send` without forcing generated packages to import `pkg/online/netplay`.
- `wire.Parse`, `wire.ValidateAll`, and `assetcheck` (`game check`) refuse:
  - `module.base <= 15` or any message/retired ID in `1..15`,
  - any message or retired ID outside `[module.base, module.base+span)`,
  - duplicate message IDs or duplicate retired IDs within a file or across files in the same project root,
  - reuse of any `retired` ID within a file or across files in the same project root,
  - overlapping `[base, base+span)` ranges across distinct modules, or conflicting ranges for the same module name across files.

## Dispatch, middleware, and zero-allocation contract

- `Router` is the sole caller of `tx.Recv`. `Router.Poll()` drains every waiting packet in arrival order; `Router.Dispatch(pkt)` routes one already-received packet for callers such as a server host loop.
- `Router.Use` composes middleware outer-to-inner and rebuilds pre-wrapped `Handler` chains for all registered routes whenever middleware or routes change, so `Use` works whether called before or after `Sub`/`Handle` and `Poll` allocates zero closures per packet.
- `netplay.Handle` allocates one reusable value of `T` per registered ID and decodes each packet into `*T` via `WireDecoder.DecodeWire`, rejecting trailing bytes with `ErrInvalidPacket`. `Router.Send` and `SubTransport.Send` reuse a mutex-guarded scratch framing buffer (releasing buffers larger than 64 KiB). `packetQueue` recycles up to 16 drained unreliable per-peer FIFOs so steady-state `Poll`, `Dispatch`, `Send`, and `SubTransport.Recv` allocate zero bytes on both reliable and unreliable channels (`gamedebug.AssertZeroAllocs`).
- `SubTransport.Close()` closes only that consumer view (future packets for its ID become `UnknownIDs`) and never closes the shared `Router` or underlying `Transport`; `Router.Close()` closes all views and the underlying transport.

## Alternatives considered

### Registration-order implicit `uint16` IDs

Assigning IDs sequentially from `Handle` call order avoids writing IDs in YAML schemas. Rejected because reordering two registration calls or removing a message shifts wire IDs silently between client and server builds released at different times.

### Fixed 2-byte (`uint16`) envelope prefix instead of `uvarint`

A fixed `uint16` header avoids varint decoding and bounds IDs to `65535`. Rejected because built-in consumers (`1..15`) and compact modules (`16..127`) take only 1 byte as a `uvarint` (halving per-packet overhead on 60 Hz replication/rollback frames), while larger module bases (`3000`, `100000`, etc.) scale cleanly without hitting a 64K ceiling.

### Running middleware on unknown IDs

Passing unknown IDs through middleware would let audit middleware observe arbitrary unknown traffic. Rejected to uphold the wire contract that unknown IDs are counted and dropped immediately without ever entering handler chains, avoiding unnecessary work under junk-ID floods.

## Consequences

### Benefits

- Multiple `pkg/online/netplay` consumers (`ServerWorld`, `ClientWorld`, `LockstepSession`, `RollbackSession`, `Relay`, `RelayTransport`) and typed application handlers share a single `Transport` with zero stolen packets and zero steady-state dispatch allocations.
- Explicit module-scoped IDs and permanent `retired` lists checked by `game check` prevent accidental wire breakage across client/server releases and give upcoming RPC (`#1317`) and `Host` (`#1318`) a single router and middleware layer.

### Costs

- Adding `AppendWire` and `DecodeWire` methods to generated codecs adds two one-line forwarding methods per generated struct and union in `*_wire.go`.
- Typed `netplay.Handle` callbacks receive a reused `*T` per message ID, so handlers that retain slices beyond the callback must copy them.
- `SubTransport` adds a per-view inbox queue in front of each built-in consumer; callers must poll `Router.Poll()` before polling `ClientWorld`, `LockstepSession`, or `RollbackSession`.
