# Agent Note: Schema-driven replicated room state, binary delta sync, and client callbacks

Status: implemented

## Problem

The first slice of `#1693` in [2026-11-28-roomstate-deltas.md](2026-11-28-roomstate-deltas.md) provided a transport-neutral JSON key/value delta core (`roomstate.State`), leaving games without a typed schema format, generated dirty-tracking structs/collections, binary delta transport integration (`Sync`, epoch/ack/resync, split snapshots, `gameserver.Rooms.Snapshot` late join), or deterministic client change callbacks (`OnChange`, `OnAdd`, `OnRemove`, `OnAnyChange`). Games building card, turn-based, party, or lobby-heavy rooms still had to hand-write wire codecs, track collection diffs, and audit hidden-field filtering across view transitions.

## Decision

`pkg/online/netplay/roomstate` adds a versioned YAML schema format (`*.roomstate.yaml`, `version: 1`, JSON Schema `https://nsgo.games/schemas/roomstate.v1.json`), a deterministic Go code generator (`roomstate.GenerateGo` and CLI `game roomstate`), a binary wire protocol (`ProtocolVersion = 1`), and generic `Server[T Document]` / `Client[T Document]` replication over `netplay.Transport` (with `netplay.KindRoomState = 8` reserved on `netplay.Router`), while keeping the existing `State` JSON delta API backwards-compatible.

### Schema format (`*.roomstate.yaml`)

- Root fields: `version: 1`, `package`, `root`, optional `order` (`be` default or `le`), optional `enums`, and `structs`. Unknown keys, duplicate keys, trailing YAML documents, invalid views, invalid `ownerField`/`teamField` targets, invalid `ownerFromKey`/`teamFromKey` combinations, and struct reference cycles (direct or through `list`/`map`) are refused with `loaderr` file/line/field diagnostics.
- Field types reuse `pkg/online/netplay/wire`'s primitive vocabulary (`u8`..`u64`, `i8`..`i64`, `uvarint`, `svarint`, `bool`, `f32`, `f64`, `bytes`, `string`) plus `list`, `map` (string keys), declared enums, and nested structs. Nested collections (`list` of `list`, `map` of `map`) are refused in favor of named structs so every collection has a clear Go wrapper type and deterministic callback surface.
- Visibility is declared per field via `view` (`all` default, `owner`, `team`, `server`) together with static `owner`/`team`, struct-level `ownerField`/`teamField`, or map-level `ownerFromKey`/`teamFromKey`.

### Binary wire protocol and delta encoding

Every packet starts with a 5-byte header matching `netplay.ServerWorld`: 1 byte `(ProtocolVersion<<4) | msgType` (`1=Full`, `2=Delta`, `3=Ack`, `4=Resync`, `5=FullPart`) followed by 4-byte little-endian `epoch`.

- `Full` and `Delta` packets carry an 8-byte little-endian `SchemaHash` (FNV-1a fingerprint of the canonical schema) and `tick` (`uvarint`); `Delta` adds `baselineTick` (`uvarint`). Mismatched protocol versions fail with `ErrProtocolVersion`; mismatched schemas fail with `ErrSchemaMismatch`.
- Full structs encode a fixed `ceil(numFields/8)`-byte `presentMask` followed by visible fields in schema order. Delta structs encode `updateMask` and `redactMask` (each `ceil(numFields/8)` bytes; overlapping bits, reserved high bits, and `view: server` bits are forbidden and rejected with `ErrInvalidMask`).
- Per-player views filter strictly at encode time across four transitions comparing `(base, baseViewer)` to `(cur, curViewer)`:
  - `!wasVis && !nowVis`: emit nothing (hidden fields and mutations never appear in wire bytes).
  - `!wasVis && nowVis`: set `updateMask` bit and emit the full visible value.
  - `wasVis && !nowVis`: set `redactMask` bit (or emit key in map `removedKeys`) so the client clears the field and fires removal/change callbacks.
  - `wasVis && nowVis`: emit only changed fields, nested struct deltas (mode `0` delta vs mode `1` full), sorted map removals/updates, and list `(newLen, changedCount, (index, elem)...)` diffs.
