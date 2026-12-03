# Agent Note: Deterministic room state deltas

Status: implemented

## Problem

Non-entity room state (scores, timers, player names, ready flags, hands of cards) had no home in `pkg/online/netplay`: entity replication carries a fixed `ComponentState` and opaque `Props`, so games hand-rolled messages and their own diffs, versions and visibility (#1693). This is the first slice of #1693: the delta and visibility core, without the YAML schema, the generated typed wrappers, the `Sync` transport integration or client callbacks.

## Decision

`roomstate.State` stores named JSON-compatible fields, increments a monotonic version on every mutation, and records the version each field last changed at. `Delta(after, owner, team)` emits the fields changed after `after` that one viewer may see, as JSON with sorted keys, and the current version for the next call; `after` 0 is the full state for a new, late or resyncing peer.

Views filter at encode time. `ViewOwner` and `ViewTeam` need a non-empty owner or team on the field, so a spectator with no ID or team never matches an ownerless field, and `ViewServer` fields are never emitted. When a field is deleted or its view, owner or team changes, the state records the visibility it lost and the version it lost it at; a later delta sends `null` only to viewers that matched that lost visibility, and only once. A viewer that never could see a field gets neither its value nor its name, so deletes and view changes do not leak a hidden field's existence.

## Alternatives considered

- Send the entire state every tick: rejected because it wastes bandwidth and makes hidden fields harder to audit.
- Depend on map iteration order: rejected because encoded bytes must be deterministic for tests, captures and replay.
- Emit a `null` for every changed key the viewer cannot see: rejected because it tells every viewer that a hidden field exists and when it changes.
- Track per-viewer acknowledged snapshots inside the state, as `ServerWorld` does for entities: deferred to the `Sync` integration, which owns peers and acknowledgements; the version-based `after` keeps this core transport-neutral.

## Consequences

Games get a small transport-neutral delta core that remains supported alongside the schema-driven generator, binary delta sync, and client callbacks introduced in [2026-12-02-roomstate-schema-and-sync-1693.md](2026-12-02-roomstate-schema-and-sync-1693.md). Callers of `State` keep control of transports, epochs, acknowledgements and decoding. The lost-visibility records grow with the number of distinct visibilities a field has had, which is bounded by the players and teams of a room. Values are stored as given, so a slice or map mutated after `Set` is not dirty until it is set again; the docs say so.

## Verification

`pkg/online/netplay/roomstate/state_test.go` checks the encoded bytes: only fields changed after a version, deterministic bytes regardless of insertion order, hidden, server, ownerless and teamless fields absent for other viewers, delete and view-change removals sent only to viewers that saw the field and not repeated, the zero and nil states, and the marshal error.
