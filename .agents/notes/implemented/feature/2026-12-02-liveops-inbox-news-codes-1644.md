# Agent Note: Liveops news feed, player inbox and redeemable codes

Status: implemented

## Problem

`pkg/online/liveops` covered crash reports, analytics, cloud saves, purchases, reminders, reviews, invites, ads and schedules, and `pkg/online/economy` provided a server-owned wallet ([economy service](2026-12-01-economy-service-1643.md)), but live games still lacked three core post-launch operations: a targeted announcement feed that ships without store updates, a per-player and broadcast inbox capable of delivering idempotent economy rewards, and a server-side redeemable gift/promo code system resistant to double-redemption and brute-force guessing (#1644).

## Decision

Add a core-free server package `pkg/online/liveops/inbox` (plus `pkg/online/liveops/inbox/storetest`) sharing `economy.RecordStore` and `economy.Service`, wire it into `cmd/economyd` alongside `economy.Service` (including `economyd codes generate` and `#1328` admin commands), and add the NSGo-targetable game clients `liveops.News` and `liveops.InboxClient` in `pkg/online/liveops`.

### YAML schemas (`news.yaml` and `codes.yaml`)

- **`news.yaml` (`NewsVersion = 1`, schema `https://nsgo.games/schemas/liveops-news.v1.json`)**:
  - `ParseNews` decodes strictly with `KnownFields(true)`, duplicate-key refusal, single-document check, RFC 3339 timestamps with explicit offsets, and `*loaderr.Error` field/line diagnostics; `NewsConfig.Marshal` writes canonical 2-space YAML that round-trips byte for byte.
  - Each post has a unique `id`, `titleKey`/`bodyKey` and/or inline per-language `title`/`body` maps, optional `image`, optional `audience` (`platforms`, semantic `minAppVersion`, BCP 47 prefix `locales`), and an optional visibility window reusing `pkg/online/liveops/schedule` half-open `[Start, End)` intervals ([wall-clock liveops schedules](2026-12-01-liveops-schedule-1333.md)) either directly via `start`/`end` or via `eventId` referencing `schedule.yaml` (setting both on one post is refused).
- **`codes.yaml` (`CodesVersion = 1`, schema `https://nsgo.games/schemas/liveops-codes.v1.json`)**:
  - `ParseCodes` enforces the same strict YAML and `*loaderr.Error` rules and supports optional `rateLimit` (`perAccount`, `perIP`, `window` Go duration string; defaults 5/min per account, 20/min per IP) and `campaigns` (`id`, `kind: shared | unique`, `code` required on `shared` and forbidden on `unique`, `currencies`, `items`, `start`, `end`, `totalLimit`, `perAccountLimit`, `disabled`).
  - `economyd codes generate` creates cryptographically random Crockford Base32 codes (omitting `I`, `L`, `O`, `U`) with a trailing GF(32) Reed-Solomon check digit (primitive polynomial `x^5 + x^2 + 1`) that stays within the 32-character alphanumeric alphabet and detects 100% of single-character substitutions and 100% of adjacent transpositions. Only SHA-256 digests of normalized unique codes are stored in `liveops.code.unique` under `_liveops`.

### Transactional inbox, lazy broadcasts and code redemption

- `economy.Service.PlanGrantBundle` prepares a multi-currency/item grant `records.Tx` without committing it, so `inbox.Service` commits inbox claim state and code redemption state in the **same atomic `records.Tx`** as the player's wallet update, ledger entry and economy idempotency key across `economy.MemoryStore`, SQLite (`sqlitestore`) and Postgres (`pgstore`).
- **Inbox**: direct messages live under `<account>` / `liveops.inbox.message`. Broadcasts write a single record under `_liveops` / `liveops.inbox.broadcast` with optional `segment`; `ListInbox` merges broadcasts in memory without writing per-player rows, and per-account receipts (`<account>` / `liveops.inbox.receipt`) are materialized lazily on `MarkRead` or `Claim`. `Claim(ctx, account, messageID)` passes `messageID` directly as the economy idempotency key so retries and concurrent claims across devices grant exactly once.
- **Codes**: `Redeem(ctx, account, code, clientIP)` checks bounded-memory GCRA per-account and per-IP rate limiters before looking up the code (preventing oracle probing), returns typed errors (`ErrCodeUnknown`, `ErrCodeUsed`, `ErrCodeExpired`, `ErrCodeLimit`, `ErrCodeDisabled`, `ErrCodeRateLimited`), and commits unique-code spent state, campaign total counter, per-account counter and the economy grant (keyed by the canonical code, with `#n` suffix for `perAccountLimit > 1` subsequent redemptions) atomically.

### HTTP contract, client caching and admin commands

- **Public/player routes** (served by `inbox.Service.Handler()` and mounted by `economyd serve` alongside economy routes):
  - `GET /v1/news?platform=&appVersion=&locale=` — unauthenticated JSON `{"posts":[...]}` with strong `ETag`, `Cache-Control: no-cache`, and `304 Not Modified` on matching `If-None-Match`.
  - `GET /v1/inbox`, `POST /v1/inbox/{id}/read`, `POST /v1/inbox/{id}/claim` — player bearer token (`economy` audience), `Cache-Control: no-store`.
  - `POST /v1/codes/redeem` — player bearer token, `{"code"}`, returns `429 rate_limited` with `Retry-After`, `404 code_unknown`, `409 code_used` / `code_limit`, `410 code_expired` / `code_disabled`, or `200 RedeemResult`.
- **Server routes**: `POST /v1/server/inbox/messages` and `POST /v1/server/inbox/broadcasts` accept only server bearer tokens (`economy-server` audience).
- **Client**: `liveops.News` fetches `GET /v1/news` with `If-None-Match`, persists versioned `news-cache.json` (`NewsCacheVersion = 1`) to `CacheDir` (or `core.Storage` on web builds) and tracks per-post read state; `liveops.InboxClient` calls inbox and redeem endpoints over HTTPS with zero dependency on server packages.
- **Admin**: `Service.AdminRoutes()` exposes `/admin/v1/liveops/inbox/{send,broadcast}` (`liveops.inbox.send`) and `/admin/v1/liveops/codes/campaigns/{id}/disable` (`liveops.codes.disable`); `Service.RegisterAdminCommands` registers `inbox-send` and `codes-disable` on `admin.Registry` ([admin command registry](2026-12-01-server-admin-command-registry-1328.md)). Built-in `admin.RoleSupport` receives `liveops.inbox.send`; `admin.RoleOperator` receives `liveops.*`.

## Alternatives considered

- **Separate SQL tables and a separate `cmd/liveopsd` binary**: cleanly isolates schemas, but splits inbox claims and code redemptions from wallet writes across two databases or two HTTP hops, reintroducing partial-failure windows where a message or code is marked spent without crediting the wallet. Sharing `economy.RecordStore` and mounting inside `cmd/economyd` guarantees single-transaction atomicity with zero extra processes or drivers.
- **Eager fan-out of broadcast messages into every account's inbox**: makes `ListInbox` a single collection scan, but turns one global announcement into an `O(N)` write storm across all accounts. Storing one broadcast record and lazily creating `<account>` receipts on read/claim keeps broadcast sends `O(1)`.
- **Crockford's modulo-37 check symbol (`*~$=U`)**: standard in Crockford's spec, but introduces punctuation characters that are awkward on gamepads and mobile keyboards. A GF(32) check digit stays inside the 32-character alphanumeric Crockford alphabet while detecting 100% of single-character errors and adjacent transpositions.

## Consequences

- **Benefits**: news feeds, direct and broadcast inbox rewards, and shared/unique promo codes are server-authoritative, strictly schema-validated, atomic with wallet grants across memory/SQLite/Postgres, rate-limited against brute-force guessing, and controllable through audited admin commands.
- **Costs**: `ListInbox` scans active broadcasts under `_liveops` in addition to the player's direct messages and receipts; games with large historical broadcast volumes should set `Expires` on broadcasts or prune expired broadcasts periodically. Built-in `admin.RoleSupport` gains `liveops.inbox.send` and `admin.RoleOperator` gains `liveops.*`.
- **Verification**: `go tool nsgo check` on all touched packages (including `-target web` for `pkg/online/liveops`), `GOFLAGS=-race go tool nsgo test` across `pkg/online/liveops/inbox/...`, `pkg/online/liveops`, `pkg/online/economy/...`, `pkg/online/admin`, and `cmd/economyd`, `go -C tools run ./gameschema -root .. -out ../website/public/schemas -check`, `go -C tools run ./changelog check`, `bun run verify-notes`, and `go tool nsgo test ./internal/repocheck`.
