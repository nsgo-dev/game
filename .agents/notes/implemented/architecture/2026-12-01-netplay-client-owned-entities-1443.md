# Agent Note: Netplay client-owned entities and replication v3 authority contract

Status: implemented

## Problem

Replication in `ServerWorld` and `ClientWorld` flowed strictly one way: only the server mutated entities, and `EntityState` carried no owner field. Games that want client-authored cosmetic, camera, aim, or casual vehicle state—or runtime authority handoffs such as carrying objects or entering vehicles—had to build a parallel message path outside `ServerWorld` and lost shared delta compression, validation, and interpolation.

## Decision

`pkg/online/netplay` bumps `ReplicationVersion` from 2 to 3, adds `EntityState.Owner`, adds client-to-server `OwnerUpdate` messages, and enforces an explicit authority and trust contract across `ServerWorld`, `ClientWorld`, `LayoutDocument`, and `gameserver.Guard`.

### Wire contract (replication v3)

- `EntityRecord` widens its presence mask from `u8` to `u16` (little-endian) and adds bit 8 (`fieldOwner`, `0x0100`) for `owner` (`uvarint`, 32-bit `PeerID`, 0 = server). Unknown mask bits above `0x01ff` are rejected.
- Message type `6` (`replMsgOwnerUpdate`, `OwnerUpdate`) travels client-to-server on `ChannelUnreliable` with `header(5) acked_tick(uv) seq(uv) entity`.
- `ReplicationVersion` is 3 (high nibble `3`), so v1 and v2 peers are refused with `ErrReplicationVersion` rather than misparsed.
- `pkg/online/netplay/wire/replication.wire.yaml`, the generated Go and TypeScript codecs, shared golden vectors, and `wire.Inspector` are kept byte-identical with `replication.go`.

### Authority and validation contract

- **Ownership assignment and transfer**: `ServerWorld.Spawn(state, Owner(peer))` defaults to server ownership (`0`). `ServerWorld.SetOwner(id, owner)` immediately updates `EntityState.Owner`, resets per-entity owner sequence and correction tracking, and replicates the transfer on the next `Step`. `ServerWorld.Update` preserves `Owner` and marks a correction when the server overrides a client-owned field.
- **Owner departure and reconnect**: `ServerWorld.Step` prunes peers missing from `Transport.Peers()` before draining incoming messages (even when zero peers remain connected) and returns their entities to server ownership (`0`). Because departed peers are removed from `ServerWorld.peers`, a reconnecting peer always receives a fresh full snapshot and any stale `OwnerUpdate` sent before that snapshot is refused.
- **Newest-wins, at most once per tick, echo-free**: `ClientWorld.Publish` sends a self-contained `OwnerUpdate` with `latestTick` and a monotonic per-entity `seq`. `ServerWorld` refuses packets from any peer other than `entity.Owner` (or wrong epoch), compares `seq` in RFC 1982 serial-number order, keeps only the newest packet per entity per `Step`, and calls `OnOwnerUpdate` at most once per tick per entity. Accepted updates replicate to other peers while the owner's own delta masks out client-owned fields (`mask &^= ownedMask`) to suppress echo.
- **Validation rejection and clamping**: if `OnOwnerUpdate` returns `false`, or modifies any client-owned field on `*next`, or `ServerWorld.Update` modifies a client-owned field, the server stamps `correctionTick = tick` and forces `mask |= ownedMask` on the owner's deltas until the owner acknowledges a tick at or after `correctionTick`. This guarantees client reset even when server state equals baseline, is zero, or when a correction packet is dropped or deferred by `SetPeerBudget`.
- **Layout field ownership**: `LayoutField.Owner` accepts `"server"` (default) or `"client"`. With `SetLayouts(doc)`, `ServerWorld` copies only client-owned fields from `OwnerUpdate` packets; `ID`, `Kind`, `Owner`, and all server-only fields are never accepted from clients.
- **Rate limiting**: `netplay.IsOwnerUpdatePacket` identifies raw and router-enveloped `OwnerUpdate` packets so `gameserver.Guard` enforces a dedicated `Limits.OwnerUpdatesPerSecond` / `BurstOwnerUpdates` token bucket without throttling snapshot acknowledgments, and `Guard.WrapTransport` lets any `ServerWorld` run behind a `Guard`.

## Alternatives considered

- **Replicating `Owner` in a separate server-to-client message while keeping replication v2**: avoids bumping `ReplicationVersion`, but splits ownership from snapshot packets on `ChannelUnreliable`. That creates ordering hazards between `OnSpawn` and `OnOwnerChanged`, complicates split full snapshots and `SetPeerBudget`, and would silently fail to deliver ownership to v2 clients anyway. Widening the mask to `u16` in v3 keeps snapshots atomic, delta-compresses `Owner`, and cleanly surfaces version mismatches via `ErrReplicationVersion`.
- **Using only `acked_tick` without a per-entity `seq` in `OwnerUpdate`**: saves one varint per update, but when a client publishes multiple times between server snapshots (higher client tick rate or network latency), `acked_tick` stays constant and out-of-order UDP datagrams cannot determine which update is newest. Adding `seq` guarantees newest-wins ordering across reordering and wraparound.
- **Returning entities to the server for any `e.Owner` absent from `Transport.Peers()`**: would also catch pre-assigned owners, but would immediately undo `SetOwner(id, peer)` called while `peer` is mid-reconnect. Revoking ownership specifically when a previously tracked peer transitions out of `Transport.Peers()` handles both owner departure (including the last peer leaving) and authority transfers during reconnect.

## Consequences

- **Benefits**: games can delegate cosmetic, camera, aim, or vehicle entities to owning clients over the existing `ServerWorld` delta stream with server validation, layout field boundaries, echo suppression, automatic correction on reject/clamp, and per-peer rate limiting.
- **Costs**: every entity record in replication v3 carries a 2-byte mask instead of 1 byte (+1 byte per entity in full/delta updates), and v2 peers must upgrade alongside v3 peers (`ErrReplicationVersion`).
- **Related notes**: extends the entity layout contract in [netplay entity layout contract](../feature/2026-11-29-net-layout-contract.md) and [replicated entity layout metadata](../feature/2026-11-29-net-entity-layout-1442.md).
