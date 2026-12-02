# Agent Note: Social friends SQL schema, service and leaderboard friends scope

Status: implemented

## Problem

[Social friends and blocks](../feature/2026-11-28-social-friends-blocks.md) introduced only an in-memory `social.Graph` without SQL persistence, cursor pagination, friend codes, invite rate limits, identity import, or an HTTP API. Meanwhile, `pkg/online/leaderboard/selfhost`'s `POST /v1/boards/{board}/friends` route trusted a client-supplied account list in the request body, letting a client query arbitrary strangers' scores as "friends".

## Decision

Extend `pkg/online/social` with a transactional `Store` interface, driver-agnostic `sqlstore` (plus `sqlitestore`, `pgstore`, and `storetest`), and a configured `Service` + `/v1/friends` HTTP handler, while keeping the existing synchronous `Graph` API intact. Wire server-side friend lookup into `pkg/online/leaderboard/selfhost` through a narrow `FriendGraph` interface and mount `/v1/friends` on `pkg/online/backend` via `Backend.MountSocial`.

### Two-row edge model and SQL schema (`SchemaVersion = 1`)

- `social_schema (version INTEGER NOT NULL)` gates migrations and refuses databases newer than `SchemaVersion`.
- `social_edges (account TEXT NOT NULL, other TEXT NOT NULL, state TEXT NOT NULL, updated_at BIGINT NOT NULL, PRIMARY KEY (account, other))` with index `social_edges_account_state (account, state, other)` stores two directed rows per relationship pair, with timestamps in UTC Unix milliseconds.
- Every write (`AddFriend`, `RemoveFriend`, `Block`, `Unblock`) runs in one database transaction. On SQLite, `sqlitestore.Open` uses a single connection with `_txlock=immediate` and WAL mode. On Postgres, `pgstore.Dialect` runs `pg_advisory_xact_lock` on SHA-256-derived int64 keys for every account touched by the transaction in strictly ascending numeric order, making deadlocks impossible while linearizing concurrent mutual adds (`AddFriend(a, b)` racing `AddFriend(b, a)`), limit checks (`MaxFriends` on both sides during accept, `MaxPendingInvites` on outgoing invites), and `Block` overriding friendships or invites.
- `Friends(ctx, account, state, cursor, limit)` paginates in ascending byte order on `other` (`COLLATE "C"` on Postgres) using `other > cursor` and `LIMIT limit+1` so pagination stays stable while edges change.
- `social_friend_codes (account TEXT PRIMARY KEY, code TEXT NOT NULL UNIQUE, created_at BIGINT NOT NULL)` stores one unique friend code per account. `Service.FriendCode` derives deterministic 8-character `XXXX-XXXX` codes via HMAC-SHA256 with collision retries on `ErrTaken`; `AddFriendByCode` resolves the code and delegates to `AddFriend` so invite, accept, block, limit, and rate-limit rules are never bypassed.

### Service boundaries and integrations

- `Config` (`ConfigVersion = 1`) is strict versioned YAML (`KnownFields(true)`, lossless deterministic `Marshal`, `loaderr` diagnostics) holding `audience`, `maxFriends`, `maxPendingInvites`, `inviteRateLimit`, `disableFriendCodes`, and `allowedOrigins`.
- `inviteLimiter` reserves a rolling-window slot before `Store.AddFriend` and refunds it unless `AddInvited` is returned, so accepting incoming invites, idempotent re-adds, and blocked attempts never consume outgoing invite quota.
- `ImportFriends` accepts an `IdentityLookup` (`accounts.Store.AccountByIdentity`) and routes each resolved account through `AddFriend`.
- `Options.Notifier` decouples invite-received and invite-accepted events from `#1686`'s pending realtime transport while integrating directly with `pkg/online/realtime.Store.Notify`.
- `selfhost.FriendGraph` (`FriendIDs(ctx, account, limit) ([]string, error)`) is satisfied by both `*social.Service` and `*social.Graph` without coupling `selfhost` to `social`. When `selfhost.Options.Friends` is set, both `GET /v1/boards/{board}/friends` and `POST /v1/boards/{board}/friends` rank the caller plus its server-side friends and ignore any client-supplied account list; when unset, `POST` keeps its backwards-compatible client-list mode.

## Alternatives considered

- **Single canonical undirected row `(min(a,b), max(a,b))`**: avoids duplicating rows, but makes indexed per-account listing (`WHERE account = ? AND state = ? ORDER BY other`) require a `UNION ALL` across both columns and complicates directional states (`invite_sent` vs `invite_received`, asymmetric and reciprocal `blocked`). Two directed rows updated in one locked transaction give O(log N) keyset pagination and direct state filtering.
- **Row-level `SELECT ... FOR UPDATE` on `social_edges` in Postgres**: does not lock non-existent rows when two accounts send simultaneous first-time invites to each other, allowing both transactions to read empty rows and race on insert or overshoot `MaxFriends`. Canonical ascending per-account advisory locks serialize both missing and existing pairs without deadlock.
- **Importing `pkg/online/social` directly in `pkg/online/leaderboard/selfhost`**: would pull YAML config and account-store dependencies into every leaderboard user. A one-method `FriendGraph` interface keeps `selfhost` decoupled and lets both `*social.Service` and `*social.Graph` plug in directly.
- **Breaking `POST /v1/boards/{board}/friends` by removing client-supplied lists**: would break games using platform-only friend lists without a self-hosted social graph. Switching behavior only when `Options.Friends` is configured preserves backwards compatibility while closing the spoofing gap for server-side graphs.

## Consequences

- Memory, SQLite, and Postgres stores share one conformance suite (`pkg/online/social/storetest`) covering concurrent mutual adds, block overrides, limits, cursor pagination, and friend codes.
- Leaderboards backed by `social.Service` no longer trust client-supplied friend lists.
- Because parties (`#1688`) are still open, end-to-end verification in this change covers two authenticated HTTP clients performing friend code lookup, mutual add, block, identity import, and server-side leaderboard friends queries; the two-client web party-and-room example remains a follow-up once `#1688` lands.