- Full snapshots exceeding `maxSize` (default `DefaultMaxSnapshotSize = 60000`, minimum 256) split the encoded full-state byte slice into `FullPart` chunks (`partIndex`, `partCount <= 4096`, `chunkLen`, `chunkBytes`), reassembled on the client up to `DefaultMaxFullSnapshotBytes` (4 MiB).

### Atomic validation, rebasing, and deterministic callbacks

- `ApplyFull` and `ApplyDelta` run a two-pass decode: `validateFull` / `validateDelta` checks every varint, mask bit, enum value, `maxLength` / `DefaultMaxCollectionLen` / `DefaultMaxBytesLen` cap, strictly ascending map keys and list indices, remaining-byte bounds, and exact end-of-buffer consumption without mutating state or allocating collections; only on success does `applyFull` / `applyDelta` mutate in place (preserving nested struct pointer identity and registered listeners) and fire callbacks.
- Callbacks run from `Client.Poll` on the caller's game-loop goroutine in strict deterministic order: schema field declaration order, then sorted map key or ascending list index order, then `OnAnyChange` once per changed struct. Unsubscribing inside a callback is safe because listener slices are snapshotted before invocation.
- `Server.Sync(tick)` reuses `ServerWorld`'s epoch, ack, and resync model, sharing immutable `Document` clones across idle ticks and sending zero packets when no visible field changed for an acknowledged peer. When a client receives a delta against an older acknowledged baseline still in its local history (delayed ack) or receives a same-epoch full snapshot (after `ApplySnapshot` from `gameserver.Rooms.Snapshot`), `Client` applies into a clone and computes `AppendLocalDelta` (which never short-circuits on per-branch `version` counters) so only net changes fire callbacks once.
- A tick's server baseline is immutable once `Snapshot` or `Sync` records it: a later `Snapshot(tick)` encodes the recorded document instead of the live state, and a repeated `Sync(tick)` encodes fulls and deltas from it. Replacing the baseline instead would let a peer acknowledge a tick whose recorded state differs from the packet it received (for example `Sync(T)`, a mutation, then a late join calling `Snapshot(T)`), after which the server computes deltas from a state the peer never had and the peer diverges permanently; `TestSyncKeepsRecordedTickBaseline` covers both orders.

## Alternatives considered

- **Runtime reflection over arbitrary Go structs**: avoids a code generation step, but breaks static type safety on `OnChange` / `OnAdd` / `OnRemove`, allocates heavily per tick, cannot enforce schema-level `view` and `maxLength` checks at authoring time via JSON Schema, and diverges from `pkg/online/netplay/wire`'s codegen architecture. Rejected.
- **Keep JSON as the wire transport encoding for `Server`/`Client`**: simple to inspect, but bloats per-tick deltas with repeated field names and quotes, cannot enforce strict bitmask/enum/bounds validation without custom decoding anyway, and violates the binary-for-wire performance goal for 60 Hz rooms. Rejected for `Server`/`Client` while keeping `State.Delta` JSON intact for ad-hoc callers.
- **Operation-log delta replication for lists and maps**: captures exact `InsertAt`/`Move` edits, but requires compacting/replaying arbitrary tick ranges under packet loss and complicates per-player view transitions. Baseline-to-current state diffing handles arbitrary lost packets, delayed acks, and viewer transitions with one uniform algorithm. Rejected.
- **Single-pass decode directly into live client structs**: slightly faster, but a truncated or forged packet mid-stream leaves partial state corruption and fires partial callbacks before returning an error. Two-pass validation guarantees atomicity. Rejected.

## Consequences

- **Benefits**: Games declare room state once in plain-text YAML validated by `roomstate.v1.json`, mutate idiomatic typed Go structs/lists/maps, get compact view-filtered binary deltas with zero hidden-data leakage, recover cleanly from packet loss/reordering/restarts, integrate directly with `gameserver.Rooms.Snapshot` for late join, and receive deterministic callbacks on the game loop.
- **Costs**: Changing a `*.roomstate.yaml` schema requires re-running `game roomstate` (checked with `-check` in CI/tests). `Server` and `Client` retain up to `historyCap` (default 128) cloned `Document` snapshots in memory for delta computation and rebasing; idle ticks share the previous clone.
- **Related note**: Builds on [2026-11-28-roomstate-deltas.md](2026-11-28-roomstate-deltas.md), which remains accurate for the transport-neutral `roomstate.State` JSON delta API.
