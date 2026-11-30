# Agent Note: Atomic last-credential check and session revocation on password change

Status: implemented

## Problem

The review of the password change and unlink work ([accounts password and unlink](../feature/2026-11-28-accounts-password-unlink.md)) left two security defects in `pkg/online/accounts`:

- `Service.ChangePassword` replaced the hash and left every session alive, so a device that signed in with a leaked password kept refreshing after the owner changed it.
- `Service.UnlinkIdentity` read the profile, decided the account kept another credential, then called `Store.UnlinkIdentity`, which deleted unconditionally. Two requests unlinking an identity-only account's two identities both passed the check and both deleted, leaving an account nobody can sign in to.

Two further races sit next to the first defect. A sign-in that verified the old password just before the change committed opened its session just after the revocation, so it survived. And a sign-in that rehashed an old-cost password wrote the rehash of the old password over the new hash, undoing the change.

## Decision

Every check that guards a credential change now runs in the store, atomically with the change, through these `Store` contract points:

- `ChangePasswordHash(id, hash, keepSession)` replaces the hash and deletes every session of the account except `keepSession`, all or nothing. `Service.ChangePassword(ctx, account, keep Secret, old, new)` checks `keep` with `checkSession` and that it belongs to the account; a zero `keep` ends every session. `POST /v1/password` reads `keep` from an optional `session` field, so a client that does not send it is signed out with every other device rather than left with sessions nobody revoked.
- `CreateSession` refuses with `ErrInvalidCredentials` when `Session.PasswordHash` is set and is no longer the account's hash. `SignInEmail` passes the hash it verified (the rehashed one after a rehash). It tries once more on that error, so a hash replaced by another sign-in's rehash of the same password does not fail a correct sign-in; after a real change the second check fails on the password.
- `SetPasswordHash(id, oldHash, newHash)` is a compare-and-swap, used only for rehashing; a lost swap is `ErrNotFound` and the sign-in keeps the hash it verified.
- `UnlinkIdentity` returns `ErrLastCredential` itself when the account has no email address and no other identity. The service no longer pre-reads the profile.

## Store mechanics

- `MemoryStore` does each operation under its one mutex.
- `sqlstore` runs `CreateSession`, `ChangePasswordHash` and `UnlinkIdentity` in a transaction that first reads the account row with `Dialect.RowLock` appended. `pgstore` sets `RowLock` to ` FOR UPDATE`; under Postgres's default READ COMMITTED a concurrent unlink or session insert waits for the lock, and its next statement sees the committed change. Without the lock two unlinks of different providers delete different rows, which no constraint or isolation level below SERIALIZABLE stops.
- `sqlitestore` leaves `RowLock` empty: it opens every transaction with `_txlock=immediate` on a single connection, so the transactions already run one at a time.
- The schema does not change.

## Alternatives considered

- **Revoke with a separate `DeleteSessions(account, except)` after `SetPasswordHash`**: it matches the building block #1683 proposes and is reusable for "sign out everywhere". Rejected for now because the two writes are not atomic (a crash between them leaves the old sessions alive), and it does not close the sign-in race. `ChangePasswordHash` can be expressed with a future `DeleteSessions` inside the same transaction.
- **A session epoch column** (accounts and sessions carry an epoch, a session is valid only while the epochs match, a change bumps it): lock-free and correct under any isolation level. Rejected because it needs a schema migration, a join on every session lookup, and a way to carry the epoch from the password check to `CreateSession`; the row lock gives the same guarantee for Postgres and SQLite without touching the schema.
- **A conditional `DELETE ... WHERE EXISTS (another credential)` for unlink**: a single statement, no transaction. Rejected because under READ COMMITTED two such statements deleting different providers each see the other's row and both succeed.
- **A `sid` claim in tokens to identify the caller's session**: it would let `POST /v1/password` keep the caller's session without a request field. Rejected because it changes the token format other services verify, for one route.

## Consequences

- A password change ends every other device's session; tokens already issued stay valid until `tokenTTL`, as after `SignOut`.
- Clients must send their `session` with `POST /v1/password` to stay signed in; older clients are signed out by the change, which is the secure default.
- `CreateSession` and the two credential changes serialize on the account row in Postgres. Contention is per account and these are rare operations.
- The `Store` contract changes (`ChangePasswordHash`, the `SetPasswordHash` signature, `UnlinkIdentity`'s `ErrLastCredential`, `Session.PasswordHash`), so a third-party store must be updated; `storetest` checks every point.
- Two concurrent sign-ins of one account during a cost upgrade can cost one extra argon2id verification for the loser of the rehash swap.

## Verification

`storetest` gains `ChangePasswordHash`, `UnlinkKeepsLastCredential`, `ConcurrentUnlinks` (two goroutines unlink both identities of an identity-only account, 20 rounds, exactly one may succeed) and `ConcurrentSignInAndPasswordChange` (a session opened with the old hash while the hash changes, 20 rounds, must not survive), run on the memory, SQLite (memory and file) and Postgres stores. Service tests cover keeping the caller's session, revoking password and identity sessions, refusing another account's session, a change with no session kept, and a sign-in whose password check straddles a change, with and without a rehash. The HTTP test covers the `session` field.
