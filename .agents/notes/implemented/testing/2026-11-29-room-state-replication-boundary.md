# Agent Note: Room-state replication boundary

Status: implemented

## Problem

Netplay already replicates entity snapshots and late-join state, but documentation did not distinguish that contract from the proposed arbitrary room-state tree with per-player views and field callbacks.

## Decision

Document entity full/delta snapshots and deterministic join-state transfer as the current boundary. A future `roomstate` package can add schema-driven dirty fields and views without changing entity replication wire messages.

## Alternatives considered

Packing room fields into opaque entity `Props` would leave clients to reimplement diffs and visibility. Extending the current entity record with arbitrary trees would couple spatial replication to lobby and card-game state.

## Consequences

Existing rollback and late-join behavior remains clear and stable. Roomstate schema and per-player filtering remain a separate protocol addition requiring wire and callback tests.

## Verification

Existing netplay replication differential, membership and late-join tests cover the documented current behavior. Changelog and note validation pass.
