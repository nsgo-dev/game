# Agent Note: Server-authoritative records transaction boundary

Status: implemented

## Problem

Cloud saves are client-owned opaque slots, so server economies and progression had no conditional, multi-record write boundary with visibility permissions.

## Decision

`pkg/online/records` models owner/collection/key JSON records with read permissions, monotonic versions and `Store.Apply` compare-and-set transactions. All expected versions are checked before any put or delete; `0` means absent, a positive version that version, and `AnyVersion` (-1) any state. A transaction names each record at most once and is refused with `ErrInvalid` otherwise, so two puts of one new record cannot both pass the `0` check. `Private` means server-only (reader `Server`), `OwnerRead` adds the owner and `PublicRead` anyone; `Apply` is the server face and ignores `Write`, which the player-facing service enforces. `List` returns stable key order and copies JSON values. The in-memory implementation is the contract for SQLite/Postgres and wallet adapters.

## Alternatives considered

- Reuse cloud-save slots. Cloud saves are private and client-authoritative, so they cannot support public records or server-only writes.
- Apply each record independently. Independent writes permit partial grants and lost updates when a match result retries.
- Let each game add its own database for server-owned state. Every game would then repeat the transaction and version-conflict rules.

## Consequences

Server code has a small transaction contract for progression, public data and match results. Persistent storage, schema migrations, HTTP auth and JSON Schema validation remain adapter work and must preserve the CAS and permission semantics.
