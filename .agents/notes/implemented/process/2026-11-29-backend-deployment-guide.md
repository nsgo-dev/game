# Agent Note: Backend deployment guidance

Status: implemented

## Problem

Service pages described SQLite and Postgres only by process count without stating which store production uses, how SQLite WAL files and ephemeral containers fail, how leaderboard single-process ranking interacts with persistence, how to roll out key rotations and schema upgrades across daemons, or how to place all three daemons behind TLS and rate limits. In addition, `cloudsaved` and `leaderboardd` both defaulted to `-addr :8081`, colliding when run together on one host.

## Decision

Provide equivalent English and Chinese deployment guides (`docs/en/backend-deploy.md` and `docs/zh/backend-deploy.md`) linked from the accounts, cloud save, self-hosted leaderboard and game server pages, and state "Production: Postgres" directly beside the accounts, cloud save and self-hosted leaderboard store tables:

- **Stores**: Postgres (`*_POSTGRES_DSN`, shared or per-service schemas in one database, or separate databases) for production; SQLite for development, tests or a single durable node backed up with its WAL files; memory stores for tests only.
- **Leaderboard limits**: File (`-data`) and SQL (`-sqlite`, `-postgres` / `LEADERBOARD_POSTGRES_DSN`) persistence both feed an in-memory ranking index in `selfhost.Service`, so only one `leaderboardd` process may serve a board at a time.
- **Upgrades and backups**: Rehearsed `pg_dump` or managed Postgres snapshots; `accounts_schema`, `cloudsave_schema` and `leaderboard_schema` migrate automatically on open under a Postgres advisory lock and refuse newer schema versions (roll forward only).
- **Topology and ports**: Run `accountsd` (`:8080`), `cloudsaved` (`:8081`) and `leaderboardd` (moved from `:8081` to `:8082` in `cmd/leaderboardd/main.go`) behind one TLS-terminating, rate-limiting proxy, with `keys.yaml` shared from `accountsd genkey` and rotated by updating verifiers before switching `accountsd`'s signing key, plus private `admin:` and `metrics` listeners.

## Alternatives considered

1. **Leave store choice to each service page**: makes the single-container SQLite path easiest to copy into production, risking data loss on container reschedule and missing point-in-time recovery.
2. **Keep `leaderboardd` on `:8081` and rely solely on `-addr` overrides in docs**: leaves an avoidable default port collision with `cloudsaved` (`:8081`) when teams run both daemons locally or on one host.
3. **Write a full Kubernetes/Terraform deployment manifest**: too infrastructure-specific for the game layer and drifts faster than concise operational contracts.

## Consequences

- **Benefits**: Operators get one authoritative production baseline covering stores, SQLite limits, leaderboard single-process ranking, backups, roll-forward schema upgrades, key rotation and edge TLS/rate limiting; running all three daemons with default ports no longer collides.
- **Costs**: Existing scripts that ran `leaderboardd serve` without `-addr` and expected `:8081` now bind `:8082` (`cmd/leaderboardd` is experimental).

## Verification

- `go tool nsgo check`
- `go tool nsgo test ./cmd/leaderboardd ./internal/repocheck/...`
- `go run ./tools/changelog check`
- `bun run verify-notes`
