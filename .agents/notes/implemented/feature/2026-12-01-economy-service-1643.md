# Agent Note: Self-hosted economy service, YAML schema, HTTP contract and idempotency

Status: implemented

## Problem

`pkg/online/economy` previously shipped only an in-memory `Wallet` core (see [economy core](2026-11-29-economy-core.md)) with no persistent store, no inventory items, no catalog exchanges, no App Store purchase credit/revocation wiring, no append-only transaction history, no HTTP/operator API, no `cmd/economyd` daemon, and no `liveops.EconomyClient`. Games still credited consumables into client saves via `liveops.Purchases`.

## Decision

`pkg/online/economy` implements a full server-owned wallet and inventory service layered directly over `pkg/online/records` transactions (`records.Tx`), with SQLite (`economy/sqlitestore`) and Postgres (`economy/pgstore`) backends sharing one SQL record table (`economy/sqlstore`), a standalone daemon (`cmd/economyd`), operator endpoints (`Service.AdminRoutes`), an embedded OpenAPI 3.1 contract (`openapi.yaml`), and a game client (`liveops.EconomyClient` wired into `liveops.Purchases`).

### YAML schema (`economy.yaml`)

- `ConfigVersion = 1`. `ParseConfig` decodes with `KnownFields(true)`, refuses empty files and trailing documents, locates validation failures with `loaderr.Locate`, and `Config.Marshal` writes canonical 2-space YAML that round-trips byte for byte.
- Declares `audience` (player token audience, default `"economy"`), `serverAudience` (server/service token audience, default `"economy-server"`), optional `serverIssuer`, `currencies` (with optional `cap`), `items` (stackable item kinds with optional `cap`), `exchanges` (player-callable catalog exchanges, each required to both spend and grant at least one declared currency/item), `products` (in-app store product IDs mapping to declared currencies/items), `serverKeys` (Ed25519 public keys), `allowedOrigins`, `metrics` and optional `admin`.
- Validation refuses reserved audiences (`accounts`, `admin`) and requires `TokenAudience() != ServerTokenAudience()`. `economyd serve` also refuses either audience matching the account key set's game-server audience.

### Server-owned records and idempotency rules

- Every mutation runs inside a single `records.Tx` over `RecordStore` (`MemoryStore` wraps `*records.Store`; `sqlstore.Store` persists `economy_records` in SQLite and Postgres with per-owner advisory locks on Postgres in sorted order to prevent multi-owner deadlocks):
  - `economy.wallet` / `state` (`OwnerRead`, `Private` write): holds currency balances, item quantities and monotonic ledger sequence `seq`. Optimistic CAS (`Expected: walletVer`) plus bounded retries on `records.ErrChanged` ensure concurrent spends never overdraw.
  - `economy.idempotency` / `<key>` (`Private`): written with `Expected: 0` in the same transaction. Stores the canonical sorted fingerprint (operation kind, catalog ID, spent and granted currencies/items) and the resulting `LedgerEntry`. Replaying an identical request returns the first `LedgerEntry` untouched; reusing a key for any different operation, currency, item or amount returns `ErrDuplicateKey`.
  - `economy.history` / `<20-digit zero-padded seq>` (`OwnerRead`, `Private` write): append-only ledger entries (`Expected: 0`), naturally sorted chronologically by `List` and paginated newest-first via `before` cursor.
  - `economy.purchase` under fixed owner `_economy` / `<transactionID>` (`Private`): binds a verified store transaction ID globally to its first account so replays by the same account are idempotent while replays by another account fail with `ErrPurchaseClaimed`. `RevokePurchase` claws back credited balances/items clamping at zero so balances never go negative, records a `purchase_revoke` ledger entry, and writes a revocation tombstone for unseen transaction IDs so late credits fail with `ErrPurchaseRevoked`.
- `Service.PlanGrant` returns the prepared `records.Tx` (or `replayed=true`) without applying it so match result commits can append other server record puts/deletes and commit atomically.

### HTTP, auth separation and operator routes

- Player routes (`GET /v1/wallet`, `GET /v1/history`, `POST /v1/exchanges/{id}`, `POST /v1/purchases/verify`) accept only player tokens for `Config.TokenAudience`. A player token can never mint currency or call `/v1/server/` routes (`401 invalid_token`).
- Server routes (`GET /v1/server/accounts/{id}/wallet`, `POST /v1/server/accounts/{id}/{grant,spend,exchange}`) accept only tokens for `Config.ServerTokenAudience` verified by `Options.ServerTokens` or `Config.ServerKeys`.
- `POST /v1/webhooks/appstore` delegates to `storeverify.AppStore.NotificationHandler(s.HandleAppStoreNotification)`, revoking on `REFUND` and `REVOKE`.
- Operator routes (`Service.AdminRoutes()`) expose `GET /admin/v1/economy/accounts/{id}/wallet` and `/ledger` (`economy.read`) and `POST /admin/v1/economy/accounts/{id}/grant` (`economy.grant`) and `/debit` (`economy.debit`) requiring `{"currency","amount","key","reason"}` and audited through `pkg/online/admin`. Built-in `RoleSupport` receives `economy.grant` and `economy.debit`; `RoleOperator` receives `economy.*`.
- `liveops.EconomyClient` calls the player routes over HTTPS (loopback HTTP allowed in dev) with no redirects and zero dependency on server packages. Setting `PurchasesOptions.Economy` verifies consumables via `POST /v1/purchases/verify` and finishes StoreKit transactions without requiring client-side `Ledger`, `Credit` or `Save`.

## Alternatives considered

- **Dedicated normalized SQL tables per currency, item and ledger row instead of `records.Tx`**: simpler SQL queries, but breaks composability with server-owned records (#1676) and match result commits (#1678), creating a second storage layer the issue explicitly rejected.
- **Per-account purchase deduplication keys**: simpler single-owner transactions, but would allow a second player to replay a leaked StoreKit 2 JWS and receive free currency. Using a fixed `_economy` owner in the same multi-owner `records.Tx` prevents cross-account replay atomically.
- **Negative balances on chargeback (`RevokePurchase`)**: preserves exact clawback debt, but breaks the invariant that wallet balances never go negative and complicates caps/UI. Clamping at zero while recording actual deducted deltas in the append-only ledger keeps balances non-negative and fully auditable for support.

## Consequences

- **Benefits**: balances, inventory, catalog exchanges, purchases, revocations and operator adjustments are server-authoritative, atomic, idempotent, auditable and portable across memory, SQLite and Postgres; games can move consumables off client saves with one `PurchasesOptions.Economy` option.
- **Costs**: `History` reads the account's `economy.history` collection through `RecordStore.List` and slices in memory; accounts with very large histories will benefit from cursor push-down when `records` adds native cursor paging. Built-in `admin.RoleSupport` now includes `economy.grant` and `economy.debit`.
- **Verification**: `GOFLAGS=-race go tool nsgo test ./pkg/online/economy/... ./cmd/economyd/... ./pkg/online/liveops ./pkg/online/admin`, `go tool nsgo test ./internal/repocheck`, `go tool nsgo check` on each touched package, `bun run verify-notes`, `go run ./tools/changelog check`, and `go run ./tools/apidiffcheck`.
