# Agent Note: per-peer interest management for ServerWorld

Status: implemented

## Problem

`ServerWorld.Step` replicated every entity in `w.entities` to every connected peer using a single world-wide snapshot history (`w.history[tick]`) and a shared encoded full-snapshot buffer (`fullParts`). In large-arena and open-world games, both wire bandwidth and server encode CPU grew as `O(peers × entities)`, and sending out-of-view entities leaked hidden state (such as enemies behind fog of war) to modified clients. Games could not filter snapshots outside `ServerWorld` without breaking per-peer delta baselines, acknowledgments, and pruned-baseline resyncs.

## Decision

Add per-peer interest filtering directly to `ServerWorld` in `pkg/online/netplay` (`replication.go` and `interest.go`) without changing the wire format or `ReplicationVersion` (which stays at 3, see [2026-12-01-netplay-client-owned-entities-1443.md](../architecture/2026-12-01-netplay-client-owned-entities-1443.md)):

- **Two complementary registration hooks**:
  - `ServerWorld.SetInterest(visible func(peer PeerID, e EntityState) bool)` accepts any predicate. Passing `nil` (the default) takes the untouched unfiltered fast path: shared `fullParts` cache, zero per-peer ID history, and byte-identical output.
  - `ServerWorld.SetInterestProvider(p InterestProvider)` (`Prepare(entities []EntityState)` + `Query(peer PeerID, dst []EntityID) []EntityID`) lets spatial indexes bucket entities once per `Step` and answer per-peer queries in sub-linear time. Setting either clears the other; passing `nil` restores unfiltered replication.
- **Per-peer baseline contract (no wire change)**:
  - Each `peerReplState` holds `sentTicks map[uint32][]EntityID` storing the sorted, immutable slice of entity IDs actually transmitted to that peer on each filtered tick (consecutive ticks with an identical visible set share the same immutable slice to avoid steady-state allocations).
  - `w.history[tick]` remains one authoritative world snapshot per tick and is never mutated per peer; `w.historyFiltered[tick]` records whether a tick was stepped under an interest filter.
  - When computing a delta for `peerID` against `ps.ackedTick`, `encodeDeltaSubset` performs a sorted merge-join over `ps.sentTicks[ps.ackedTick]` (baseline IDs) and the current tick's visible IDs: IDs in `base \ cur` emit wire despawns for that peer only; IDs in `cur \ base` emit full field masks diffed from zero (so entering and re-entering entities always arrive with complete state); IDs in `base ∩ cur` diff against `w.history[ps.ackedTick]` with existing client-owned echo suppression and correction semantics preserved.
  - Because replication v3 deltas already carry explicit despawn lists and full-from-zero updates for IDs absent from the baseline, `ClientWorld` needs no protocol changes and `ReplicationVersion` remains 3.
  - Full snapshots (including split parts under `SetMaxSnapshotSize`) are built per peer via `encodeFullSubset` whenever a filter is active and are never shared across peers.
- **Pruning, disconnect cleanup, deferral, and filter transitions**:
  - `recordSnapshot` prunes `oldest` from `w.history`, `w.historyFiltered`, and every peer's `ps.sentTicks` in lockstep so per-peer history is strictly bounded by `w.historyCap`.
  - Disconnected peers are deleted from `w.peers` at the top of `Step`, immediately releasing `ps.sentTicks`. `SetEpoch` clears `w.historyFiltered` and every peer's `sentTicks`.
  - Snapshots deferred by `SetPeerBudget` (see [2026-11-28-net-peer-budget.md](./2026-11-28-net-peer-budget.md)) or failing `Transport.Send` are never recorded in `ps.sentTicks`, and `drainAcks` ignores acknowledgments for filtered ticks not present in `ps.sentTicks`.
  - When a peer's `ackedTick` was pruned or has no entry in `ps.sentTicks` (including an unfiltered -> filtered transition), `Step` falls back to a per-peer filtered full snapshot. When transitioning filtered -> unfiltered (`SetInterest(nil)` / `SetInterestProvider(nil)`), `ServerWorld` clears peer acks and ignores late acks for `w.historyFiltered` ticks so every peer receives a fresh full snapshot before unfiltered deltas resume.
- **Once-per-step uniform spatial grid (`GridInterest`)**:
  - `GridInterest{CellSize, Radius, Focus, Always}` implements `InterestProvider` using an intrusive flat linked-node list (`cellHead map[gridCell]uint32` + `nodes []gridNode`) and a separate `always []EntityID` slice so `Always` entities are never duplicated with spatial cells and steady-state `Prepare` + `Query` performs zero heap allocations.
  - `GridInterest.Visible(peer, e)` implements the exact same floor-divided `int64` cell rule (`math.Floor(float64(v)/float64(CellSize))`) for standalone checks or composition inside `SetInterest`.
  - `Query` uses direct `(2*Radius+1)^2` neighbor lookups when cheaper than scanning occupied cells and safely within `int64` bounds, falling back to an overflow-free occupied-cell scan (`absDiffLE`) for huge `Radius` values or coordinates near `int64` bounds. Invalid `CellSize` (`<= 0`, `NaN`, `Inf`), negative `Radius`, non-finite coordinates, or `Focus` returning `ok == false` restrict visibility to `Always` entities without panicking or hanging.

## Alternatives considered

- **Add a new wire message for interest enter/leave and bump `ReplicationVersion`**: Rejected because replication v3 deltas already express per-peer entity disappearance (despawn list) and full reappearance (update diffed from zero), so bumping `ReplicationVersion` would break existing Go and TypeScript v3 clients for zero wire benefit.
- **Clone per-peer snapshot maps (`map[uint32]map[EntityID]EntityState`) inside `peerReplState`**: Rejected because duplicating `EntityState` and `Props` slices across `peers × historyCap` multiplies memory and GC pressure; storing only sorted `[]EntityID` slices per peer and reading authoritative field values from the shared `w.history[tick]` keeps per-peer history pointer-free and compact.
- **Only expose `SetInterest(func(PeerID, EntityState) bool)` without `InterestProvider`**: Strongest argument is a smaller API surface (one method instead of two). Rejected because Go cannot safely inspect a `g.Visible` method value to invoke per-step bucketing, which would force `ServerWorld.Step` into `O(peers × entities)` scans even when using `GridInterest`. Exposing `InterestProvider` + `SetInterestProvider` gives `GridInterest` `O(entities + peers × (2*Radius+1)^2)` scaling (measured at 54× faster CPU and 130× less bandwidth at 64 peers × 5,000 entities) while keeping `SetInterest(g.Visible)` working identically for simple or composed filters.

## Consequences

- **Benefits**: Large worlds scale sub-linearly in both bandwidth and encode CPU with `GridInterest` (in `BenchmarkInterest64Peers5000Entities`: 383,737 B/tick -> 2,943 B/tick and 210 ms/tick -> 3.9 ms/tick), hidden entities never reach unauthorized clients, `ClientWorld` and all TypeScript wire codecs remain 100% compatible, and unfiltered `ServerWorld` output is byte-identical.
- **Costs**: `ServerWorld` now exposes two interest registration methods (`SetInterest` and `SetInterestProvider`) and `InterestProvider` becomes part of `pkg/online/netplay`'s public surface. When filtering is active, full snapshots can no longer be shared across peers, so simultaneous late joins or mass resyncs encode one full snapshot per joining peer.
