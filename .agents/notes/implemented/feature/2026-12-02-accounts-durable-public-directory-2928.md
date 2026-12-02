# Agent Note: Durable PublicDirectory storage and DeleteAccount username release

Status: implemented

## Problem

[Public account profile directory](2026-11-28-accounts-public-profiles.md) introduced `accounts.PublicDirectory` backed only by in-memory maps (`byID`, `byName`, `lastName`). Usernames, display names, metadata, and rename cooldown timestamps vanished across restarts even when the account service used `sqlitestore` or `pgstore`, and `DeleteAccount` had no mechanism to delete the account's public profile or free its username for reuse.

## Decision

Introduce a dedicated `accounts.PublicProfileStore` interface (`SetPublicProfile`, `PublicProfiles`, `DeletePublicProfile`) and `accounts.NewPublicDirectoryWithStore(store)`, keeping `accounts.Store` and `accounts.NewPublicDirectory()` unchanged for zero breaking API changes. Both `*accounts.MemoryStore` and `*sqlstore.Store` (shared by `sqlitestore` and `pgstore`) implement `PublicProfileStore`.

### Schema and atomicity

- `sqlstore` advances `SchemaVersion` from 3 to 4 with an additive migration creating `account_public_profiles` (`account_id TEXT PRIMARY KEY`, `username TEXT NOT NULL UNIQUE`, `display_name`, `avatar_url`, `lang`, `time_zone`, `metadata_json`, `updated_at BIGINT`, `username_changed_at BIGINT`) and a case-insensitive unique index `account_public_profiles_username_lower` on `(lower(username))`.
- `account_public_profiles.account_id` intentionally omits a `REFERENCES accounts(id)` foreign key so `PublicDirectory` remains provider-agnostic and usable standalone without rows in `accounts`.
- `SetPublicProfile` locks the account's profile row (`Dialect.RowLock`, i.e., `FOR UPDATE` on Postgres; `_txlock=immediate` on SQLite), enforces rename cooldowns against `username_changed_at`, and updates `username` atomically so releasing the old name and claiming the new name happen in one transaction. Updating display name, avatar, or metadata without changing the normalized username leaves `username_changed_at` intact so cosmetic edits do not reset the rename cooldown.
- On an initial `INSERT` unique-constraint violation in Postgres, `SetPublicProfile` rolls back and checks whether another account owns `lower(username)`: if so it returns `ErrTaken`; if the collision was a concurrent first insert for the same `account_id`, it retries so the row-locked `UPDATE` path enforces cooldown and uniqueness without conflating primary-key races with taken usernames.
- `Metadata` serializes to JSON text (`""` for empty/nil metadata), never binary encodings.

### Account deletion and username release

- `MemoryStore.DeleteAccount` removes the account's public profile and username claim under the same mutex as the account record.
- `sqlstore.Store.DeleteAccount` runs `DELETE FROM accounts WHERE id = ?` (returning `ErrNotFound` if zero rows match) and `DELETE FROM account_public_profiles WHERE account_id = ?` in one SQL transaction, releasing the username atomically while leaving standalone profiles untouched if the account does not exist.
- `PublicDirectory.Delete(ctx, id)` provides explicit, idempotent profile removal, and `accounts.Options.PublicDirectory` lets callers who pair `Service` with a separate `PublicDirectory` release profiles on `Service.DeleteAccount`.

### Testing

- `storetest.RunPublicProfiles` and new subtests in `storetest.Run` (run automatically for every `Store` implementing `PublicProfileStore`) verify profile fields, NFKC/case-insensitive uniqueness, cooldown preservation across display-name edits, `DeleteAccount` username release, and concurrent claim races under `-race`.
- `sqlitestore` and `pgstore` test suites add full close-and-reopen restart tests (`TestReopenKeepsPublicProfiles`) and schema v3-to-v4 migration tests (`TestOpenUpgradesVersion3Schema`).

## Alternatives considered

- **Add public-profile methods directly to `accounts.Store`**: every store would implement one interface, but adding methods to an exported interface is a breaking API change for external `accounts.Store` implementations and fails `apidiffcheck`. Keeping `PublicProfileStore` separate preserves full backwards compatibility while still allowing `MemoryStore` and `sqlstore.Store` to share one lock/transaction with `DeleteAccount`.
- **Use `FOREIGN KEY (account_id) REFERENCES accounts(id) ON DELETE CASCADE` on `account_public_profiles`**: would cascade deletes automatically without an extra `DELETE` statement in `DeleteAccount`, but would break provider-agnostic/standalone `PublicDirectory` usage where callers store profiles for external account IDs not present in `accounts`. Deleting both tables in `DeleteAccount`'s transaction achieves the same atomicity without restricting standalone callers.
- **Check cooldown in `PublicDirectory.Set` via separate `Get` + `Put` store calls**: simpler store methods, but two concurrent processes sharing Postgres could both pass the cooldown check before either writes. Pushing `cooldown` into `SetPublicProfile` keeps the read, cooldown check, and write inside one row-locked transaction.

## Consequences

- **Benefits**: Public profiles, display names, metadata, uniqueness constraints, and rename cooldowns survive SQLite and Postgres restarts; multi-process Postgres deployments enforce uniqueness and cooldowns atomically; `DeleteAccount` frees usernames atomically; existing `NewPublicDirectory()` and `accounts.Store` callers require no changes.
- **Costs**: Databases open at schema version 4 (v1/v2/v3 databases upgrade in place on open, and older binaries refuse v4 databases by design); JSON persistence normalizes numeric metadata values to `float64` on SQL stores, matching standard `encoding/json` semantics for `map[string]any`.
