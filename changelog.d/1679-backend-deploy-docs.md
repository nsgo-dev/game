### Added

- `docs`: expanded English and Chinese backend deployment guides (`backend-deploy.md`) covering Postgres production rules and `*_POSTGRES_DSN` variables, SQLite WAL/volume limits, leaderboard single-process ranking limits, backups and roll-forward schema upgrades, key rotation, and TLS/rate-limiting proxy layouts, with production store guidance on the accounts, cloud save and self-hosted leaderboard pages (#1679).

### Changed

- `game/cmd/leaderboardd`: `leaderboardd serve` now defaults to `-addr :8082` instead of `:8081` so it does not collide with `cloudsaved` (#1679).
